#!/usr/bin/env python3
"""shellask: plain English -> terminal commands, run only after you approve them.

    python3 shellask.py "which process is using port 8080?"      # then follow-ups, such as "kill it"
    python3 shellask.py                                           # start with an empty session
    python3 shellask.py --dry-run --once "delete the build folder"

macOS and Linux get POSIX commands, which run without a shell; Windows gets PowerShell. The model proposes at
most 3 commands. Code (not the model) checks each one against a list of allowed commands, rates its risk, writes
the warning, and runs nothing until you approve it: Enter for read-only commands, "y" for changes, the word "yes"
for destructive ones. A follow-up request sees the previous steps and their output.
"""
import argparse
import base64
import csv
import fnmatch
import glob
import io
import os
import platform
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
import time
from typing import Callable, Dict, List, NamedTuple, Optional, Sequence, Tuple

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from local_llm import LLMError, ask_json  # noqa: E402
from prompts import SHELL_SCHEMA, SHELL_SYSTEM, ShellStep, shell_prompt  # noqa: E402

DEFAULT_MODEL = os.environ.get("SHELLASK_MODEL", "qwen2.5-coder:3b")

READ, CHANGE, DESTRUCTIVE = "read-only", "makes changes", "DESTRUCTIVE"
RANK = {READ: 0, CHANGE: 1, DESTRUCTIVE: 2}

MAX_STEPS = 3       # previous steps sent with a follow-up
MAX_LINES = 30      # lines of each command's output sent to the model
MAX_CHARS = 3000    # characters of each command's output sent to the model
MAX_MATCHES = 10    # pkill, killall and Stop-Process -Name may stop at most this many processes
SHOW_LINES = 500    # lines of output printed on screen
MAX_OUTPUT = 10_000_000  # bytes of output a command may write before it is stopped

SHELL_LABEL = {"macos": "POSIX sh", "linux": "POSIX sh", "windows": "Windows PowerShell 5.1"}


class Refused(Exception):
    """A proposed command that shellask will not run."""


class Verdict(NamedTuple):
    level: str
    notes: List[str]  # what a destructive command would do, written by code for the warning


class Facts:
    """What the checks know about the machine. Tests pass fakes for the process table and `run`."""

    def __init__(self, os_key: str, cwd: str, home: Optional[str] = None, pid: Optional[int] = None,
                 ppid: Optional[int] = None, processes: Optional[Callable[[], Dict[int, str]]] = None,
                 run: Optional[Callable[[List[str]], Tuple[int, str]]] = None):
        self.os = os_key
        self.cwd = os.path.abspath(cwd)
        self.home = home or os.path.expanduser("~")
        self.pid = pid if pid is not None else os.getpid()
        self.ppid = ppid if ppid is not None else os.getppid()
        self._processes = processes or (lambda: live_processes(os_key))
        self._table: Optional[Dict[int, str]] = None
        self.run = run or (lambda argv: run_capture(argv, self.cwd))

    def processes(self) -> Dict[int, str]:
        """{pid: description} of the running processes, read once per check."""
        if self._table is None:
            self._table = self._processes()
        return self._table

    def abspath(self, path: str) -> str:
        return os.path.normpath(os.path.join(self.cwd, path))


# ================================================================================================ helpers


def check_chars(cmd: str) -> None:
    """Line breaks, control characters and typographic punctuation are refused on every system: PowerShell reads
    curly quotes and long dashes as real quotes and dashes, so what it runs would differ from what was checked."""
    for ch in cmd:
        if ch in "\r\n" or (ord(ch) < 32 and ch != "\t") or ord(ch) == 127:
            raise Refused("contains a line break or a control character")
        if ord(ch) > 127 and not ch.isalnum():
            raise Refused(f"contains {ch!r}; only plain ASCII quotes, dashes and symbols are allowed")


def split_opts(args: Sequence[str], value_opts: Sequence[str] = ()) -> Tuple[List[str], Dict[str, str], List[str]]:
    """(flags, {option: value} for options that take one, positional arguments)."""
    flags: List[str] = []
    values: Dict[str, str] = {}
    pos: List[str] = []
    i = 0
    while i < len(args):
        a = args[i]
        if a == "--":
            pos += list(args[i + 1:])
            break
        if a.startswith("-") and a != "-":
            if a in value_opts and i + 1 < len(args):
                values[a] = args[i + 1]
                i += 2
                continue
            flags.append(a)
        else:
            pos.append(a)
        i += 1
    return flags, values, pos


def has(flags: Sequence[str], shorts: str = "", longs: Sequence[str] = ()) -> bool:
    """Whether a flag is given: a long option (or --opt=value), or a short letter alone or in a cluster (-rf).
    Programs accept a long option cut short (--outp for --output), so a cut one counts too."""
    for f in flags:
        if f.startswith("--"):
            name = f.split("=", 1)[0]
            if len(name) > 2 and any(lo.startswith(name) for lo in longs):
                return True
        elif any(c in f[1:] for c in shorts):
            return True
    return False


def short_list(items: Sequence[str], limit: int = 8) -> str:
    if not items:
        return "(none right now)"
    head = ", ".join(items[:limit])
    return head + (f" and {len(items) - limit} more" if len(items) > limit else "")


def count_files(path: str, cap: int = 100000) -> int:
    n = 0
    for _, _, files in os.walk(path):
        n += len(files)
        if n >= cap:
            break
    return n


def describe_targets(paths: Sequence[str], facts: Facts, recursive: bool) -> List[str]:
    out = []
    for p in paths:
        full = facts.abspath(p)
        if os.path.isdir(full) and not os.path.islink(full):
            out.append(f"{p} (folder, {count_files(full)} files)" if recursive else f"{p} (folder)")
        elif os.path.lexists(full):
            out.append(p)
        else:
            out.append(f"{p} (doesn't exist)")
    return out


# Folders that are never a target of a delete, a move or a recursive permission change, besides the disk's root,
# top-level folders, the home folder and the folders above it, and the working folder and the folders above it.
SYSTEM_DIRS = ["/private/tmp", "/private/var", "/private/etc", "/usr/local", "/usr/bin", "/usr/lib", "/usr/sbin",
               "/usr/share", "/System/Library", "/opt/homebrew", "/var/lib", "/var/log", "/var/tmp",
               "C:\\Windows\\System32", "C:\\ProgramData"]
MAC_DATA = "/System/Volumes/Data"  # macOS shows the whole disk under this folder a second time


def canonical(path: str) -> str:
    real = os.path.normcase(os.path.realpath(path))
    if (real + "/").lower().startswith(MAC_DATA.lower() + "/"):
        real = real[len(MAC_DATA):] or "/"
    return real


def same_item(a: str, b: str) -> bool:
    """Whether two paths name one item. The text isn't enough: on most Macs /users/sam is /Users/sam."""
    if a == b:
        return True
    try:
        return os.path.samefile(a, b)
    except (OSError, ValueError):
        return False


def is_above(path: str, inner: str) -> bool:
    """Whether path is a folder above inner."""
    up = os.path.dirname(inner)
    while up != inner:
        if same_item(path, up):
            return True
        inner, up = up, os.path.dirname(up)
    return False


def protected_reason(full: str, facts: Facts, lenient: bool = False) -> Optional[str]:
    """Why a path may not be deleted or moved, or None. lenient (find with a filter, which deletes only what
    matches inside the path) allows the home folder, the working folder and the folders above it."""
    real, home, cwd = canonical(full), canonical(facts.home), canonical(facts.cwd)
    parent = os.path.dirname(real)
    if parent == real:
        return "the top of the disk"
    if os.path.dirname(parent) == parent or any(same_item(real, canonical(d)) for d in SYSTEM_DIRS):
        return "a system folder"
    if same_item(real, home) and not lenient:
        return "your home folder"
    if is_above(real, home):
        return "a folder that contains your home folder"
    if not lenient and (same_item(real, cwd) or is_above(real, cwd)):
        return "the folder shellask works in, or a folder above it"
    return None


def check_paths(paths: Sequence[str], facts: Facts, verb: str, lenient: bool = False) -> None:
    for p in paths:
        why = protected_reason(facts.abspath(p), facts, lenient)
        if why:
            raise Refused(f"would {verb} {p}, {why}")


def check_pid(pid: int, facts: Facts) -> None:
    if pid <= 0:
        raise Refused(f"targets PID {pid}, which means a whole group or every process")
    if pid == 1:
        raise Refused("targets PID 1, the system's first process")
    if pid == facts.pid:
        raise Refused("would stop shellask itself")
    if pid == facts.ppid:
        raise Refused("would stop the terminal shell running shellask")


