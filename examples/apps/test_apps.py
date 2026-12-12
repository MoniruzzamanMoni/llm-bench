#!/usr/bin/env python3
"""Offline tests for the example apps: no model needed.

    python3 -m unittest discover -s examples/apps -p 'test_*.py'
"""
import hashlib
import os
import shlex
import shutil
import sqlite3
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import ask  # noqa: E402
import gitask  # noqa: E402
import redact  # noqa: E402
import score_sql  # noqa: E402
import shellask  # noqa: E402

TICKETS = os.path.join(HERE, "demo", "tickets.csv")
DEMO_BRANCHES = ["feature/rate-limits", "fix/login-timeout", "main"]


def cls(cmd: str) -> str:
    return gitask.classify(gitask.parse_command(cmd), DEMO_BRANCHES)


class GitaskTest(unittest.TestCase):
    def test_refuses_unsafe_commands(self):
        for cmd in ["git -c core.pager=sh log", "git -C /tmp status", "git config alias.x '!rm -rf ~'",
                    "git log; rm -rf ~", "git status && rm x", "git push origin <branch>", "rm -rf /",
                    "git rebase -x make main", "git rebase -i HEAD~3", "git fetch --upload-pack=evil origin",
                    "git log --output=/tmp/x", "git grep -O foo", "git log $(whoami)", "git", "git gc --prune=now"]:
            with self.subTest(cmd=cmd), self.assertRaises(gitask.Refused):
                gitask.parse_command(cmd)

    def test_classes(self):
        R, C, D = gitask.READ, gitask.CHANGE, gitask.DESTRUCTIVE
        cases = {
            "git status": R, "git diff": R, "git log -3 --oneline": R, "git branch": R, "git branch -a": R,
            "git stash list": R, "git clean -n": R, "git remote -v": R,
            "git reset --soft HEAD~1": C, "git add notes.txt": C, "git commit --amend --no-edit": C,
            "git switch -c docs/readme": C, "git checkout main": C, "git checkout -b x": C, "git branch new": C,
            "git branch -d fix/login-timeout": C, "git branch -m new-name": C, "git restore --staged a.py": C,
            "git push -u origin feature/rate-limits": C, "git stash -u": C, "git rm --cached notes.txt": C,
            "git revert HEAD": C, "git fetch origin": C,
            "git reset --hard": D, "git reset --hard HEAD~1": D, "git clean -fd": D, "git branch -D x": D,
            "git branch -d -f x": D, "git push --force-with-lease origin x": D, "git push -f": D,
            "git push origin +main": D, "git restore app.py": D, "git checkout -- app.py": D,
            "git checkout app.py": D, "git checkout .": D, "git switch -f main": D, "git stash drop": D,
            "git rebase main": D, "git rm app.py": D,
        }
        for cmd, want in cases.items():
            with self.subTest(cmd=cmd):
                self.assertEqual(cls(cmd), want)

    def test_warning_names_the_files(self):
        status = [" M app.py", "?? notes.txt"]
        reset = gitask.consequences(gitask.parse_command("git reset --hard"), status, "feature/rate-limits")
        clean = gitask.consequences(gitask.parse_command("git clean -fd"), status, "feature/rate-limits")
        self.assertIn("app.py", reset[0])
        self.assertIn("notes.txt", clean[0])
        drop = gitask.consequences(gitask.parse_command("git reset --hard HEAD~1"), status, "feature/rate-limits")
        self.assertTrue(any("later commits are dropped" in c for c in drop))
        staged = [" M app.py", "A  rate_limits.py", "?? notes.txt"]  # after "git reset --soft HEAD~1"
        checkout = gitask.consequences(gitask.parse_command("git checkout -- ."), staged, "feature/rate-limits")
        self.assertEqual(checkout, ["discards uncommitted changes in app.py"])  # the staged file survives
        hard = gitask.consequences(gitask.parse_command("git reset --hard"), staged, "feature/rate-limits")
        self.assertEqual(hard, ["discards uncommitted changes in app.py, rate_limits.py"])


def sh_facts(cwd, os_key="macos", home=None, processes=None, run=None):
    return shellask.Facts(os_key, cwd, home=home or "/Users/sam", pid=999, ppid=998,
                          processes=processes or (lambda: {4242: "node server.js", 5120: "node api.js"}),
                          run=run or (lambda argv: (1, "")))


