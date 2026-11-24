#!/usr/bin/env python3
"""gitask: plain English -> git commands, run only after you approve them.

    python3 gitask.py "undo my last commit but keep the changes"
    python3 gitask.py --dry-run "delete everything I haven't committed"

The model proposes at most 3 commands. Code (not the model) checks and classifies each one, and nothing runs
until you approve it: Enter for read-only commands, "y" for changes, the word "yes" for destructive ones.
"""
import argparse
import os
import shlex
import subprocess
import sys
from typing import List, Optional, Tuple

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from local_llm import LLMError, ask_json  # noqa: E402
from prompts import GIT_SCHEMA, GIT_SYSTEM, git_context, git_prompt  # noqa: E402

DEFAULT_MODEL = os.environ.get("GITASK_MODEL", "qwen2.5-coder:3b")

READ, CHANGE, DESTRUCTIVE = "read-only", "changes the repo", "DESTRUCTIVE"
RANK = {READ: 0, CHANGE: 1, DESTRUCTIVE: 2}

READ_SUBS = {"status", "log", "diff", "show", "blame", "shortlog", "describe", "ls-files", "grep", "rev-parse",
             "cherry"}
OTHER_SUBS = {"add", "commit", "switch", "checkout", "restore", "reset", "revert", "merge", "rebase", "cherry-pick",
              "pull", "push", "fetch", "branch", "tag", "stash", "clean", "rm", "mv", "remote", "reflog"}
KNOWN_SUBS = READ_SUBS | OTHER_SUBS

SHELL_CHARS = [";", "|", "&", ">", "<", "`", "$", "\n", "\r"]
# options that make git run another program or write files outside the normal flow
RISKY_OPTION_PREFIXES = ("--upload-pack", "--receive-pack", "--exec", "--output", "--open-files-in-pager",
                         "--ext-diff")


class Refused(Exception):
    """A proposed command that gitask will not run."""


# ---------------------------------------------------------------------------------------------- checks


def parse_command(cmd: str) -> List[str]:
    """Split one proposed command into arguments, or raise Refused. The result starts with the subcommand."""
    for ch in SHELL_CHARS:
        if ch in cmd:
            raise Refused(f"contains {ch!r} (a shell character or a placeholder)")
    try:
        parts = shlex.split(cmd)
    except ValueError as e:
        raise Refused(f"can't be parsed ({e})") from None
    if not parts or parts[0] != "git":
        raise Refused("doesn't start with git")
    args = parts[1:]
    if not args:
        raise Refused("has no git subcommand")
    if args[0].startswith("-"):
        raise Refused(f"uses the global option {args[0]} (only plain subcommands are allowed)")
    if args[0] not in KNOWN_SUBS:
        raise Refused(f"uses 'git {args[0]}', which gitask doesn't run")
    for a in args[1:]:
        if a.startswith(RISKY_OPTION_PREFIXES):
            raise Refused(f"uses {a}, which can run another program or write files")
    if args[0] == "rebase" and ("-x" in args or "-i" in args or "--interactive" in args):
        raise Refused("uses an interactive or -x rebase")
    if args[0] == "grep" and "-O" in args:
        raise Refused("uses grep -O, which opens another program")
    return args


def positional(args: List[str]) -> List[str]:
    return [a for a in args if not a.startswith("-")]