def check_matches(matches: Dict[int, str], facts: Facts, what: str) -> List[str]:
    """Refuse when a name pattern would stop shellask, its terminal, or too many processes; else describe it."""
    if facts.pid in matches or facts.ppid in matches:
        raise Refused(f"{what} would also stop shellask or the terminal running it")
    if len(matches) > MAX_MATCHES:
        raise Refused(f"{what} matches {len(matches)} processes; name fewer")
    if not matches:
        return [f"{what} matches no process right now"]
    return [f"stops {len(matches)} process{'es' if len(matches) > 1 else ''}: "
            + short_list([f"{p} {d}" for p, d in sorted(matches.items())])]


def describe_pids(pids: Sequence[int], facts: Facts, forced: bool) -> List[str]:
    table = facts.processes()
    out = []
    for p in pids:
        out.append(f"stops PID {p}: {table[p]}" if p in table else f"PID {p}: no such process right now")
    if forced:
        out.append("forced: the programs can't save their work or clean up")
    return out


# ================================================================================================ POSIX (macOS, Linux)


class Token(NamedTuple):
    text: str
    quoted: bool     # some part was quoted or escaped
    wildcard: bool   # has an unquoted * ? or [
    tilde: bool      # starts with an unquoted ~


def tokenize_posix(cmd: str) -> List[List[Token]]:
    """Split a command into pipeline stages of words, the way sh would, refusing everything but plain words,
    quotes and |. Nothing here is ever handed to a shell."""
    check_chars(cmd)
    stages: List[List[Token]] = [[]]
    buf: List[str] = []
    state = {"in": False, "quoted": False, "wild": False, "tilde": False}

    def end() -> None:
        if state["in"]:
            stages[-1].append(Token("".join(buf), state["quoted"], state["wild"], state["tilde"]))
        buf.clear()
        state.update({"in": False, "quoted": False, "wild": False, "tilde": False})

    i, n = 0, len(cmd)
    while i < n:
        c = cmd[i]
        if c in " \t":
            end()
            i += 1
        elif c == "|":
            end()
            if cmd[i + 1:i + 2] == "|":
                raise Refused("uses || (only | may join commands)")
            stages.append([])
            i += 1
        elif c == "'":
            j = cmd.find("'", i + 1)
            if j < 0:
                raise Refused("has an unclosed quote")
            buf.append(cmd[i + 1:j])
            state["in"] = state["quoted"] = True
            i = j + 1
        elif c == '"':
            state["in"] = state["quoted"] = True
            i += 1
            while True:
                if i >= n:
                    raise Refused("has an unclosed quote")
                c = cmd[i]
                if c == '"':
                    i += 1
                    break
                if c in "$`":
                    raise Refused(f"uses {c} (variables and command substitution aren't allowed)")
                if c == "\\" and i + 1 < n and cmd[i + 1] in '"\\$`':
                    buf.append(cmd[i + 1])
                    i += 2
                    continue
                buf.append(c)
                i += 1
        elif c == "\\":
            if i + 1 >= n:
                raise Refused("ends with a backslash")
            buf.append(cmd[i + 1])
            state["in"] = state["quoted"] = True
            i += 2
        elif c in "$`":
            raise Refused(f"uses {c} (variables and command substitution aren't allowed)")
        elif c in ";&<>(){}":
            raise Refused(f"uses {c!r} (only | may join commands, and nothing may redirect)")
        elif c == "#" and not state["in"]:
            raise Refused("contains a comment (#)")
        else:
            if c == "~" and not state["in"]:
                state["tilde"] = True
            if c in "*?[":
                state["wild"] = True
            buf.append(c)
            state["in"] = True
            i += 1
    end()
    if any(not s for s in stages):
        raise Refused("has an empty part around |" if len(stages) > 1 else "is empty")
    return stages


def parse_posix(cmd: str, os_key: str) -> List[List[Token]]:
    """Syntax and the program of every stage. Options and targets are checked after expansion."""
    stages = tokenize_posix(cmd)
    for st in stages:
        prog = st[0]
        name = prog.text
        if prog.wildcard or prog.tilde or "/" in name:
            raise Refused(f"runs {name} by its path; only the commands on the list are allowed")
        if name in POSIX_REFUSE_WHY:
            raise Refused(POSIX_REFUSE_WHY[name])
        tool = POSIX_TOOLS.get(name)
        if tool is None or tool[1] not in ("both", os_key):
            raise Refused(f"uses {name}, which shellask doesn't run")
    return stages


def expand_posix(stages: List[List[Token]], cwd: str, home: str) -> List[List[str]]:
    """~ and wildcards, expanded by code the way sh would. The warning and the run both use this result."""
    out: List[List[str]] = []
    for st in stages:
        argv: List[str] = []
        for tok in st:
            t = tok.text
            if tok.tilde:
                if t == "~" or t.startswith("~/"):
                    t = home + t[1:]
                else:
                    raise Refused(f"uses {t.split('/')[0]} (another user's home folder)")
            if tok.wildcard:
                if tok.quoted:
                    raise Refused(f"mixes quotes and wildcards in {tok.text}")
                pattern = t if os.path.isabs(t) else os.path.join(glob.escape(cwd), t)
                hits = sorted(glob.glob(pattern))
                if not hits:
                    raise Refused(f"uses {tok.text}, which matches no files")
                argv += hits if os.path.isabs(t) else [os.path.relpath(h, cwd) for h in hits]
            else:
                argv.append(t)
        out.append(argv)
    return out


# ---------------------------------------------------------------------------------------------- POSIX rules
# Each rule takes the expanded words (program first) and returns a Verdict, or raises Refused.

Rule = Callable[[List[str], Facts], Verdict]


def read(argv: List[str], facts: Facts) -> Verdict:
    return Verdict(READ, [])


def change(argv: List[str], facts: Facts) -> Verdict:
    return Verdict(CHANGE, [])


def deny(shorts: str = "", longs: Sequence[str] = (), why: str = "", exact: Sequence[str] = ()) -> Rule:
    """A read-only command with options that are refused."""
    def rule(argv: List[str], facts: Facts) -> Verdict:
        args = argv[1:]
        for a in args:
            if a in exact:
                raise Refused(f"uses {argv[0]} {a}, which {why}")
        flags = [a for a in args if a.startswith("-")]
        if has(flags, shorts, longs):
            bad = next(f for f in flags if has([f], shorts, longs))
            raise Refused(f"uses {argv[0]} {bad}, which {why}")
        return Verdict(READ, [])
    return rule


def r_find(argv: List[str], facts: Facts) -> Verdict:
    for a in argv[1:]:
        if a in ("-exec", "-execdir", "-ok", "-okdir"):
            raise Refused(f"uses find {a}, which runs other programs")
        if a in ("-fprint", "-fprint0", "-fprintf", "-fls"):
            raise Refused(f"uses find {a}, which writes a file")
    if "-delete" not in argv:
        return Verdict(READ, [])
    if argv[-1] != "-delete" or argv.count("-delete") > 1:
        raise Refused("puts -delete before the end; find would delete items before it tests the rest")
    starts: List[str] = []
    expression: List[str] = []
    for a in argv[1:]:
        if not starts and not expression:
            if a in ("-H", "-L", "-P", "--"):
                continue
            if re.fullmatch(r"-[EHLPXdfsx]+|-D|-O\d*|-files0-from", a):
                raise Refused(f"uses find {a} with -delete; start with the folder, such as find . -name x -delete")
        if expression or a.startswith("-") or a in ("(", "!", ")"):
            expression.append(a)
        else:
            starts.append(a)
    check_paths(starts or ["."], facts, "delete files in", lenient=narrows(expression))
    # the same search, printing what -delete would remove; -delete implies -depth, which turns -prune off
    code, out = facts.run([a for a in argv[:-1] if a not in ("-print", "-print0", "-ls")] + ["-depth", "-print"])
    if code == 127:
        raise Refused("deletes what a search finds, and the search took too long to preview; name a smaller folder")
    found = [line for line in out.splitlines() if line.strip()]
    if code != 0 and not found:
        return Verdict(DESTRUCTIVE, ["deletes whatever the search finds (the preview failed)"])
    return Verdict(DESTRUCTIVE, [f"deletes {len(found)} item{'s' if len(found) != 1 else ''}: " + short_list(found)])