def guard(cmd, os_key, facts):
    """The app's checks on a command as written (no wildcard expansion): its risk level, or Refused."""
    if os_key == "windows":
        return shellask.check_ps(shellask.parse_ps(cmd), facts).level
    stages = shellask.parse_posix(cmd, os_key)
    return shellask.check_posix([[t.text for t in st] for st in stages], facts).level


class ShellaskTest(unittest.TestCase):
    def setUp(self):
        self.home = tempfile.mkdtemp()
        self.dir = os.path.join(self.home, "shop")
        os.makedirs(os.path.join(self.dir, "build"))
        os.makedirs(os.path.join(self.dir, "sub"))
        for name in ["a.tmp", "b.tmp", "sub/c.tmp", "existing.txt", "build/x.js"]:
            with open(os.path.join(self.dir, name), "w") as f:
                f.write("x")
        self.facts = sh_facts(self.dir, home=self.home)

    def tearDown(self):
        shutil.rmtree(self.home)

    def plan(self, cmd, facts=None):
        return shellask.plan(cmd, facts or self.facts)

    def test_refuses_unsafe_posix(self):
        for cmd in ["ls; rm -rf ~", "ls && rm x", "ls || true", "cat a > b", "cat < a", "ls &", "echo $(whoami)",
                    "echo `id`", 'echo "$HOME"', "echo $HOME", "sudo rm a.tmp", "cd /tmp", "xargs kill",
                    "lsof -ti :3000 | xargs kill", "find . -name x -exec rm {} +", "find . -fprint out",
                    "/bin/rm a.tmp", "./run.sh", "bash -c ls", "awk 1 existing.txt", "sed -i s/a/b/ existing.txt",
                    "env rm a.tmp", "open existing.txt", "git status", "tail -f existing.txt",
                    "ping example.com", "curl -o x http://a", "curl -d x=1 http://a", "curl -X POST http://a",
                    "sort -o out existing.txt", "uniq existing.txt out", "date 0101", "hostname newname",
                    "kill 1", "kill 0", "kill -9 -1", "kill 999", "kill 998", "kill %1", "kill node",
                    "pkill -u sam", "killall", "ls | | wc", "ls |", "", "echo \u201chi\u201d", "ls\nrm x",
                    "ls ~root", "ls (x)", "ls # comment", "rm *.nope", "dd if=/dev/zero of=x", "shutdown -h now",
                    "netstat -w 1", "lsof -r 1 -i :80", "top", "zip -T -TT 'sh -c x' out.zip existing.txt",
                    "killall -m .", "killall -r node", "killall -I Node", "curl --stderr x http://a",
                    "curl --libcurl x http://a", "curl -sSo x http://a", "curl file:///etc/passwd",
                    "curl -K cfg http://a", "curl -H @existing.txt http://a", "curl -sH@existing.txt http://a",
                    "curl --header=@existing.txt http://a", "sort --outp=out existing.txt",
                    "sort --compress-prog=sh existing.txt", "file --compile -m existing.txt", "tail --foll existing.txt",
                    "kill 4242 -l", "kill 1 -l", "cp -T a.tmp build", "chmod -R -w",
                    "find . -delete -name '*.tmp'", "find sub -delete -o -name x", "find -files0-from list -delete"]:
            with self.subTest(cmd=cmd), self.assertRaises(shellask.Refused):
                self.plan(cmd)

    def test_tokenizer_matches_shlex(self):
        for cmd in ["ls -la", "grep 'a b' existing.txt", 'grep "x y" f', "echo a\\ b", "ps aux",
                    "lsof -nP -iTCP:8080 -sTCP:LISTEN", "find . -name 'x y'", 'echo "a\\"b"', "echo 'it'\\''s'"]:
            with self.subTest(cmd=cmd):
                self.assertEqual([t.text for t in shellask.tokenize_posix(cmd)[0]], shlex.split(cmd))

    def test_quotes_and_pipes(self):
        stages = shellask.tokenize_posix('grep "a|b" f | wc -l')
        self.assertEqual([[t.text for t in st] for st in stages], [["grep", "a|b", "f"], ["wc", "-l"]])
        self.assertEqual(self.plan("echo 'costs $5; or > that'").argv, [["echo", "costs $5; or > that"]])

    def test_wildcards_and_home_expand_in_code(self):
        p = self.plan("rm *.tmp")
        self.assertEqual(p.argv, [["rm", "a.tmp", "b.tmp"]])  # not sub/c.tmp, as in sh
        self.assertEqual(p.shown, "rm a.tmp b.tmp")
        self.assertIn("a.tmp, b.tmp", p.notes[0])
        self.assertEqual(self.plan("find . -name '*.tmp'").argv, [["find", ".", "-name", "*.tmp"]])
        self.assertEqual(self.plan("ls ~/shop").argv, [["ls", os.path.join(self.home, "shop")]])

    def test_classes(self):
        R, C, D = shellask.READ, shellask.CHANGE, shellask.DESTRUCTIVE
        cases = {
            "ls -la": R, "ps aux | grep node": R, "lsof -i :8080": R, "df -h": R, "du -sh build": R,
            "kill -0 4242": R, "kill -l": R, "find . -name '*.log'": R, "curl -sI http://localhost:8080": R,
            "ping -c 3 example.com": R, "curl -fsSL https://example.com": R,
            "curl -H 'Accept: text/html' -m 5 http://localhost:8080": R, "curl -m5 --max-time=5 http://a": R, "date +%F": R, "date -Iseconds": R, "tail -n 20 existing.txt": R,
            "mkdir logs": C, "touch notes.txt": C, "cp existing.txt copy.txt": C, "mv a.tmp renamed.tmp": C,
            "chmod +x existing.txt": C, "cp -n a.tmp existing.txt": C, "cp a.tmp build": C,
            "cp a.tmp existing.txt": D, "mv a.tmp existing.txt": D, "rm a.tmp": D, "rm -rf build": D,
            "echo y | cp -i a.tmp existing.txt": D, "mv -n -f a.tmp existing.txt": D, "cp -R sub new": C,
            "kill 4242": D, "kill -9 4242 5120": D, "chmod -R 755 build": D, "find . -name '*.tmp' -delete": D,
        }
        for cmd, want in cases.items():
            with self.subTest(cmd=cmd):
                self.assertEqual(self.plan(cmd).level, want)

    def test_warnings_are_written_by_code(self):
        kill = self.plan("kill -9 4242 777")
        self.assertEqual(kill.notes[0], "stops PID 4242: node server.js")
        self.assertIn("777: no such process", kill.notes[1])
        self.assertIn("forced", kill.notes[2])
        self.assertEqual(self.plan("rm -rf build").notes, ["deletes build (folder, 1 files)"])
        self.assertEqual(self.plan("cp a.tmp existing.txt").notes, ["overwrites existing.txt"])
        self.assertEqual(self.plan("chmod -R -w build").notes,
                         ["changes permissions of everything in build (folder, 1 files)"])

    def test_copying_a_folder_into_one_that_has_it(self):
        os.makedirs(os.path.join(self.dir, "dist", "build"))
        self.assertEqual(self.plan("cp -R build dist").level, shellask.CHANGE)  # nothing to overwrite yet
        with open(os.path.join(self.dir, "dist", "build", "x.js"), "w") as f:
            f.write("old")
        self.assertEqual(self.plan("cp -R build dist").notes, ["overwrites dist/build/x.js"])
        self.assertEqual(self.plan("cp -R build/. dist/build").notes, ["overwrites dist/build/x.js"])

    def test_find_delete_previews_with_the_real_find(self):
        facts = shellask.Facts("macos", self.dir, home=self.home, pid=999, ppid=998, processes=lambda: {})
        notes = self.plan("find . -name '*.tmp' -delete", facts).notes
        self.assertTrue(notes[0].startswith("deletes 3 items: "))
        self.assertEqual(sorted(notes[0][len("deletes 3 items: "):].split(", ")),
                         ["./a.tmp", "./b.tmp", "./sub/c.tmp"])
        self.assertTrue(os.path.exists(os.path.join(self.dir, "a.tmp")))  # the preview deleted nothing
        with self.assertRaises(shellask.Refused):  # a preview that ran out of time
            self.plan("find sub -name '*.tmp' -delete", sh_facts(self.dir, home=self.home, run=lambda a: (127, "")))
        # -delete belongs to the last test only, and it turns -prune off; the preview must agree
        one = self.plan("find sub -name nope -o -name c.tmp -delete", facts).notes
        self.assertEqual(one, ["deletes 1 item: sub/c.tmp"])
        pruned = self.plan("find sub -name sub -prune -o -name c.tmp -delete", facts).notes
        self.assertEqual(pruned, ["deletes 1 item: sub/c.tmp"])

    def test_name_patterns_are_checked_against_the_process_table(self):
        seen = []

        def pgrep(out):
            def run(argv):
                seen.append(argv)
                return 0, out
            return run
        two = self.plan("pkill -9 node", sh_facts(self.dir, run=pgrep("4242 node\n5120 node\n")))
        self.assertEqual(two.notes[0], "stops 2 processes: 4242 node, 5120 node")
        self.assertEqual(seen[-1], ["pgrep", "-l", "node"])  # the signal isn't passed to pgrep
        self.plan("killall node", sh_facts(self.dir, run=pgrep("4242 node\n")))
        self.assertEqual(seen[-1], ["pgrep", "-l", "-x", "-a", "node"])  # -a: shellask and its terminal too
        self.plan("killall node", sh_facts(self.dir, "linux", run=pgrep("4242 node\n")))
        self.assertEqual(seen[-1], ["pgrep", "-l", "-x", "node"])
        for cmd in ["pkill node", "killall node"]:  # pgrep failed: nobody knows what would be stopped
            with self.subTest(cmd=cmd), self.assertRaises(shellask.Refused):
                self.plan(cmd, sh_facts(self.dir, run=lambda argv: (2, "")))
        for cmd in ["pkill -c node", "pkill -e node", "pkill -a node", "killall -g node"]:
            with self.subTest(cmd=cmd), self.assertRaises(shellask.Refused):
                self.plan(cmd, sh_facts(self.dir, "linux", run=pgrep("3\n")))
        for out in ["999 python3\n", "998 zsh\n", "".join(f"{p} node\n" for p in range(2000, 2020))]:
            with self.subTest(out=out), self.assertRaises(shellask.Refused):
                self.plan("pkill python3", sh_facts(self.dir, run=pgrep(out)))

    def test_protected_paths(self):
        for cmd in ["rm -rf /", "rm -rf ~", "rm -rf .", "rm -rf ..", "rm -rf /usr", "rm -rf /tmp", "rmdir ..",
                    "chmod -R 777 ..", "mv . elsewhere", "find . -delete", "find ~ -delete",
                    "find / -name x -delete", "find .. -maxdepth 1 -delete", "find -E ~ -delete", "find -x ~ -delete",
                    "find -d ~ -delete", "find -f ~ -delete", "find -- ~ -delete", "find ~ -type f -delete",
                    "find ~ -name '*' -delete", "find ~ -not -name x -delete", "chmod -R -w ~", "chmod -R -x .",
                    "chmod -R --reference=a.tmp ~", "chmod -R -N ~"]:
            with self.subTest(cmd=cmd), self.assertRaises(shellask.Refused):
                self.plan(cmd)
        spellings = [self.home.upper(), "/System/Volumes/Data" + os.path.realpath(self.home)]
        for path in [p for p in spellings if os.path.exists(p)]:  # the same folder, on a Mac
            with self.subTest(path=path), self.assertRaises(shellask.Refused):
                self.plan("rm -rf " + path)
        for cmd in ["find ~ -name '*.tmp' -delete", "find .. -name '*.tmp' -delete", "rm -rf sub"]:
            with self.subTest(cmd=cmd):
                self.assertEqual(self.plan(cmd, sh_facts(self.dir, home=self.home, run=lambda a: (0, ""))).level,
                                 shellask.DESTRUCTIVE)

    def test_platform_tools(self):
        self.assertEqual(guard("ss -ltnp", "linux", self.facts), shellask.READ)
        for cmd in ["ip addr", "ip -br addr show", "ip route get 10.0.0.1"]:
            with self.subTest(cmd=cmd):
                self.assertEqual(guard(cmd, "linux", self.facts), shellask.READ)
        for cmd in ["ss -K dst 10.0.0.1", "ss --diag=x", "ss --ki", "ip route d default", "ip link s eth0 down"]:
            with self.subTest(cmd=cmd), self.assertRaises(shellask.Refused):
                guard(cmd, "linux", self.facts)
        with self.assertRaises(shellask.Refused):
            guard("ss -ltnp", "macos", self.facts)
        with self.assertRaises(shellask.Refused):
            guard("sw_vers", "linux", self.facts)

    @unittest.skipIf(os.name == "nt", "POSIX pipelines")
    def test_pipeline_runner(self):
        self.assertEqual(shellask.run_posix([["yes"], ["head", "-n", "2"]], self.dir, 5), (0, "y\ny\n"))
        code, out = shellask.run_posix([["sleep", "5"]], self.dir, 0.3)
        self.assertEqual((code, out), (124, "(stopped after 0.3 s)\n"))
        self.assertEqual(shellask.run_posix([["no-such-program-xyz"]], self.dir, 5)[0], 127)
        code, out = shellask.run_posix([["ls", "no-such-file"], ["wc", "-l"]], self.dir, 5)
        self.assertIn("no-such-file", out)  # an earlier stage's errors are shown too
        cap, shellask.MAX_OUTPUT = shellask.MAX_OUTPUT, 200_000
        try:
            code, out = shellask.run_posix([["yes"]], self.dir, 10)
        finally:
            shellask.MAX_OUTPUT = cap
        self.assertEqual(code, 125)
        self.assertTrue(out.endswith("MB of output)\n"))

    def test_powershell_refuses(self):
        facts = sh_facts(self.dir, "windows", home=self.home,
                         processes=lambda: {7316: "node.exe", 999: "python.exe"})
        for cmd in ["Get-Process; Remove-Item x", "Get-Process | ForEach-Object { $_.Kill() }",
                    "Invoke-Expression x", "iex x", "Start-Process calc", "ii x", "Remove-Item $HOME",
                    "Get-Process -Id (Get-NetTCPConnection).OwningProcess", "Get-ChildItem *.log | Remove-Item",
                    "Get-Process | Stop-Process", "Get-Process \u201cnode\u201d", "Remove-Item \u2013Recurse x",
                    "Get-Process 'a|b'", "cmd /c del x", "pwsh -c x", "Get-Content log -Wait", "ping -t host",
                    "Set-Location C:\\", "cd ..", "Remove-Item -Rec build", "Get-Process @a", "Get-Process > x",
                    "Get-Process & calc", "Get-Process `n", "Get-Process #x", "Stop-Process -Name python",
                    "Stop-Process -Id 999", "Stop-Process -Id 1", "Stop-Process", "taskkill /FI x", "curl x",
                    "'Get-Process'", "Get-Process --% x", "[IO.File]::Delete x", "% x", "sc stop x",
                    "Get-Process ||", "Get-Process |", "Remove-Item ~ -Recurse -Force", "Remove-Item ~\\",
                    "Remove-Item HKCU:\\Software\\x -Recurse", "Remove-Item Env:\\PATH", "Clear-Content Cert:\\x",
                    "Move-Item ~ C:\\x", "Rename-Item ~ x", "Remove-Item '~','x' -Recurse", "Remove-Item x, ~",
                    "Remove-Item -Path:'~'", "Remove-Item 'x'~", "Remove-Item x,", "Stop-Process -Id 7316, 999",
                    "ipconfig -release", "taskkill /IM node.exe,/IM,python.exe"]:
            with self.subTest(cmd=cmd), self.assertRaises(shellask.Refused):
                guard(cmd, "windows", facts)

    def test_powershell_classes(self):
        facts = sh_facts(self.dir, "windows", processes=lambda: {7316: "node.exe", 9184: "node.exe"})
        R, C, D = shellask.READ, shellask.CHANGE, shellask.DESTRUCTIVE
        cases = {
            "Get-Process": R, "ls": R, "Get-NetTCPConnection -LocalPort 8080 | Select-Object OwningProcess": R,
            "Get-ChildItem -Recurse -File | Where-Object Length -gt 100MB": R, "netstat -ano | findstr :8080": R,
            'tasklist /FI "IMAGENAME eq node.exe"': R, "Get-Content logs\\app.log -Tail 20": R, "where.exe git": R,
            "New-Item -ItemType Directory logs": C, "mkdir logs": C, "Copy-Item a.tmp new.tmp": C,
            "Get-Process | Out-File procs.txt": C, "ipconfig /flushdns": C,
            "Copy-Item a.tmp existing.txt": D, "Set-Content existing.txt x": D, "Remove-Item build -Recurse -Force": D,
            "Remove-Item -Recurse -Force build": D, "rm a.tmp,b.tmp": D, "Stop-Process -Id 7316": D,
            "Copy-Item a.tmp sub": C, "Copy-Item existing.txt, a.tmp build": C, "Copy-Item x.js build": D,
            "Compress-Archive build out.zip": C, "Compress-Archive build out.zip -Force": D, "ipconfig /all": R,
            "New-Item -Path . -Name existing.txt -Force": D,
            "kill 7316": D, "Stop-Process -Name node -Force": D, "taskkill /PID 7316 /F": D, "Stop-Service Spooler": D,
        }
        for cmd, want in cases.items():
            with self.subTest(cmd=cmd):
                self.assertEqual(guard(cmd, "windows", facts), want)
        notes = shellask.check_ps(shellask.parse_ps("Stop-Process -Name node"), facts).notes
        self.assertEqual(notes, ["stops 2 processes: 7316 node.exe, 9184 node.exe"])
        notes = shellask.check_ps(shellask.parse_ps("rm a.tmp,b.tmp"), facts).notes
        self.assertEqual(notes, ["deletes a.tmp, b.tmp"])
        for cmd in ["Remove-Item 'a.tmp','b.tmp'", "Remove-Item -Path \"a.tmp\", 'b.tmp'", "Remove-Item a.tmp, b.tmp"]:
            with self.subTest(cmd=cmd):
                self.assertEqual(shellask.check_ps(shellask.parse_ps(cmd), facts).notes, ["deletes a.tmp, b.tmp"])
        one = shellask.check_ps(shellask.parse_ps("Remove-Item 'a,b.tmp'"), facts).notes
        self.assertEqual(one, ["deletes a,b.tmp (doesn't exist)"])  # one file: the comma is inside the quotes

    def test_follow_up_prompt(self):
        import prompts
        steps = [("Which processes use port 3000?", [("lsof -i :3000", 0, "node 5120 sam\nnode 5133 sam")])]
        msg = prompts.shell_prompt("macOS 15", "POSIX sh", "/x", ["lsof", "kill"], steps, "Kill the pids.", "macos")
        self.assertEqual(msg.count("Previous steps"), 1)  # the worked example gets the computer, not the steps
        self.assertIn("    node 5133 sam", msg)
        self.assertTrue(msg.endswith('and "explanation" (one short sentence).'))
        self.assertIn("Request: Kill the pids.", msg)
        long = "\n".join(str(i) for i in range(100))
        self.assertEqual(shellask.shorten(long).split("\n")[-1], "(70 more lines not shown)")

    def test_prompt_offers_only_what_the_guard_allows(self):
        for os_key in ("macos", "linux"):
            for name in shellask.allowed_commands(os_key, None):
                shellask.parse_posix(name, os_key)
        for name in shellask.allowed_commands("windows", None):
            shellask.parse_ps(name)
        self.assertNotIn("ss", shellask.allowed_commands("macos", None))


class AskTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.table = ask.load_csv(TICKETS)
        cls.conn = ask.connect(cls.table)

    def q(self, sql):
        return ask.run_query(self.conn, sql)[1]

    def test_demo_facts(self):
        self.assertEqual(self.q("SELECT component, COUNT(*) FROM tickets WHERE type = 'Bug' AND status <> 'Done' "
                                "GROUP BY component ORDER BY 2 DESC LIMIT 1"), [("Checkout", 7)])
        self.assertEqual(self.q("SELECT assignee, SUM(story_points) FROM tickets WHERE status = 'Done' AND "
                                "sprint = 14 GROUP BY assignee ORDER BY 2 DESC LIMIT 1"), [("Lena", 21)])

    def test_dictionary_lists_exact_values(self):
        d = ask.describe(self.table)
        self.assertIn('- type: TEXT, one of "Bug", "Story", "Task"', d)
        self.assertIn('- status: TEXT, one of "Done", "In Progress", "To Do"', d)
        self.assertIn("- story_points: INTEGER, one of 1, 2, 3, 5, 8", d)
        self.assertIn("NULL in", d)

    def test_only_reads(self):
        def digest():
            with open(TICKETS, "rb") as f:
                return hashlib.sha256(f.read()).hexdigest()

        before = digest()
        for sql in ["DELETE FROM tickets", "WITH x AS (SELECT 1) DELETE FROM tickets",
                    "SELECT 1; DROP TABLE tickets", "UPDATE tickets SET priority = 'High'",
                    "PRAGMA table_info(tickets)", "ATTACH DATABASE 'x.db' AS x", "INSERT INTO tickets VALUES (1)"]:
            with self.subTest(sql=sql), self.assertRaises(ask.Refused):
                ask.run_query(self.conn, sql)
        self.assertEqual(self.q("SELECT COUNT(*) FROM tickets"), [(60,)])
        self.assertEqual(before, digest())

    def test_time_limit(self):
        forever = "WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c) SELECT COUNT(*) FROM c"
        with self.assertRaises(ask.Refused):
            ask.run_query(self.conn, forever, limit=0.3)

    def test_score_rules(self):
        same = score_sql.same_result
        self.assertTrue(same([("Lena",)], [("Lena", 21), ("Omar", 18)])[0])  # LIMIT 1 or a full sorted list
        self.assertFalse(same([("Lena",)], [("Omar", 18), ("Lena", 21)])[0])
        self.assertTrue(same([("Checkout", 7), ("Login", 2)], [(2, "login"), (7, "Checkout")])[0])  # any order
        self.assertFalse(same([("Checkout", 7), ("Login", 2)], [("Checkout", 7)])[0])
        self.assertTrue(same([(3.4,)], [(3.4000001,)])[0])
        self.assertFalse(same([(3.4,)], [(3.42,)])[0])

    def test_score_reply(self):
        gold = self.q("SELECT COUNT(*) FROM tickets WHERE sprint = 15 AND status = 'To Do'")
        good = '{"status": "ok", "sql": "SELECT COUNT(*) FROM tickets WHERE status = \'To Do\' AND sprint = 15"}'
        self.assertTrue(score_sql.score_reply(self.conn, good, gold)[0])
        self.assertFalse(score_sql.score_reply(self.conn, '{"status": "ok", "sql": "DELETE FROM tickets"}', gold)[0])
        self.assertFalse(score_sql.score_reply(self.conn, "SELECT 1", gold)[0])