def classify(args: List[str], branches: Optional[List[str]] = None) -> str:
    """READ, CHANGE or DESTRUCTIVE for parsed args (subcommand first)."""
    sub, rest = args[0], args[1:]
    opts = set(rest)
    if sub in READ_SUBS:
        return READ
    if sub == "reflog":
        return DESTRUCTIVE if rest and rest[0] in ("expire", "delete") else READ
    if sub == "branch":
        if "-D" in opts or "-M" in opts or "-C" in opts or (opts & {"-d", "--delete"} and opts & {"-f", "--force"}):
            return DESTRUCTIVE
        if opts & {"-d", "--delete", "-m", "--move", "-c", "--copy", "-u", "--unset-upstream"} or \
                any(a.startswith("--set-upstream-to") for a in rest):
            return CHANGE
        if positional(rest) and not opts & {"--list", "-l", "--contains", "--merged", "--no-merged"}:
            return CHANGE  # creates a branch
        return READ
    if sub == "stash":
        if rest and rest[0] in ("list", "show"):
            return READ
        if rest and rest[0] in ("drop", "clear"):
            return DESTRUCTIVE
        return CHANGE
    if sub == "reset":
        return DESTRUCTIVE if "--hard" in opts else CHANGE
    if sub == "clean":
        return READ if opts & {"-n", "--dry-run"} else DESTRUCTIVE
    if sub == "push":
        force = opts & {"-f", "--force", "--force-with-lease", "--mirror", "--delete", "-d", "--prune"} or \
            any(a.startswith("--force-with-lease=") or a.startswith("+") or a.startswith(":") for a in rest)
        return DESTRUCTIVE if force else CHANGE
    if sub == "checkout":
        if "--" in rest or "." in rest or opts & {"-f", "--force"}:
            return DESTRUCTIVE
        if opts & {"-b", "-B"} or branches is None:
            return CHANGE
        names = positional(rest)
        if names and names[0] not in branches and "." in names[0]:
            return DESTRUCTIVE  # looks like a file, not a branch: checking it out discards its changes
        return CHANGE
    if sub == "restore":
        staged = opts & {"--staged", "-S"}
        worktree = opts & {"--worktree", "-W"}
        return CHANGE if staged and not worktree else DESTRUCTIVE
    if sub == "switch":
        return DESTRUCTIVE if opts & {"-f", "--force", "--discard-changes", "-C", "--force-create"} else CHANGE
    if sub == "rebase":
        return DESTRUCTIVE
    if sub == "rm":
        return CHANGE if "--cached" in opts else DESTRUCTIVE
    if sub == "remote":
        return READ if not positional(rest) else CHANGE
    if sub == "tag":
        return READ if not rest or opts & {"-l", "--list"} else CHANGE
    return CHANGE


def status_files(status: List[str]) -> Tuple[List[str], List[str], List[str]]:
    """(tracked files with changes, of those the ones changed in the working tree, untracked files)
    from `git status --porcelain` lines ("XY path": X is the index, Y the working tree)."""
    tracked, worktree, untracked = [], [], []
    for line in status:
        path = line[3:].split(" -> ")[-1]
        if line.startswith("??"):
            untracked.append(path)
            continue
        tracked.append(path)
        if line[1:2] not in (" ", ""):
            worktree.append(path)
    return tracked, worktree, untracked


def consequences(args: List[str], status: List[str], branch: str) -> List[str]:
    """What a destructive command would destroy, in words, for the warning."""
    sub, rest = args[0], args[1:]
    tracked, worktree, untracked = status_files(status)
    out = []
    if sub == "reset":
        if tracked:
            out.append("discards uncommitted changes in " + ", ".join(tracked))
        target = positional(rest)
        if target and target[0] not in ("HEAD",):
            out.append(f"moves {branch or 'the branch'} back to {target[0]}: later commits are dropped")
    elif sub == "clean":
        out.append("deletes untracked files: " + (", ".join(untracked) or "(none right now)"))
    elif sub in ("checkout", "restore", "switch"):
        paths = [p for p in positional(rest) if p != "--"]
        if "." in paths or not paths or sub == "switch":
            staged_too = sub == "restore" and {"--staged", "-S"} & set(rest)
            paths = tracked if staged_too else worktree
        out.append("discards uncommitted changes in " + (", ".join(paths) or "(none right now)"))
    elif sub == "branch":
        names = positional(rest)
        out.append(f"deletes branch {names[0] if names else '?'}: commits only on it are lost")
    elif sub == "push":
        out.append("overwrites the branch on the remote")
    elif sub == "stash":
        out.append("deletes stashed work")
    elif sub == "rebase":
        out.append(f"rewrites the commits of {branch or 'the branch'}")
    elif sub == "rm":
        out.append("deletes " + ", ".join(p for p in positional(rest)))
    elif sub == "reflog":
        out.append("removes the record git uses to recover lost commits")
    return out or ["this can't be undone easily"]


# ---------------------------------------------------------------------------------------------- git


def git(args: List[str], cwd: str) -> Tuple[int, str]:
    p = subprocess.run(["git"] + args, cwd=cwd, capture_output=True, text=True)
    return p.returncode, (p.stdout if p.returncode == 0 else p.stderr).rstrip("\n")