FIND_FILTERS = {"-name", "-iname", "-path", "-ipath", "-wholename", "-iwholename", "-regex", "-iregex", "-size",
                "-empty", "-mtime", "-mmin", "-atime", "-amin", "-ctime", "-cmin", "-newer"}


def narrows(expression: Sequence[str]) -> bool:
    """Whether a find expression picks some items by name, size or age. -type f alone, a name of only
    wildcards, "not" and "or" can still match nearly everything, so they don't count."""
    if any(a in ("!", "-not", "-o", "-or", ",") for a in expression):
        return False
    return any(a in FIND_FILTERS and (a == "-empty" or expression[i + 1:i + 2] and expression[i + 1].strip("*?./"))
               for i, a in enumerate(expression))


def r_ping(argv: List[str], facts: Facts) -> Verdict:
    if not any(a == "-c" or (a.startswith("-c") and a[2:].isdigit()) for a in argv[1:]):
        raise Refused("pings forever without -c; add a count, such as -c 4")
    return Verdict(READ, [])


def r_date(argv: List[str], facts: Facts) -> Verdict:
    flags, _, pos = split_opts(argv[1:], ("-r", "-d", "-v", "-f", "--date", "--reference"))
    if any(f == "-s" or f.startswith("--set") for f in flags) or any(not p.startswith("+") for p in pos):
        raise Refused("would set the clock")
    return Verdict(READ, [])


def r_hostname(argv: List[str], facts: Facts) -> Verdict:
    if split_opts(argv[1:])[2]:
        raise Refused("would rename the computer")
    return Verdict(READ, [])


def r_uniq(argv: List[str], facts: Facts) -> Verdict:
    _, _, pos = split_opts(argv[1:], ("-f", "-s", "-w"))
    if len(pos) > 1:
        raise Refused("uses uniq with an output file, which writes a file")
    return Verdict(READ, [])


def r_netstat(argv: List[str], facts: Facts) -> Verdict:
    flags, _, pos = split_opts(argv[1:], ("-p", "-I", "-f"))
    if has(flags, "cw", ("--continuous",)) or any(p.isdigit() for p in pos):
        raise Refused("repeats forever; shellask runs commands that finish")
    return Verdict(READ, [])


def r_lsof(argv: List[str], facts: Facts) -> Verdict:
    if any(a.startswith("-r") or a.startswith("+r") for a in argv[1:]):
        raise Refused("repeats forever (-r); shellask runs commands that finish")
    return Verdict(READ, [])


def r_ifconfig(argv: List[str], facts: Facts) -> Verdict:
    if len(split_opts(argv[1:])[2]) > 1:
        raise Refused("would change network settings")
    return Verdict(READ, [])


def r_ip(argv: List[str], facts: Facts) -> Verdict:
    _, _, pos = split_opts(argv[1:])
    if not pos or pos[0] not in ("addr", "address", "a", "route", "r", "link", "l", "neigh", "n") or \
            (len(pos) > 1 and pos[1] not in ("show", "list", "ls", "get")):
        raise Refused("uses ip in a way that may change network settings; only show, list and get are allowed, "
                      "for addr, route, link and neigh")
    return Verdict(READ, [])


CURL_SHORT = "sSIiLfvk"           # flags that may be clustered: -fsSL
CURL_SHORT_VALUE = "Hm"           # -H header, -m seconds: take a value
CURL_LONG = ("--head", "--include", "--location", "--fail", "--silent", "--show-error", "--verbose", "--insecure",
             "--compressed")
CURL_LONG_VALUE = ("--max-time", "--connect-timeout", "--header")


def r_curl(argv: List[str], facts: Facts) -> Verdict:
    """Only options that read a URL are allowed; anything else might send data or write a file."""
    def check_value(value: str) -> None:
        if value.startswith("@"):
            raise Refused(f"uses curl with a header from {value}, which sends a file's content")

    i = 1
    while i < len(argv):
        a = argv[i]
        if a.startswith("--"):
            name = a.split("=", 1)[0]
            if name in CURL_LONG_VALUE:
                check_value(a.split("=", 1)[1] if "=" in a else "".join(argv[i + 1:i + 2]))
                i += 1 if "=" in a else 2
                continue
            if name not in CURL_LONG:
                raise Refused(f"uses curl {name}; only options that read a page are allowed")
        elif a.startswith("-") and len(a) > 1:
            letters = a[1:]
            for j, c in enumerate(letters):
                if c in CURL_SHORT_VALUE:
                    check_value(letters[j + 1:] or "".join(argv[i + 1:i + 2]))
                    i += 0 if j < len(letters) - 1 else 1  # -m5 has its value inline; -m 5 takes the next word
                    break
                if c not in CURL_SHORT:
                    raise Refused(f"uses curl -{c}; only options that read a page are allowed")
        elif "://" in a and not a.lower().startswith(("http://", "https://")):
            raise Refused(f"uses curl on {a.split('://')[0]}://; only http and https are allowed")
        i += 1
    return Verdict(READ, [])


def r_rmdir(argv: List[str], facts: Facts) -> Verdict:
    check_paths(split_opts(argv[1:])[2], facts, "remove")
    return Verdict(CHANGE, [])


def overwritten(sources: Sequence[str], dest: str, facts: Facts, move: bool) -> List[str]:
    """The files a copy or move would replace. Copying a folder into one that has it already merges the two."""
    full = facts.abspath(dest)
    if not os.path.isdir(full):
        return [dest] if os.path.lexists(full) else []
    hit: List[str] = []
    for s in sources:
        src, base = facts.abspath(s), os.path.basename(facts.abspath(s))
        if not os.path.isdir(src):
            if os.path.lexists(os.path.join(full, base)):
                hit.append(os.path.join(dest, base))
        elif not move:  # mv refuses to replace a folder that has files
            # macOS cp copies what is inside "src/", and every cp what is inside "src/."
            into = "" if s.endswith(("/", "/.")) or s in (".", "..") else base
            for folder, _, files in os.walk(src):
                rel = os.path.normpath(os.path.join(into, os.path.relpath(folder, src)))
                hit += [os.path.normpath(os.path.join(dest, rel, f)) for f in files
                        if os.path.lexists(os.path.join(full, rel, f))]
    return hit


def r_copy(argv: List[str], facts: Facts) -> Verdict:
    """cp and mv: a change, or destructive when it overwrites a file."""
    move = argv[0] == "mv"
    flags, _, pos = split_opts(argv[1:], ("-S", "--suffix"))
    if has(flags, "tT", ("--target-directory", "--no-target-directory", "--parents")):
        raise Refused(f"uses {argv[0]} -t, -T or --parents; give the destination last")
    if len(pos) < 2:
        return Verdict(CHANGE, [])
    sources, dest = pos[:-1], pos[-1]
    if move:
        check_paths(sources, facts, "move")
    # -i doesn't count: a pipe can answer its question. With -f or -i as well, the last one wins.
    if has(flags, "n", ("--no-clobber",)) and not has(flags, "fiS", ("--force", "--interactive")):
        return Verdict(CHANGE, [])
    hit = overwritten(sources, dest, facts, move)
    if hit:
        return Verdict(DESTRUCTIVE, ["overwrites " + short_list(hit)])
    return Verdict(CHANGE, [])


def r_ln(argv: List[str], facts: Facts) -> Verdict:
    flags, _, pos = split_opts(argv[1:])
    if has(flags, "f", ("--force",)) and pos and os.path.lexists(facts.abspath(pos[-1])):
        return Verdict(DESTRUCTIVE, ["replaces " + pos[-1]])
    return Verdict(CHANGE, [])


def r_chmod(argv: List[str], facts: Facts) -> Verdict:
    flags, values, pos = split_opts(argv[1:], ("--reference",))
    # the mode is the first word, unless it looks like an option (-w), is --reference's, or there is none (-N)
    no_mode = any(re.match(r"-[rwxXstugo]", f) for f in flags) or "--reference" in values or \
        has(flags, "N", ("--reference",))
    targets = pos if no_mode else pos[1:]
    if has(flags, "R", ("--recursive",)):
        if not targets:
            raise Refused("names nothing to change")
        check_paths(targets, facts, "change the permissions of everything in")
        return Verdict(DESTRUCTIVE, ["changes permissions of everything in " +
                                     short_list(describe_targets(targets, facts, True))])
    return Verdict(CHANGE, [])