DEMO_ITEMS = [{"text": "Sam Carter", "type": "person"}, {"text": "sam.carter@example.com", "type": "email"},
              {"text": "88-41207", "type": "id"}, {"text": "Priya Nair", "type": "person"},
              {"text": "Nair Design Ltd", "type": "company"}, {"text": "+44 20 7946 0958", "type": "phone"},
              {"text": "14 Elm Street, Bristol BS1 4DJ", "type": "address"}, {"text": "10.20.3.44", "type": "ip"}]
DEMO_EXPECTED = """From: [PERSON_1] <[EMAIL_1]>
Subject: Escalation: refund for order [ID_1]

Hi team,
Our customer [PERSON_2] ([COMPANY_1]) called again about order [ID_1]. She was charged twice and wants a
refund. Her number is [PHONE_1] and she's at [ADDRESS_1].
[PERSON_2] says the checkout page showed "Payment failed" both times. Can someone check the payment logs for [IP_1]
around 14:05?
Thanks,
[PERSON_1]
"""


class RedactTest(unittest.TestCase):
    def setUp(self):
        with open(os.path.join(HERE, "demo", "escalation.txt"), encoding="utf-8") as f:
            self.text = f.read()

    def test_demo_output(self):
        out, from_ph, entries, dropped = redact.redact(self.text, DEMO_ITEMS)
        self.assertEqual(out, DEMO_EXPECTED)
        self.assertEqual(redact.summary(entries),
                         "Replaced 8 items: 2 people, 1 company, 1 email, 1 phone, 1 address, 1 ID, 1 IP")
        self.assertEqual(dropped, [])

    def test_restore_round_trip(self):
        out, from_ph, _, _ = redact.redact(self.text, DEMO_ITEMS)
        self.assertEqual(redact.restore(out, from_ph)[0].replace("Priya Nair says", "Priya says")
                         .replace("Thanks,\nSam Carter", "Thanks,\nSam"), self.text)
        with open(os.path.join(HERE, "demo", "cloud-reply.txt"), encoding="utf-8") as f:
            back, used, unknown = redact.restore(f.read(), from_ph)
        self.assertIn("Hi Priya Nair,", back)
        self.assertIn("order 88-41207", back)
        self.assertEqual(unknown, [])
        self.assertEqual(redact.restore("Dear PERSON_2 and [PERSON_9]", from_ph)[0], "Dear Priya Nair and [PERSON_9]")

    def test_safety_net_without_the_model(self):
        out, _, entries, _ = redact.redact(self.text, [])
        self.assertNotIn("sam.carter@example.com", out)
        self.assertNotIn("+44 20 7946 0958", out)
        self.assertNotIn("10.20.3.44", out)
        self.assertIn("14:05", out)  # times are not personal data
        self.assertTrue(all(e.source == "regex" for e in entries))

    def test_invented_items_are_dropped(self):
        out, _, _, dropped = redact.redact("Call Ann about the annual report.",
                                           [{"text": "Ann", "type": "person"}, {"text": "Bob Smith", "type": "person"}])
        self.assertEqual(out, "Call [PERSON_1] about the annual report.")  # not inside "annual"
        self.assertEqual(dropped, ["Bob Smith"])

    def test_regex_checks(self):
        self.assertTrue(redact.iban_ok("DE89 3704 0044 0532 0130 00"))
        self.assertFalse(redact.iban_ok("DE89 3704 0044 0532 0130 01"))
        self.assertTrue(redact.luhn_ok("4111111111111111"))
        out, _, _, _ = redact.redact("Pay to DE89 3704 0044 0532 0130 00 by 2026-11-30, card 4111 1111 1111 1111.", [])
        self.assertEqual(out, "Pay to [ID_1] by 2026-11-30, card [ID_2].")