def collect_context(cwd: str) -> Tuple[str, dict]:
    code, top = git(["rev-parse", "--show-toplevel"], cwd)
    if code != 0:
        raise SystemExit("gitask: not inside a git repository")
    _, branch = git(["branch", "--show-current"], cwd)
    code, upstream = git(["rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"], cwd)
    upstream = upstream if code == 0 else ""
    _, remotes = git(["remote"], cwd)
    _, branches = git(["for-each-ref", "--format=%(refname:short)", "refs/heads"], cwd)
    _, status = git(["status", "--porcelain"], cwd)
    code, commits = git(["log", "--oneline", "-5"], cwd)
    facts = {
        "branch": branch, "upstream": upstream, "remotes": remotes.split(), "branches": branches.split(),
        "status": [s for s in status.split("\n") if s], "commits": commits.split("\n") if code == 0 and commits else [],
    }
    return git_context(**facts), facts


# ---------------------------------------------------------------------------------------------- terminal

USE_COLOR = sys.stdout.isatty() and "NO_COLOR" not in os.environ


def paint(text: str, code: str) -> str:
    return f"\033[{code}m{text}\033[0m" if USE_COLOR else text


COLOR = {READ: "32", CHANGE: "33", DESTRUCTIVE: "1;31"}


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


def main(argv: Optional[List[str]] = None) -> int:
    ap = argparse.ArgumentParser(description="Plain English -> git commands, run only after you approve them.")
    ap.add_argument("request", nargs="+", help="what you want git to do, in plain words")
    ap.add_argument("--model", default=DEFAULT_MODEL, help=f"Ollama model (default {DEFAULT_MODEL})")
    ap.add_argument("--repo", default=".", help="repository folder (default: the current folder)")
    ap.add_argument("--dry-run", action="store_true", help="show the commands, never run them")
    ap.add_argument("--no-example", action="store_true", help="send the request without the worked example")
    a = ap.parse_args(argv)
    request = " ".join(a.request)

    context, facts = collect_context(a.repo)
    try:
        reply, secs = ask_json(a.model, GIT_SYSTEM, git_prompt(context, request, not a.no_example), GIT_SCHEMA)
    except LLMError as e:
        print(f"gitask: {e}", file=sys.stderr)
        return 2
    status = reply.get("status")
    explanation = str(reply.get("explanation", "")).strip()
    if status == "not_git":
        print("That isn't a git task." + (f" {explanation}" if explanation else ""))
        return 1
    commands = [str(c).strip() for c in reply.get("commands") or [] if str(c).strip()]
    if status != "ok" or not commands:
        print("Not sure what you want git to do. Try saying it another way." +
              (f" ({explanation})" if explanation else ""))
        return 1

    planned = []
    for cmd in commands[:3]:
        try:
            args = parse_command(cmd)
        except Refused as e:
            print(paint(f"  {cmd}", COLOR[DESTRUCTIVE]))
            print(f"Refused: this command {e}. Nothing was run.")
            return 1
        planned.append((cmd, args, classify(args, facts["branches"])))

    level = max((lvl for _, _, lvl in planned), key=RANK.get)
    width = max(len(c) for c, _, _ in planned)
    print()
    for cmd, _, lvl in planned:
        print("  " + paint(cmd.ljust(width), COLOR[lvl]) + "   " + paint(lvl, COLOR[lvl]))
    if explanation:
        print(f"  {explanation}")
    print(paint(f"  ({a.model}, {secs:.1f} s)", "2"))
    if level == DESTRUCTIVE:
        print()
        print(paint("  Warning: this can't be undone.", COLOR[DESTRUCTIVE]))
        for _, args, lvl in planned:
            if lvl == DESTRUCTIVE:
                for c in consequences(args, facts["status"], facts["branch"]):
                    print(paint(f"  - {c}", COLOR[DESTRUCTIVE]))
    print()
    if a.dry_run:
        print("Dry run: nothing was run.")
        return 0
    if not confirm(level):
        print("Cancelled. Nothing was run.")
        return 1
    for cmd, args, _ in planned:
        print(paint(f"$ {cmd}", "2"), flush=True)
        p = subprocess.run(["git"] + args, cwd=a.repo)  # an argument list: no shell is involved
        if p.returncode != 0:
            print(f"Stopped: '{cmd}' failed (exit {p.returncode}).")
            return p.returncode
    return 0


if __name__ == "__main__":
    sys.exit(main())