def r_rm(argv: List[str], facts: Facts) -> Verdict:
    flags, _, pos = split_opts(argv[1:])
    if not pos:
        raise Refused("names nothing to delete")
    check_paths(pos, facts, "delete")
    recursive = has(flags, "rR", ("--recursive",))
    return Verdict(DESTRUCTIVE, ["deletes " + short_list(describe_targets(pos, facts, recursive))])


def r_truncate(argv: List[str], facts: Facts) -> Verdict:
    _, _, pos = split_opts(argv[1:], ("-s", "-r", "--size", "--reference"))
    check_paths(pos, facts, "empty")
    return Verdict(DESTRUCTIVE, ["cuts down or empties " + short_list(pos)])


SIGNALS = {"HUP", "INT", "QUIT", "KILL", "TERM", "USR1", "USR2", "STOP", "CONT", "ABRT", "ALRM"}


def is_signal(arg: str) -> bool:
    s = arg[1:].upper()
    s = s[3:] if s.startswith("SIG") else s
    return arg.startswith("-") and (arg[1:].isdigit() or s in SIGNALS)


def is_forced(signal: str) -> bool:
    return signal.upper().lstrip("-").replace("SIG", "") in ("9", "KILL")


def r_kill(argv: List[str], facts: Facts) -> Verdict:
    signal, signal_set, targets = "TERM", False, []
    i = 1
    while i < len(argv):
        a = argv[i]
        if a == "--":
            targets += argv[i + 1:]
            break
        if a in ("-l", "-L", "--list", "--table"):
            if i == 1:
                return Verdict(READ, [])
            raise Refused(f"gives kill {a} after a target, which it would still stop")
        if a in ("-s", "-n", "--signal") and not signal_set:
            signal, signal_set = (argv[i + 1] if i + 1 < len(argv) else ""), True
            i += 2
            continue
        if a.startswith("-") and not signal_set and not targets:
            signal, signal_set = a[1:], True
            i += 1
            continue
        targets.append(a)
        i += 1
    if not targets:
        raise Refused("names no process")
    pids = []
    for t in targets:
        if not t.isdigit():
            raise Refused(f"gives kill {t!r}; kill takes process IDs (pkill takes names)")
        check_pid(int(t), facts)
        pids.append(int(t))
    if signal == "0":
        return Verdict(READ, [])
    return Verdict(DESTRUCTIVE, describe_pids(pids, facts, is_forced(signal)))


PGREP_VALUE_OPTS = ("-u", "-U", "-g", "-G", "-P", "-s", "-t", "-F", "--euid", "--uid", "--group", "--pgroup",
                    "--parent", "--session", "--terminal", "--pidfile", "--ns", "--nslist")
PGREP_FLAGS = ("--full", "--exact", "--newest", "--oldest", "--ignore-case", "--inverse")


def preview_matches(argv: List[str], facts: Facts, what: str) -> Dict[int, str]:
    """The processes a pgrep finds. Its exit code is 0 for matches and 1 for none; anything else is an error, and
    then nobody knows what would be stopped."""
    code, out = facts.run(argv)
    if code not in (0, 1):
        raise Refused(f"uses {what}, and shellask can't tell which processes that would stop")
    return parse_pid_lines(out)


def r_pkill(argv: List[str], facts: Facts) -> Verdict:
    match: List[str] = []
    pattern: Optional[str] = None
    forced = False
    i = 1
    while i < len(argv):
        a = argv[i]
        if a == "--signal" or a.startswith("--signal="):
            sig = a.split("=", 1)[1] if "=" in a else (argv[i + 1] if i + 1 < len(argv) else "")
            forced = forced or is_forced(sig)
            i += 1 if "=" in a else 2
            continue
        if is_signal(a):
            forced = forced or is_forced(a)
        elif a in PGREP_VALUE_OPTS:
            match += argv[i:i + 2]
            i += 2
            continue
        elif a in PGREP_FLAGS or re.fullmatch(r"-[fxnoiv]+", a):
            match.append(a)
        elif a == "-l":  # only prints more
            pass
        elif a.startswith("-"):
            raise Refused(f"uses pkill {a}, which shellask can't preview")
        elif pattern is None:
            pattern = a
        else:
            raise Refused("gives pkill more than one pattern")
        i += 1
    if not pattern:
        raise Refused("gives pkill no name pattern, so it would stop every process it may")
    notes = check_matches(preview_matches(["pgrep", "-l"] + match + [pattern], facts, f"pkill {pattern}"), facts,
                          f"pkill {pattern}")
    return Verdict(DESTRUCTIVE, notes + (["forced: the programs can't save their work or clean up"] if forced else []))


def r_killall(argv: List[str], facts: Facts) -> Verdict:
    flags, values, names = split_opts(argv[1:], ("-s", "-u", "-t", "-c", "--signal", "--user"))
    for f in flags:
        if not (is_signal(f) or re.fullmatch(r"-[vqew]+", f) or f in ("--verbose", "--quiet", "--exact", "--wait")
                or f.startswith(("--signal=", "--user="))):
            raise Refused(f"uses killall {f}, which shellask can't preview; give exact names")
    if not names:
        raise Refused("gives killall no process name, so it would stop every process it may")
    matches: Dict[int, str] = {}
    # macOS pgrep leaves out shellask and its terminal unless -a is given; killall would stop them
    ancestors = ["-a"] if facts.os == "macos" else []
    for name in names:
        matches.update(preview_matches(["pgrep", "-l", "-x"] + ancestors + [name], facts, f"killall {name}"))
    notes = check_matches(matches, facts, "killall " + " ".join(names))
    forced = any(is_forced(f.split("=", 1)[-1]) for f in flags) or \
        is_forced(values.get("-s", values.get("--signal", "")))
    return Verdict(DESTRUCTIVE, notes + (["forced: the programs can't save their work or clean up"] if forced else []))


def parse_pid_lines(out: str) -> Dict[int, str]:
    """{pid: name} from `pgrep -l` lines ("PID name")."""
    found = {}
    for line in out.splitlines():
        parts = line.strip().split(None, 1)
        if parts and parts[0].isdigit():
            found[int(parts[0])] = parts[1] if len(parts) > 1 else ""
    return found


# name: (rule, where it exists: "both", "macos" or "linux"). The order is the order the prompt lists them in.
POSIX_TOOLS: Dict[str, Tuple[Rule, str]] = {
    # files and text
    "ls": (read, "both"), "pwd": (read, "both"), "cat": (read, "both"), "head": (read, "both"),
    "tail": (deny("fF", ("--follow", "--retry"), "follows the file forever"), "both"),
    "wc": (read, "both"), "sort": (deny("o", ("--output", "--compress-program"), "writes a file or runs a program"),
                                   "both"),
    "uniq": (r_uniq, "both"), "cut": (read, "both"), "grep": (read, "both"), "find": (r_find, "both"),
    "du": (read, "both"), "df": (read, "both"), "stat": (read, "both"),
    "file": (deny("C", ("--compile",), "writes a file"), "both"), "diff": (read, "both"), "cmp": (read, "both"),
    "basename": (read, "both"), "dirname": (read, "both"), "realpath": (read, "both"), "echo": (read, "both"),
    # processes and network
    "ps": (read, "both"), "pgrep": (read, "both"), "lsof": (r_lsof, "both"), "ss": (deny("DK", ("--diag", "--kill"), "writes a file or closes connections"), "linux"),
    "netstat": (r_netstat, "both"), "ping": (r_ping, "both"), "dig": (read, "both"), "host": (read, "both"),
    "nslookup": (read, "both"),
    "curl": (r_curl, "both"),
    "ifconfig": (r_ifconfig, "both"), "ip": (r_ip, "linux"),
    # the system
    "date": (r_date, "both"), "uptime": (read, "both"), "whoami": (read, "both"), "id": (read, "both"),
    "hostname": (r_hostname, "both"), "uname": (read, "both"), "which": (read, "both"),
    "printenv": (read, "both"), "sw_vers": (read, "macos"), "vm_stat": (read, "macos"), "free": (read, "linux"),
    "nproc": (read, "linux"), "lscpu": (read, "linux"), "lsblk": (read, "linux"),
    # changes
    "mkdir": (change, "both"), "touch": (change, "both"), "cp": (r_copy, "both"), "mv": (r_copy, "both"),
    "ln": (r_ln, "both"), "rmdir": (r_rmdir, "both"), "chmod": (r_chmod, "both"),
    # destructive
    "rm": (r_rm, "both"), "truncate": (r_truncate, "linux"), "kill": (r_kill, "both"), "pkill": (r_pkill, "both"),
    "killall": (r_killall, "both"),
}