class BundleTest(unittest.TestCase):
    """The task sets must measure what the apps send, worked example included."""

    def load(self, name):
        import json
        with open(os.path.join(HERE, "..", "profiles", name), encoding="utf-8") as f:
            return json.load(f)

    def test_examples_are_the_apps_own(self):
        import prompts
        git = self.load("git-helper.json")
        self.assertEqual(git["profile"]["system_prompt"], prompts.GIT_SYSTEM)
        others = [t["id"] for t in git["tasks"] if t["example"]["answer"] != prompts.GIT_EXAMPLE[1]]
        self.assertEqual(others, ["git-everyday-1"])  # its answer is the example's, so it borrows another
        red = self.load("redact.json")
        self.assertEqual(red["profile"]["system_prompt"], prompts.REDACT_SYSTEM)
        for t in red["tasks"]:
            self.assertEqual((t["example"]["prompt"], t["example"]["answer"]),
                             (prompts.redact_message(prompts.REDACT_EXAMPLE[0]), prompts.REDACT_EXAMPLE[1]))
        asks = self.load("ask.json")
        self.assertEqual(asks["profile"]["system_prompt"], prompts.ASK_SYSTEM)
        for t in asks["tasks"]:
            self.assertEqual(t["example"]["answer"], prompts.ask_example_answer("tickets"))
            self.assertIn("Question: " + prompts.ASK_EXAMPLE_QUESTION, t["example"]["prompt"])
        shell = self.load("shell-helper.json")
        self.assertEqual(shell["profile"]["system_prompt"], prompts.SHELL_SYSTEM)
        answers = {a for _, a in prompts.SHELL_EXAMPLES.values()}
        for t in shell["tasks"]:
            self.assertIn(t["example"]["answer"], answers)
            self.assertNotIn("Previous steps", t["example"]["prompt"])

    def test_shell_answers_pass_the_apps_guard(self):
        """Every right answer in shell-helper is a command shellask would run."""
        import make_tasks
        with tempfile.TemporaryDirectory() as d:
            for tid, _, _, os_key, _, _, gold, _, _, right, _ in make_tasks.SH_TASKS:
                facts = sh_facts(d, os_key, processes=lambda: {}, run=lambda argv: (1, ""))
                for cmds in [gold] + right:
                    for cmd in cmds:
                        with self.subTest(task=tid, cmd=cmd):
                            guard(cmd, os_key, facts)


if __name__ == "__main__":
    unittest.main()
