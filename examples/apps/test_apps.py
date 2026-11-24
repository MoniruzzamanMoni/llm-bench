#!/usr/bin/env python3
"""Offline tests for the example apps: no model needed.

    python3 -m unittest discover -s examples/apps -p 'test_*.py'
"""
import hashlib
import os
import sqlite3
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import ask  # noqa: E402
import gitask  # noqa: E402
import redact  # noqa: E402
import score_sql  # noqa: E402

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


if __name__ == "__main__":
    unittest.main()