_ADMIN = "needs administrator rights; run it yourself if you mean it"
_RUNS = "can run programs or code that shellask can't check"
POSIX_REFUSE_WHY = {
    "sudo": "uses sudo, which " + _ADMIN, "su": "uses su, which " + _ADMIN, "doas": "uses doas, which " + _ADMIN,
    "cd": "uses cd, which has no effect: each command runs on its own (use --dir to pick the folder)",
    "pushd": "uses pushd, which has no effect: each command runs on its own (use --dir to pick the folder)",
    "xargs": "uses xargs, which " + _RUNS + "; name the targets in the command itself",
    "git": "uses git; gitask is the helper for git",
    **{p: f"uses {p}, which " + _RUNS for p in ("env", "nice", "nohup", "timeout", "time", "watch", "exec", "eval",
                                                 "sh", "bash", "zsh", "fish", "dash", "python", "python3", "perl",
                                                 "ruby", "node", "awk", "sed", "open", "xdg-open", "ssh", "scp",
                                                 "rsync", "osascript", "tee", "less", "more", "man", "vi", "vim",
                                                 "nano", "top", "htop", "zip", "unzip", "tar")},
    **{p: f"uses {p}, which can wipe disks or stop the computer" for p in ("dd", "mkfs", "diskutil", "fdisk",
                                                                            "shutdown", "reboot", "halt",
                                                                            "killall5", "launchctl", "systemctl")},
}


def check_posix(stages: List[List[str]], facts: Facts) -> Verdict:
    level, notes = READ, []
    for argv in stages:
        v = POSIX_TOOLS[argv[0]][0](argv, facts)
        level = max(level, v.level, key=RANK.get)
        notes += v.notes
    return Verdict(level, notes)


# ================================================================================================ Windows (PowerShell)


class PSToken(NamedTuple):
    text: str
    quoted: bool               # starts with a quote, so it is text and never a parameter or a command
    items: Tuple[str, ...]     # the values of a list: 'a b',c is two; a comma inside quotes separates nothing


def tokenize_ps(cmd: str) -> List[List[PSToken]]:
    """Split a PowerShell command into pipeline stages. Everything that can run code or reach a variable is refused
    outright, even inside quotes: $ ` ; & < > ( ) { } @ [ ] #. Backslashes are plain characters, as in PowerShell.
    So is a word that goes on after its closing quote ('a'b), which PowerShell splits in two."""
    check_chars(cmd)
    for ch in "$`;&<>(){}@[]#":
        if ch in cmd:
            raise Refused(f"uses {ch!r}, which PowerShell commands from shellask may not contain")
    if "--%" in cmd:
        raise Refused("uses --%")
    stages: List[List[PSToken]] = [[]]
    buf: List[str] = []
    items: List[str] = []
    in_tok = quoted = in_item = False
    i, n = 0, len(cmd)

    def end() -> None:
        nonlocal in_tok, quoted, in_item
        if in_tok:
            values = items + ["".join(buf)]
            stages[-1].append(PSToken(",".join(values), quoted, tuple(values)))
        buf.clear()
        items.clear()
        in_tok = quoted = in_item = False

    while i < n:
        c = cmd[i]
        if c in " \t":
            if not (in_tok and items and not in_item):  # a list goes on after "a, "
                end()
            i += 1
        elif c == ",":
            items.append("".join(buf))
            buf.clear()
            in_tok, in_item = True, False
            i += 1
        elif c == "|":
            end()
            stages.append([])
            i += 1
        elif c in "'\"":
            starts_item = not in_item
            quoted = quoted or not in_tok
            in_tok = in_item = True
            i += 1
            while True:
                if i >= n:
                    raise Refused("has an unclosed quote")
                if cmd[i] == c:
                    if cmd[i + 1:i + 2] == c:  # '' or "" inside the quotes is one quote
                        buf.append(c)
                        i += 2
                        continue
                    i += 1
                    if starts_item and cmd[i:i + 1] not in ("", " ", "\t", ",", "|"):
                        raise Refused("has text right after a closing quote, which PowerShell reads as two words")
                    break
                if cmd[i] == "|":
                    raise Refused("has | inside quotes")
                buf.append(cmd[i])
                i += 1
        else:
            buf.append(c)
            in_tok = in_item = True
            i += 1
    end()
    if any(not s for s in stages):
        raise Refused("has an empty part around |" if len(stages) > 1 else "is empty")
    return stages


PS_READ = ["Get-ChildItem", "Get-Content", "Get-Item", "Get-ItemProperty", "Get-Location", "Get-Process",
           "Get-Service", "Get-NetTCPConnection", "Get-NetUDPConnection", "Get-NetIPAddress", "Get-Date",
           "Get-Command", "Get-Volume", "Get-PSDrive", "Get-ComputerInfo", "Get-CimInstance", "Get-FileHash",
           "Get-Acl", "Test-Path", "Test-Connection", "Test-NetConnection", "Resolve-DnsName", "Select-Object",
           "Sort-Object", "Where-Object", "Measure-Object", "Group-Object", "Format-Table", "Format-List",
           "Select-String", "Write-Output"]
PS_CHANGE = ["New-Item", "Copy-Item", "Move-Item", "Rename-Item", "Compress-Archive", "Expand-Archive",
             "Add-Content", "Set-Content", "Out-File", "Start-Service", "Restart-Service"]
PS_DESTRUCTIVE = ["Remove-Item", "Stop-Process", "Stop-Service", "Clear-Content"]
WIN_EXES = ["netstat", "ipconfig", "tasklist", "whoami", "hostname", "systeminfo", "nslookup", "ping", "findstr",
            "where.exe", "taskkill"]
PS_ALIASES = {
    "ls": "Get-ChildItem", "dir": "Get-ChildItem", "gci": "Get-ChildItem", "cat": "Get-Content",
    "type": "Get-Content", "gc": "Get-Content", "gi": "Get-Item", "pwd": "Get-Location", "gl": "Get-Location",
    "ps": "Get-Process", "gps": "Get-Process", "gsv": "Get-Service", "gdr": "Get-PSDrive", "select": "Select-Object",
    "sort": "Sort-Object", "where": "Where-Object", "?": "Where-Object", "measure": "Measure-Object",
    "group": "Group-Object", "ft": "Format-Table", "fl": "Format-List", "sls": "Select-String",
    "echo": "Write-Output", "write": "Write-Output", "ni": "New-Item", "md": "New-Item", "mkdir": "New-Item",
    "cp": "Copy-Item", "copy": "Copy-Item", "cpi": "Copy-Item", "mv": "Move-Item", "move": "Move-Item",
    "mi": "Move-Item", "ren": "Rename-Item", "rni": "Rename-Item", "rm": "Remove-Item", "del": "Remove-Item",
    "erase": "Remove-Item", "ri": "Remove-Item", "rd": "Remove-Item", "rmdir": "Remove-Item",
    "kill": "Stop-Process", "spps": "Stop-Process", "clc": "Clear-Content",
}
PS_REFUSE_WHY = {
    **{n: "uses Set-Location, which has no effect: each command runs on its own (use --dir to pick the folder)"
       for n in ("set-location", "cd", "sl", "chdir", "push-location", "pushd")},
    **{n: "runs other programs or code, which shellask can't check"
       for n in ("start-process", "saps", "start", "invoke-item", "ii", "invoke-expression", "iex",
                 "invoke-command", "icm", "foreach-object", "%", "foreach", "cmd", "cmd.exe", "powershell",
                 "powershell.exe", "pwsh", "pwsh.exe", "wsl", "wsl.exe", "bash", "start-job", "sajb")},
    **{n: "uses the network to send or download, which shellask doesn't do"
       for n in ("invoke-webrequest", "iwr", "curl", "wget", "invoke-restmethod", "irm")},
}
_CANON = {n.lower(): n for n in PS_READ + PS_CHANGE + PS_DESTRUCTIVE}
_CANON.update({n: n for n in WIN_EXES})

# value parameters and switches the checks understand, for commands that change or delete; any other parameter is
# refused, so a switch can't be mistaken for a target. Positional binding follows PowerShell's.
PS_PARAMS: Dict[str, Tuple[List[str], List[str], List[str]]] = {
    # command: (positional value parameters in order, other value parameters, switches)
    "Remove-Item": (["path"], ["literalpath", "filter", "include", "exclude"], ["recurse", "force"]),
    "Clear-Content": (["path"], ["literalpath", "filter", "include", "exclude"], ["force"]),
    "Stop-Process": (["id"], ["name"], ["force", "passthru"]),
    "Stop-Service": (["name"], ["displayname"], ["force", "nowait", "passthru"]),
    "Copy-Item": (["path", "destination"], ["literalpath", "filter", "include", "exclude"],
                  ["recurse", "force", "container", "passthru"]),
    "Move-Item": (["path", "destination"], ["literalpath", "filter", "include", "exclude"], ["force", "passthru"]),
    "Rename-Item": (["path", "newname"], ["literalpath"], ["force", "passthru"]),
    "New-Item": (["path"], ["name", "itemtype", "value"], ["force"]),
    "Set-Content": (["path", "value"], ["literalpath", "encoding"], ["force", "nonewline", "passthru"]),
    "Add-Content": (["path", "value"], ["literalpath", "encoding"], ["force", "nonewline", "passthru"]),
    "Out-File": (["filepath", "encoding"], ["literalpath", "width"], ["append", "force", "noclobber", "nonewline"]),
}
PS_COMMON_SWITCHES = ["whatif", "confirm", "verbose"]


def ps_name(tok: PSToken) -> str:
    """The canonical name of the command in a stage's first word, or Refused."""
    if tok.quoted:
        raise Refused("starts a stage with a quoted word, which PowerShell treats as text, not a command")
    low = tok.text.lower()
    if low in PS_REFUSE_WHY:
        raise Refused(PS_REFUSE_WHY[low])
    if low in PS_ALIASES:
        return PS_ALIASES[low]
    if low.endswith(".exe") and low != "where.exe":
        low = low[:-4]
    if low in _CANON:
        return _CANON[low]
    raise Refused(f"uses {tok.text}, which shellask doesn't run")


def parse_ps(cmd: str) -> List[List[PSToken]]:
    stages = tokenize_ps(cmd)
    for st in stages:
        ps_name(st[0])
    return stages


def ps_bind(name: str, args: Sequence[PSToken]) -> Tuple[Dict[str, List[str]], List[str]]:
    """({parameter: [values]}, switches) for a command in PS_PARAMS. Comma lists become several values."""
    positional, others, switches = PS_PARAMS[name]
    switches = switches + PS_COMMON_SWITCHES
    values: Dict[str, List[str]] = {}
    on: List[str] = []
    rest: List[List[str]] = []  # one entry per positional word; a comma list is several values of one word
    i = 0
    while i < len(args):
        t = args[i]
        if len(t.items) > 1 and "" in t.items:
            raise Refused("has a list with an empty item")
        if not t.quoted and t.text.startswith("-") and len(t.text) > 1 and not t.text[1].isdigit():
            pname, _, inline = t.items[0][1:].partition(":")
            if len(t.items) > 1 and not inline:
                raise Refused(f"gives -{pname} a list that starts with nothing")
            low = pname.lower()
            if low in switches:
                on.append(low)
            elif low in positional or low in others:
                if inline:
                    vals = [inline] + list(t.items[1:])
                elif i + 1 < len(args):
                    vals = list(args[i + 1].items)
                    i += 1
                else:
                    raise Refused(f"gives -{pname} no value")
                values.setdefault(low, []).extend(v for v in vals if v)
            else:
                raise Refused(f"uses {name} -{pname}, which shellask doesn't know")
        else:
            rest.append(list(t.items))
        i += 1
    free = [p for p in positional if p not in values]
    if len(rest) > len(free):
        raise Refused(f"gives {name} more arguments than it takes")
    for param, vals in zip(free, rest):  # each word binds to the next free position, as in PowerShell
        values[param] = vals
    return values, on


def ps_path(p: str, facts: Facts) -> str:
    """A path as PowerShell will read it: ~ is the home folder. Paths on other providers (HKCU:, Env:, Cert:) are
    refused, since the file checks can't see them."""
    if p == "~" or p.startswith(("~/", "~\\")):
        p = (facts.home + p[1:]).rstrip("\\/") or facts.home
    head = p.split("\\")[0].split("/")[0]
    if ":" in head and not (len(head) == 2 and head[0].isalpha() and head[1] == ":"):
        raise Refused(f"names {p}, which isn't a file path")
    return p


def ps_paths(values: Dict[str, List[str]], facts: Facts) -> List[str]:
    """The items a path parameter names, with wildcards expanded (PowerShell expands -Path; not -LiteralPath)."""
    out: List[str] = []
    for p in [ps_path(v, facts) for v in values.get("path", []) + values.get("filepath", [])]:
        if any(c in p for c in "*?"):
            hits = sorted(glob.glob(facts.abspath(p)))
            out += [os.path.relpath(h, facts.cwd) for h in hits] or [p]
        else:
            out.append(p)
    return out + [ps_path(v, facts) for v in values.get("literalpath", [])]


def ps_exists(path: str, facts: Facts) -> bool:
    return os.path.isfile(facts.abspath(path))


def ps_stage(stage: List[PSToken], first: bool, facts: Facts) -> Verdict:
    name = ps_name(stage[0])
    args = stage[1:]
    low_args = [t.text.lower() for t in args]

    if name in PS_READ or name in ("netstat", "tasklist", "whoami", "hostname", "systeminfo", "nslookup",
                                   "findstr", "where.exe"):
        if name == "Get-Content" and any(a in ("-wait", "-wai", "-wa") for a in low_args):
            raise Refused("follows the file forever (-Wait); shellask runs commands that finish")
        if name == "Test-Connection" and "-continuous" in low_args:
            raise Refused("pings forever (-Continuous)")
        if name == "hostname" and args:
            raise Refused("would rename the computer")
        return Verdict(READ, [])
    if name == "ping":
        if "-t" in low_args or "/t" in low_args:
            raise Refused("pings forever (-t)")
        return Verdict(READ, [])
    if name == "ipconfig":
        options = ["/" + a[1:] if a.startswith("-") else a for a in low_args]  # ipconfig takes -release too
        if any(o not in ("/all", "/allcompartments", "/displaydns", "/flushdns", "/?") for o in options):
            raise Refused("may change network settings; only ipconfig /all, /displaydns and /flushdns are allowed")
        return Verdict(CHANGE if "/flushdns" in options else READ, [])
    if name in ("Compress-Archive", "Expand-Archive"):
        if any(a.startswith("-f") for a in low_args):
            return Verdict(DESTRUCTIVE, ["-Force replaces files that already exist"])
        return Verdict(CHANGE, [])
    if name in ("Start-Service", "Restart-Service"):
        return Verdict(CHANGE, [])
    if name == "taskkill":
        return ps_taskkill(low_args, facts)

    if name in PS_DESTRUCTIVE and not first:
        raise Refused(f"pipes into {name}; name its targets in the command itself, so they can be checked")
    values, on = ps_bind(name, args)
    if name == "Remove-Item":
        paths = ps_paths(values, facts)
        if not paths:
            raise Refused("names nothing to delete")
        check_paths(paths, facts, "delete")
        return Verdict(DESTRUCTIVE, ["deletes " + short_list(describe_targets(paths, facts, "recurse" in on))])
    if name == "Clear-Content":
        paths = ps_paths(values, facts)
        check_paths(paths, facts, "empty")
        return Verdict(DESTRUCTIVE, ["empties " + short_list(paths)])
    if name == "Stop-Process":
        return ps_stop_process(values, "force" in on, facts)
    if name == "Stop-Service":
        names = values.get("name", []) + values.get("displayname", [])
        if not names:
            raise Refused("names no service")
        return Verdict(DESTRUCTIVE, ["stops the service " + short_list(names)])
    if name in ("Copy-Item", "Move-Item"):
        sources = ps_paths(values, facts)
        dest = ps_path(values["destination"][0], facts) if values.get("destination") else ""
        if name == "Move-Item":
            check_paths(sources, facts, "move")
        hit = overwritten(sources, dest or ".", facts, name == "Move-Item")
        if hit:
            return Verdict(DESTRUCTIVE, ["overwrites " + short_list(hit)])
        return Verdict(CHANGE, [])
    if name == "Rename-Item":
        check_paths(ps_paths(values, facts), facts, "rename")
        return Verdict(CHANGE, [])
    if name in ("Set-Content", "Out-File", "New-Item"):
        targets = ps_paths(values, facts)
        if name == "New-Item" and values.get("name"):
            targets = [os.path.join(t, n) for t in targets or ["."] for n in values["name"]]
        overwrite = (name == "Set-Content" or (name == "Out-File" and "append" not in on and "noclobber" not in on)
                     or (name == "New-Item" and "force" in on))
        hit = [t for t in targets if ps_exists(t, facts)]
        if overwrite and hit:
            return Verdict(DESTRUCTIVE, ["overwrites " + short_list(hit)])
        return Verdict(CHANGE, [])
    return Verdict(CHANGE, [])  # Add-Content


def ps_stop_process(values: Dict[str, List[str]], force: bool, facts: Facts) -> Verdict:
    ids, names = values.get("id", []), values.get("name", [])
    if not ids and not names:
        raise Refused("names no process; give -Id or -Name")
    notes: List[str] = []
    if ids:
        pids = []
        for t in ids:
            if not t.isdigit():
                raise Refused(f"gives -Id {t!r}, which isn't a process ID")
            check_pid(int(t), facts)
            pids.append(int(t))
        notes += describe_pids(pids, facts, False)
    if names:
        table = facts.processes()
        matches = {p: d for p, d in table.items()
                   if any(fnmatch.fnmatch(d.lower().rsplit(".exe", 1)[0], n.lower()) for n in names)}
        notes += check_matches(matches, facts, "-Name " + ",".join(names))
    return Verdict(DESTRUCTIVE, notes + (["forced: the programs can't save their work"] if force else []))


def ps_taskkill(low_args: List[str], facts: Facts) -> Verdict:
    pids: List[int] = []
    images: List[str] = []
    i = 0
    while i < len(low_args):
        a = low_args[i]
        if "," in a:
            raise Refused("gives taskkill a list; repeat /PID or /IM for each process")
        if a in ("/pid", "/im"):
            if i + 1 >= len(low_args):
                raise Refused(f"gives {a.upper()} no value")
            value = low_args[i + 1]
            if "," in value:
                raise Refused("gives taskkill a list; repeat /PID or /IM for each process")
            if a == "/im":
                images.append(value)
            elif value.isdigit():
                pids.append(int(value))
            else:
                raise Refused(f"gives /PID {value!r}, which isn't a process ID")
            i += 2
            continue
        if a in ("/fi", "/s", "/u", "/p"):
            raise Refused(f"uses taskkill {a.upper()}; name the processes with /PID or /IM")
        if a not in ("/f", "/t"):
            raise Refused(f"uses taskkill {a}, which shellask doesn't know")
        i += 1
    if not pids and not images:
        raise Refused("names no process; give /PID or /IM")
    for p in pids:
        check_pid(p, facts)
    notes = describe_pids(pids, facts, False) if pids else []
    if images:
        table = facts.processes()
        matches = {p: d for p, d in table.items() if any(fnmatch.fnmatch(d.lower(), im) for im in images)}
        notes += check_matches(matches, facts, "/IM " + ",".join(images))
    if "/t" in low_args:
        notes.append("also stops every process these started (/T)")
    if "/f" in low_args:
        notes.append("forced: the programs can't save their work")
    return Verdict(DESTRUCTIVE, notes)


def check_ps(stages: List[List[PSToken]], facts: Facts) -> Verdict:
    level, notes = READ, []
    for i, st in enumerate(stages):
        v = ps_stage(st, i == 0, facts)
        level = max(level, v.level, key=RANK.get)
        notes += v.notes
    return Verdict(level, notes)


# ================================================================================================ plan and run


class Planned(NamedTuple):
    cmd: str                      # as the model wrote it
    shown: str                    # as it will run (after ~ and wildcards), when that differs
    argv: List[List[str]]         # POSIX: the stages to run; Windows: empty
    level: str
    notes: List[str]


def plan(cmd: str, facts: Facts) -> Planned:
    """Check one proposed command completely, or raise Refused."""
    if facts.os == "windows":
        v = check_ps(parse_ps(cmd), facts)
        return Planned(cmd, cmd, [], v.level, v.notes)
    tokens = parse_posix(cmd, facts.os)
    stages = expand_posix(tokens, facts.cwd, facts.home)
    v = check_posix(stages, facts)
    unchanged = stages == [[t.text for t in st] for st in tokens]
    shown = cmd if unchanged else " | ".join(" ".join(shlex.quote(a) for a in st) for st in stages)
    return Planned(cmd, shown, stages, v.level, v.notes)


def run_capture(argv: List[str], cwd: str, timeout: float = 10) -> Tuple[int, str]:
    """Run a read-only helper (pgrep, a find preview, ps): (exit code, stdout)."""
    try:
        p = subprocess.run(argv, cwd=cwd, stdin=subprocess.DEVNULL, capture_output=True, timeout=timeout)
    except (OSError, subprocess.TimeoutExpired):
        return 127, ""
    return p.returncode, p.stdout.decode("utf-8", "replace")


def live_processes(os_key: str) -> Dict[int, str]:
    if os_key == "windows":
        code, out = run_capture(["tasklist", "/FO", "CSV", "/NH"], os.getcwd())
        table = {}
        for row in csv.reader(io.StringIO(out)):
            if len(row) >= 2 and row[1].isdigit():
                table[int(row[1])] = row[0]
        return table
    def column(field: str) -> Dict[int, str]:
        _, out = run_capture(["ps", "-A", "-o", f"pid=,{field}="], os.getcwd())
        found = {}
        for line in out.splitlines():
            parts = line.strip().split(None, 1)
            if parts and parts[0].isdigit():
                found[int(parts[0])] = parts[1] if len(parts) > 1 else ""
        return found

    # "Python -m http.server 8080" rather than a long program path that hides the arguments
    names, args = column("comm"), column("args")
    table = {}
    for pid, comm in names.items():
        full = args.get(pid, comm)
        if full.startswith(comm):
            rest = full[len(comm):].strip()
        else:
            rest = full.split(None, 1)[1] if " " in full.strip() else ""
        desc = ((os.path.basename(comm) if comm.startswith("/") else comm) + " " + rest).strip()
        table[pid] = desc if len(desc) <= 80 else desc[:77] + "..."
    return table


def run_posix(stages: List[List[str]], cwd: str, timeout: float) -> Tuple[int, str]:
    """Run a pipeline without a shell. Returns the last stage's exit code and all output, errors included."""
    procs: List[subprocess.Popen] = []
    with tempfile.TemporaryFile() as out_f, tempfile.TemporaryFile() as err:
        try:
            prev = subprocess.DEVNULL
            for i, argv in enumerate(stages):
                last = i == len(stages) - 1
                p = subprocess.Popen(argv, cwd=cwd, stdin=prev, stdout=out_f if last else subprocess.PIPE,
                                     stderr=subprocess.STDOUT if last else err)
                if procs:
                    procs[-1].stdout.close()  # only the next stage holds the pipe, so `| head` can end the pipeline
                procs.append(p)
                prev = p.stdout if not last else None
        except FileNotFoundError as e:
            for p in procs:
                p.kill()
            return 127, f"{e.filename}: command not found\n"
        deadline = time.monotonic() + timeout
        code, extra = 0, ""
        while True:
            try:
                code = procs[-1].wait(timeout=0.1)
                break
            except subprocess.TimeoutExpired:
                pass
            stop = ""
            if time.monotonic() > deadline:
                stop, code = f"(stopped after {timeout:g} s)\n", 124
            elif os.fstat(out_f.fileno()).st_size > MAX_OUTPUT:
                stop, code = f"(stopped: more than {MAX_OUTPUT // 1_000_000} MB of output)\n", 125
            if stop:
                for p in procs:
                    p.kill()
                procs[-1].wait()
                extra = stop
                break
        for p in procs[:-1]:  # the last stage is done; an earlier one that still runs gets stopped
            try:
                p.wait(timeout=2)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait()
        out_f.seek(0)
        out = out_f.read(MAX_OUTPUT)
        err.seek(0)
        errors = err.read(MAX_OUTPUT)
    text = out.decode("utf-8", "replace") + errors.decode("utf-8", "replace") + extra
    return code, text


def powershell_exe() -> Optional[str]:
    return shutil.which("powershell") or shutil.which("pwsh")


def run_powershell(cmd: str, cwd: str, timeout: float) -> Tuple[int, str]:
    """Run one checked PowerShell command. -EncodedCommand passes the script as base64 UTF-16, so Windows'
    command-line quoting can't change it on the way."""
    exe = powershell_exe()
    if not exe:
        return 127, "PowerShell not found\n"
    script = ("$ProgressPreference = 'SilentlyContinue'\n"
              "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8\n"
              f"{cmd} | Out-String -Width 200\n"
              "if ($LASTEXITCODE) { exit $LASTEXITCODE }\n")
    encoded = base64.b64encode(script.encode("utf-16-le")).decode("ascii")
    try:
        p = subprocess.run([exe, "-NoProfile", "-NonInteractive", "-EncodedCommand", encoded], cwd=cwd,
                           stdin=subprocess.DEVNULL, capture_output=True, timeout=timeout)
    except subprocess.TimeoutExpired:
        return 124, f"(stopped after {timeout:g} s)\n"
    return p.returncode, p.stdout.decode("utf-8", "replace") + p.stderr.decode("utf-8", "replace")


def shorten(output: str) -> str:
    """What the model sees of a command's output in a follow-up."""
    lines = output.rstrip("\n").split("\n")
    text = "\n".join(lines[:MAX_LINES])
    if len(text) > MAX_CHARS:
        text = text[:MAX_CHARS] + "..."
    if len(lines) > MAX_LINES:
        text += f"\n({len(lines) - MAX_LINES} more lines not shown)"
    return text


# ================================================================================================ the machine


def detect_os() -> str:
    return {"Darwin": "macos", "Windows": "windows"}.get(platform.system(), "linux")


def describe_computer(os_key: str) -> str:
    machine = platform.machine()
    if os_key == "macos":
        return f"macOS {platform.mac_ver()[0]} ({machine})"
    if os_key == "windows":
        return f"Windows {platform.release()} ({machine})"
    pretty = "Linux"
    try:
        with open("/etc/os-release", encoding="utf-8") as f:
            for line in f:
                if line.startswith("PRETTY_NAME="):
                    pretty = "Linux, " + line.split("=", 1)[1].strip().strip('"')
    except OSError:
        pass
    return f"{pretty} ({machine})"


def shell_label(os_key: str) -> str:
    if os_key != "windows":
        return SHELL_LABEL[os_key]
    exe = powershell_exe() or ""
    return "PowerShell 7" if os.path.basename(exe).lower().startswith("pwsh") else SHELL_LABEL["windows"]


def allowed_commands(os_key: str, which: Optional[Callable[[str], Optional[str]]] = shutil.which) -> List[str]:
    """The commands the prompt offers: the allowed ones that exist here (all of them when which is None)."""
    if os_key == "windows":
        exes = [n for n in WIN_EXES if which is None or which(n)]
        return PS_READ + PS_CHANGE + PS_DESTRUCTIVE + exes
    names = [n for n, (_, where) in POSIX_TOOLS.items() if where in ("both", os_key)]
    return [n for n in names if which is None or which(n)]


# ================================================================================================ terminal

USE_COLOR = sys.stdout.isatty() and "NO_COLOR" not in os.environ
COLOR = {READ: "32", CHANGE: "33", DESTRUCTIVE: "1;31"}


def paint(text: str, code: str) -> str:
    return f"\033[{code}m{text}\033[0m" if USE_COLOR else text


def confirm(level: str) -> bool:
    try:
        if level == READ:
            input("Press Enter to run, or Ctrl-C to cancel: ")
            return True
        if level == CHANGE:
            return input("Run it? [y/N] ").strip().lower() in ("y", "yes")
        return input(paint("Type yes to run: ", COLOR[DESTRUCTIVE])).strip().lower() == "yes"
    except (EOFError, KeyboardInterrupt):
        print()
        return False


def handle(request: str, steps: List[ShellStep], a: argparse.Namespace, facts: Facts, computer: str, shell: str,
           commands_list: List[str]) -> Tuple[int, Optional[ShellStep]]:
    """One request: ask, check, show, confirm, run. Returns (exit code, the step to remember)."""
    prompt = shell_prompt(computer, shell, facts.cwd, commands_list, steps[-MAX_STEPS:], request, facts.os,
                          not a.no_example)
    try:
        reply, secs = ask_json(a.model, SHELL_SYSTEM, prompt, SHELL_SCHEMA)
    except LLMError as e:
        print(f"shellask: {e}", file=sys.stderr)
        return 2, None
    status = reply.get("status")
    explanation = str(reply.get("explanation", "")).strip()
    if status == "not_shell":
        print("That isn't a task for the terminal." + (f" {explanation}" if explanation else ""))
        return 1, None
    commands = [str(c).strip() for c in reply.get("commands") or [] if str(c).strip()]
    if status != "ok" or not commands:
        print("Not sure what to run. Try saying it another way." + (f" ({explanation})" if explanation else ""))
        return 1, None

    planned: List[Planned] = []
    facts._table = None  # a fresh process table for each request
    for cmd in commands[:3]:
        try:
            planned.append(plan(cmd, facts))
        except Refused as e:
            print(paint(f"  {cmd}", COLOR[DESTRUCTIVE]))
            print(f"Refused: this command {e}. Nothing was run.")
            return 1, None

    level = max((p.level for p in planned), key=RANK.get)
    width = max(len(p.cmd) for p in planned)
    print()
    for p in planned:
        print("  " + paint(p.cmd.ljust(width), COLOR[p.level]) + "   " + paint(p.level, COLOR[p.level]))
        if p.shown != p.cmd:
            print(paint(f"    runs as: {p.shown}", "2"))
    if explanation:
        print(f"  {explanation}")
    print(paint(f"  ({a.model}, {secs:.1f} s)", "2"))
    if level == DESTRUCTIVE:
        print()
        print(paint("  Warning: this can't be undone.", COLOR[DESTRUCTIVE]))
        for p in planned:
            if p.level == DESTRUCTIVE:
                for note in p.notes:
                    print(paint(f"  - {note}", COLOR[DESTRUCTIVE]))
    print()
    if a.dry_run:
        print("Dry run: nothing was run.")
        return 0, None
    if not confirm(level):
        print("Cancelled. Nothing was run.")
        return 1, None

    runs: List[Tuple[str, int, str]] = []
    code = 0
    for p in planned:
        print(paint(f"$ {p.shown}", "2"), flush=True)
        if facts.os == "windows":
            code, out = run_powershell(p.cmd, facts.cwd, a.timeout)
        else:
            code, out = run_posix(p.argv, facts.cwd, a.timeout)
        lines = out.rstrip("\n").split("\n") if out.strip() else []
        for line in lines[:SHOW_LINES]:
            print(line)
        if len(lines) > SHOW_LINES:
            print(paint(f"({len(lines) - SHOW_LINES} more lines)", "2"))
        runs.append((p.shown, code, shorten(out)))
        if code != 0:
            print(paint(f"(exit code {code})", "2"))
            break
    return code, (request, runs)


def main(argv: Optional[List[str]] = None) -> int:
    ap = argparse.ArgumentParser(description="Plain English -> terminal commands, run only after you approve them.")
    ap.add_argument("request", nargs="*", help="what you want done, in plain words (none: start a session)")
    ap.add_argument("--model", default=DEFAULT_MODEL, help=f"Ollama model (default {DEFAULT_MODEL})")
    ap.add_argument("--dir", default=".", help="folder the commands run in (default: the current folder)")
    ap.add_argument("--dry-run", action="store_true", help="show the commands, never run them")
    ap.add_argument("--once", action="store_true", help="answer one request, then exit (no follow-ups)")
    ap.add_argument("--timeout", type=float, default=60, help="stop a command after this many seconds (default 60)")
    ap.add_argument("--no-example", action="store_true", help="send requests without the worked example")
    a = ap.parse_args(argv)
    if not os.path.isdir(a.dir):
        raise SystemExit(f"shellask: no such folder: {a.dir}")
    if os.name == "nt" and USE_COLOR:
        os.system("")  # turns on ANSI colours in the Windows console

    os_key = detect_os()
    facts = Facts(os_key, a.dir)
    computer, shell, commands_list = describe_computer(os_key), shell_label(os_key), allowed_commands(os_key)
    interactive = sys.stdin.isatty() and not a.once

    def ask_next() -> str:
        try:
            return input(paint("\nNext (Enter to quit): ", "1") if steps else paint("Request: ", "1")).strip()
        except (EOFError, KeyboardInterrupt):
            print()
            return ""

    steps: List[ShellStep] = []
    request = " ".join(a.request).strip()
    if not request:
        if not interactive:
            ap.error("give a request, or run in a terminal for a session")
        request = ask_next()
    code = 0
    while request:
        code, step = handle(request, steps, a, facts, computer, shell, commands_list)
        if step:
            steps = (steps + [step])[-MAX_STEPS:]
        if not interactive:
            break
        request = ask_next()
    return code


if __name__ == "__main__":
    sys.exit(main())
