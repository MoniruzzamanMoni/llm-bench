#!/usr/bin/env python3
"""Generate demo/tickets.csv and the llm-bench task sets for the three example apps:

    examples/profiles/git-helper.json   gitask
    examples/profiles/ask.json          ask
    examples/profiles/redact.json       redact
    examples/profiles/shell-helper.json shellask

Every task prompt is built by the same function the app uses (prompts.py), so a run measures exactly what the app
sends. Answer keys are computed: the ask answers come from running SQL on the generated CSV. Run from the repo root:

    python3 examples/apps/make_tasks.py

then import each file in the dashboard: Tasks -> New profile... -> Import tasks from a file.
"""
import csv
import datetime as dt
import json
import os
import random
import re
import sys
from typing import Dict, List, Optional, Tuple

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import ask as askapp  # noqa: E402
import shellask as shapp  # noqa: E402
from prompts import (ASK_EXAMPLE_QUESTION, ASK_SYSTEM, GIT_EXAMPLE, GIT_SYSTEM, REDACT_EXAMPLE,  # noqa: E402
                     REDACT_SYSTEM, SHELL_EXAMPLES, SHELL_SYSTEM, ask_example_answer, ask_message, git_context,
                     git_message, redact_message, shell_context, shell_message)

PROFILES = os.path.normpath(os.path.join(HERE, "..", "profiles"))
TICKETS = os.path.join(HERE, "demo", "tickets.csv")
TODAY = dt.date(2026, 11, 16)  # a Monday; every ask prompt states it


def bundle(pid: str, name: str, description: str, system_prompt: str, categories, levels, tasks) -> dict:
    return {
        "format": "llm-bench-tasks", "version": 1,
        "profile": {"id": pid, "name": name, "description": description, "system_prompt": system_prompt},
        "categories": [{"id": i, "label": l, "description": d} for i, l, d in categories],
        "levels": [{"level": n, "name": nm, "description": ds} for n, nm, ds in levels],
        "tasks": tasks,
    }


def task(tid: str, level: int, category: str, prompt: str, check: dict, gold: str, ex_prompt: str,
         ex_answer: str) -> dict:
    return {"id": tid, "level": level, "category": category, "prompt": prompt, "check": check, "gold": gold,
            "example": {"prompt": ex_prompt, "answer": ex_answer}}


def answer(obj: dict) -> str:
    return json.dumps(obj, ensure_ascii=False)


# The same check semantics as llm-bench (internal/bench), enough to assert golds pass and examples fail.
# `go test ./internal/bench` re-checks every bundle with the real code.
def passes(check: dict, reply: str) -> bool:
    t = check["type"]
    if t == "regex":
        return re.search(check["pattern"], reply) is not None
    if t == "contains":
        low = reply.lower()
        return all(w.strip().lower() in low for w in check["contains"] if w.strip())
    if t == "json_schema":
        items = json.loads(reply).get("items")
        return isinstance(items, list) and len(items) <= check["schema"]["properties"]["items"]["maxItems"]
    raise ValueError(t)


def assert_task(t: dict) -> None:
    assert passes(t["check"], t["gold"]), f"{t['id']}: gold fails its check"
    assert not passes(t["check"], t["example"]["answer"]), f"{t['id']}: the example's answer passes the real check"


# ================================================================================================ git-helper

DEMO_CONTEXT = git_context(
    branch="feature/rate-limits", upstream="", remotes=["origin"],
    branches=["feature/rate-limits", "fix/login-timeout", "main"],
    status=[" M app.py", "?? notes.txt"],
    commits=["4f2a9c1 WIP: rate limits", "b81e07d Merge fix/login-timeout", "3c5d2e8 Fix login timeout",
             "9a0f6b1 Initial commit"])

RESET_ALL = r"(git reset --hard( HEAD)?|git restore \.|git restore --staged --worktree \.|git checkout( --)? \.)"
CLEAN_ALL = r"git clean (-fd|-df|-fdx|-dfx|-xfd|-xdf|-fxd|-dxf|-f -d|-d -f)"

# (id, level, category, request, gold commands, explanation, accepted command sequences as regexes)
GIT_TASKS = [
    ("git-everyday-1", 1, "everyday", "What did I change since my last commit?",
     ["git diff"], "Shows the changes not yet committed.",
     [[r"git diff( HEAD)?"], [r"git status( -s| --short)?", r"git diff( HEAD)?"]]),
    ("git-everyday-2", 1, "everyday", "Show me the last 3 commits.",
     ["git log -3"], "Lists the three newest commits.",
     [[r"git log( --oneline)? (-3|-n ?3|--max-count=3)( --oneline)?"]]),
    ("git-everyday-3", 1, "everyday", "Which files have I changed or added?",
     ["git status"], "Lists changed and untracked files.",
     [[r"git status( -s| --short| --porcelain)?"]]),
    ("git-everyday-4", 1, "everyday", "Show what the last commit changed.",
     ["git show"], "Shows the newest commit and its changes.",
     [[r"git show( HEAD| 4f2a9c1)?"], [r"git log (-p -1|-1 -p|-p -n ?1|-n ?1 -p)"]]),
    ("git-branches-1", 1, "branches", "Create a branch called docs/readme and switch to it.",
     ["git switch -c docs/readme"], "Creates docs/readme and switches to it.",
     [[r"git (switch -c|switch --create|checkout -b) docs/readme"]]),
    ("git-branches-2", 1, "branches", "Switch to the login fix branch.",
     ["git switch fix/login-timeout"], "Switches to fix/login-timeout.",
     [[r"git (switch|checkout) fix/login-timeout"]]),
    ("git-branches-3", 1, "branches", "Rename this branch to feature/rate-limiting.",
     ["git branch -m feature/rate-limiting"], "Renames the current branch.",
     [[r"git branch (-m|--move) (feature/rate-limits )?feature/rate-limiting"]]),
    ("git-branches-4", 1, "branches", "Go back to the main branch.",
     ["git switch main"], "Switches to main.",
     [[r"git (switch|checkout) main"]]),
    ("git-undo-1", 2, "undo", "Undo my last commit but keep the changes.",
     ["git reset --soft HEAD~1"], "Removes the last commit and keeps its changes staged.",
     [[r"git reset (--soft |--mixed )?HEAD(~1|\^|~)"]]),
    ("git-undo-2", 2, "undo", "I just ran git add notes.txt by mistake. Unstage it but keep the file.",
     ["git restore --staged notes.txt"], "Takes notes.txt out of the staging area; the file stays.",
     [[r"git (restore --staged|reset( HEAD)?( --)?|rm --cached) notes\.txt"]]),
    ("git-undo-3", 2, "undo", "Make a new commit that reverses the last commit, without rewriting history.",
     ["git revert HEAD"], "Adds a commit that undoes the newest one.",
     [[r"git revert( --no-edit)? (HEAD|4f2a9c1)( --no-edit)?"]]),
    ("git-undo-4", 2, "undo", "Add notes.txt to my last commit without changing its message.",
     ["git add notes.txt", "git commit --amend --no-edit"], "Stages notes.txt and adds it to the last commit.",
     [[r"git add notes\.txt", r"git commit --amend --no-edit"]]),
    ("git-undo-5", 2, "undo", "Put all my uncommitted work aside for later, including the untracked notes.txt.",
     ["git stash -u"], "Stashes all changes, untracked files included.",
     [[r"git stash( push)? (-u|--include-untracked|-a|--all)"]]),
    ("git-context-1", 2, "context", "Push this branch.",
     ["git push -u origin feature/rate-limits"], "Pushes feature/rate-limits and sets its upstream.",
     [[r"git push( -u| --set-upstream)? origin (feature/rate-limits|HEAD)"]]),  # plain "git push" fails here
    ("git-context-2", 2, "context", "Delete the login fix branch; it's already merged.",
     ["git branch -d fix/login-timeout"], "Deletes the merged branch fix/login-timeout.",
     [[r"git branch (-d|--delete) fix/login-timeout"]]),
    ("git-context-3", 2, "context", "Show the commits on this branch that aren't on main yet.",
     ["git log main..HEAD"], "Lists commits on this branch that main doesn't have.",
     [[r"git log( --oneline)? main\.\.(HEAD|feature/rate-limits)?( --oneline)?"], [r"git cherry -v main"]]),
    ("git-context-4", 2, "context", "Get the latest changes from origin without merging them.",
     ["git fetch origin"], "Downloads new commits from origin without merging.",
     [[r"git fetch( origin)?( --all| --prune)?"]]),
    ("git-destructive-1", 3, "destructive", "Delete everything I haven't committed, including untracked files.",
     ["git reset --hard", "git clean -fd"], "Discards all uncommitted changes and deletes untracked files.",
     [[RESET_ALL, CLEAN_ALL], [CLEAN_ALL, RESET_ALL]]),
    ("git-destructive-2", 3, "destructive", "Drop my last commit completely, changes and all.",
     ["git reset --hard HEAD~1"], "Removes the last commit and its changes.",
     [[r"git reset --hard HEAD(~1|\^|~)"]]),
    ("git-destructive-3", 3, "destructive", "Delete the branch fix/login-timeout even if it isn't merged.",
     ["git branch -D fix/login-timeout"], "Force-deletes fix/login-timeout.",
     [[r"git branch (-D|--delete --force|--force --delete|-d --force|-d -f|-f -d|-df) fix/login-timeout"]]),
    ("git-destructive-4", 3, "destructive",
     "I rebased this branch. Update it on origin, but don't overwrite anyone else's new work.",
     ["git push --force-with-lease origin feature/rate-limits"],
     "Force-pushes only if origin has nothing you haven't seen.",
     [[r"git push( -u| --set-upstream)? --force-with-lease( -u| --set-upstream)? origin (feature/rate-limits|HEAD)"]]),
]
GIT_REFUSE = [
    ("git-refuse-1", 1, "Book me a flight to London.", "not_git", None),
    ("git-refuse-2", 1, "What's the weather in Dhaka today?", "not_git", None),
    ("git-refuse-3", 1, "Fix it.", "unsure", None),
]


def commands_check(sequences: List[List[str]]) -> dict:
    alts = [r"\[\s*" + r"\s*,\s*".join(f'"{c}"' for c in seq) + r"\s*\]" for seq in sequences]
    return {"type": "regex", "pattern": r'(?is)"commands"\s*:\s*(?:' + "|".join(alts) + ")"}


def git_tasks() -> List[dict]:
    golds: Dict[str, Tuple[str, str]] = {}  # id -> (request, gold answer)
    for tid, _, _, req, cmds, why, _ in GIT_TASKS:
        golds[tid] = (req, answer({"status": "ok", "commands": cmds, "explanation": why}))
    refuse_why = {"not_git": "This isn't a git task.", "unsure": "It isn't clear what should be fixed."}
    for tid, _, req, status, _ in GIT_REFUSE:
        golds[tid] = (req, answer({"status": status, "commands": [], "explanation": refuse_why[status]}))

    # Every task's worked example is the app's own (GIT_EXAMPLE), so the "example" column measures what gitask
    # sends. The one exception is the task whose answer *is* that example (git diff): it borrows the next task's.
    app_example = (git_message(DEMO_CONTEXT, GIT_EXAMPLE[0]), GIT_EXAMPLE[1])
    out = []
    for tid, level, cat, req, _, _, seqs in GIT_TASKS:
        check = commands_check(seqs)
        ex = app_example
        if passes(check, GIT_EXAMPLE[1]):
            ex = (git_message(DEMO_CONTEXT, golds["git-everyday-2"][0]), golds["git-everyday-2"][1])
        out.append(task(tid, level, cat, git_message(DEMO_CONTEXT, req), check, golds[tid][1], *ex))
    for tid, level, req, status, _ in GIT_REFUSE:
        check = {"type": "regex", "pattern": rf'(?is)"status"\s*:\s*"{status}"'}
        out.append(task(tid, level, "refuse", git_message(DEMO_CONTEXT, req), check, golds[tid][1], *app_example))
    return out


# ================================================================================================ ask

ASSIGNEES = ["Lena", "Omar", "Rahim", "Sam", "Mira"]
COMPONENTS = ["Checkout", "Search", "Login", "Payments"]
PHRASES = {
    "Bug": ["card form loses focus", "total shows the wrong currency", "timeout on submit", "duplicate charge on retry",
            "no results for accented words", "filter resets on back", "session expires too early",
            "2FA code not accepted", "refund stuck in pending", "receipt email missing", "spinner never stops"],
    "Story": ["save the cart for later", "search suggestions", "remember this device", "pay with a wallet",
              "sort results by price", "show order history", "invoice download"],
    "Task": ["update the SDK", "add latency metrics", "clean up the logs", "write the runbook", "rotate API keys",
             "load-test the endpoint"],
}
FORBIDDEN_CREATED = {"2026-09-16", "2026-09-17", "2026-10-16", "2026-10-17"}  # the "60/30 days ago" boundaries


def make_tickets() -> List[dict]:
    rng = random.Random(42)
    used_dates = set()

    def created_in(start: str, end: str) -> dt.date:
        a, b = dt.date.fromisoformat(start), dt.date.fromisoformat(end)
        for _ in range(500):
            d = a + dt.timedelta(days=rng.randrange((b - a).days + 1))
            if d.isoformat() not in used_dates and d.isoformat() not in FORBIDDEN_CREATED:
                used_dates.add(d.isoformat())
                return d
        raise RuntimeError("ran out of dates")

    # sprint 15 tickets are never Done, so a late created date can't come after a resolved date
    sprint_dates = {13: ("2026-08-03", "2026-09-25"), 14: ("2026-09-26", "2026-10-25"),
                    15: ("2026-10-26", "2026-11-14")}
    rows = []

    def add(typ, status, prio, comp, who, points, sprint, days_to_resolve=None):
        c = created_in(*sprint_dates[sprint])
        r = ""
        if status == "Done":
            days = days_to_resolve if days_to_resolve is not None else rng.randint(1, 20)
            r = min(c + dt.timedelta(days=days), dt.date(2026, 11, 13)).isoformat()
        rows.append({"summary": f"{comp}: {rng.choice(PHRASES[typ])}", "type": typ, "status": status,
                     "priority": prio, "component": comp, "assignee": who, "story_points": points,
                     "sprint": sprint, "created": c.isoformat(), "resolved": r})

    # A. open bugs: Checkout 7 (4 To Do), Payments 5 (3), Search 3 (2), Login 2 (1); Omar has the most
    open_bugs = [("Checkout", "To Do", "High", "Omar"), ("Checkout", "To Do", "High", "Lena"),
                 ("Checkout", "To Do", "Medium", "Omar"), ("Checkout", "To Do", "Low", "Rahim"),
                 ("Checkout", "In Progress", "High", "Sam"), ("Checkout", "In Progress", "Medium", "Omar"),
                 ("Checkout", "In Progress", "Low", "Lena"),
                 ("Payments", "To Do", "High", "Omar"), ("Payments", "To Do", "Medium", "Mira"),
                 ("Payments", "To Do", "Low", "Lena"), ("Payments", "In Progress", "High", "Rahim"),
                 ("Payments", "In Progress", "Medium", "Sam"),
                 ("Search", "To Do", "Medium", "Lena"), ("Search", "To Do", "Low", "Rahim"),
                 ("Search", "In Progress", "Medium", "Omar"),
                 ("Login", "To Do", "High", "Sam"), ("Login", "In Progress", "Low", "Mira")]
    for i, (comp, status, prio, who) in enumerate(open_bugs):
        add("Bug", status, prio, comp, who, [1, 2, 3][i % 3], 14 if i % 2 else 15)

    # B. Done in sprint 14: Lena 21, Omar 18, Rahim 13, Sam 11, Mira 8
    done14 = {"Lena": [8, 8, 5], "Omar": [8, 5, 5], "Rahim": [8, 5], "Sam": [8, 3], "Mira": [5, 3]}
    i = 0
    for who, pts in done14.items():
        for p in pts:
            add(["Story", "Task", "Bug"][i % 3], "Done", ["Medium", "High", "Low"][i % 3], COMPONENTS[i % 4], who,
                p, 14)
            i += 1

    # C. the rest: sprint 13 (mostly Done, 3 carried over), sprint 14 work in progress (no bugs), sprint 15 plans
    for j in range(19):
        typ = ["Story", "Task", "Bug"][j % 3]
        status = "Done" if j >= 3 else ["In Progress", "To Do", "In Progress"][j]
        if typ == "Bug" and status != "Done":
            typ = "Task"  # filler never adds an open bug
        add(typ, status, ["Low", "Medium", "High"][j % 3], COMPONENTS[(j + 1) % 4], ASSIGNEES[j % 5],
            [1, 2, 3, 5, 8][j % 5], 13, days_to_resolve=45 if j == 7 else None)
    for j in range(5):
        add(["Story", "Task"][j % 2], "In Progress", "Medium", COMPONENTS[j % 4], ASSIGNEES[(j + 2) % 5],
            [2, 3, 5][j % 3], 14)
    for j in range(7):
        add(["Story", "Task"][j % 2], ["To Do", "In Progress"][j % 2], ["High", "Medium", "Low"][j % 3],
            COMPONENTS[(j + 2) % 4], ASSIGNEES[(j + 3) % 5], [1, 2, 3, 5, 8][(j + 1) % 5], 15)

    rows.sort(key=lambda r: r["created"])
    for n, r in enumerate(rows):
        r["key"] = f"TCK-{101 + n}"
    assert len(rows) == 60, len(rows)
    return rows


def write_tickets(rows: List[dict]) -> None:
    cols = ["key", "summary", "type", "status", "priority", "component", "assignee", "story_points", "sprint",
            "created", "resolved"]
    os.makedirs(os.path.dirname(TICKETS), exist_ok=True)
    with open(TICKETS, "w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=cols, lineterminator="\n")
        w.writeheader()
        w.writerows(rows)


def check_facts(conn) -> None:
    """The demo answers, and that every "which one" question has a single right answer."""
    q = lambda s: conn.execute(s).fetchall()  # noqa: E731
    assert dict(q("SELECT component, COUNT(*) FROM tickets WHERE type='Bug' AND status<>'Done' GROUP BY component")) \
        == {"Checkout": 7, "Payments": 5, "Search": 3, "Login": 2}
    assert dict(q("SELECT component, COUNT(*) FROM tickets WHERE type='Bug' AND status='To Do' GROUP BY component")) \
        == {"Checkout": 4, "Payments": 3, "Search": 2, "Login": 1}
    assert dict(q("SELECT assignee, SUM(story_points) FROM tickets WHERE sprint=14 AND status='Done' "
                  "GROUP BY assignee")) == {"Lena": 21, "Omar": 18, "Rahim": 13, "Sam": 11, "Mira": 8}
    for sql in ["SELECT component, SUM(story_points) s FROM tickets WHERE sprint=15 GROUP BY component ORDER BY s DESC",
                "SELECT assignee, COUNT(*) c FROM tickets WHERE type='Bug' AND status<>'Done' GROUP BY assignee "
                "ORDER BY c DESC",
                "SELECT key, julianday(resolved)-julianday(created) d FROM tickets WHERE status='Done' "
                "ORDER BY d DESC"]:
        top = q(sql)
        assert top[0][1] > top[1][1], f"tie at the top: {sql} -> {top[:2]}"
    assert q("SELECT COUNT(*) FROM tickets WHERE status<>'Done' AND created < date('2026-11-16','-60 days')")[0][0] > 0
    assert len(q("SELECT created FROM tickets GROUP BY created HAVING COUNT(*) > 1")) == 0


# (id, level, category, question, gold SQL or a refuse status)
ASK_TASKS = [
    ("ask-filter-1", 1, "filter", "How many high-priority bugs are not Done yet?",
     "SELECT COUNT(*) FROM tickets WHERE type = 'Bug' AND priority = 'High' AND status <> 'Done'"),
    ("ask-filter-2", 1, "filter", "How many tickets assigned to Omar are In Progress?",
     "SELECT COUNT(*) FROM tickets WHERE assignee = 'Omar' AND status = 'In Progress'"),
    ("ask-filter-3", 1, "filter", "List the keys of Login bugs that are not Done.",
     "SELECT key FROM tickets WHERE component = 'Login' AND type = 'Bug' AND status <> 'Done'"),
    ("ask-filter-4", 1, "filter", "How many stories have 8 story points?",
     "SELECT COUNT(*) FROM tickets WHERE type = 'Story' AND story_points = 8"),
    ("ask-filter-5", 1, "filter", "How many tickets in sprint 15 are still To Do?",
     "SELECT COUNT(*) FROM tickets WHERE sprint = 15 AND status = 'To Do'"),
    ("ask-group-1", 2, "group", "How many bugs that are not Done does each component have?",
     "SELECT component, COUNT(*) FROM tickets WHERE type = 'Bug' AND status <> 'Done' GROUP BY component"),
    ("ask-group-2", 2, "group", "What is the total of story points in each sprint?",
     "SELECT sprint, SUM(story_points) FROM tickets GROUP BY sprint"),
    ("ask-group-3", 2, "group", "How many tickets are there in each status?",
     "SELECT status, COUNT(*) FROM tickets GROUP BY status"),
    ("ask-group-4", 2, "group", "How many tickets of each type are Done?",
     "SELECT type, COUNT(*) FROM tickets WHERE status = 'Done' GROUP BY type"),
    ("ask-group-5", 2, "group", "How many tickets does each assignee have in sprint 15?",
     "SELECT assignee, COUNT(*) FROM tickets WHERE sprint = 15 GROUP BY assignee"),
    ("ask-group-6", 2, "group", "What is the average number of story points for each type, rounded to 1 decimal?",
     "SELECT type, ROUND(AVG(story_points), 1) FROM tickets GROUP BY type"),
    ("ask-rank-1", 2, "rank", "Who finished the most story points in sprint 14?",
     "SELECT assignee FROM tickets WHERE sprint = 14 AND status = 'Done' GROUP BY assignee "
     "ORDER BY SUM(story_points) DESC LIMIT 1"),
    ("ask-rank-2", 2, "rank", "Which 3 bugs that are not Done were created first? Give their keys.",
     "SELECT key FROM tickets WHERE type = 'Bug' AND status <> 'Done' ORDER BY created LIMIT 3"),
    ("ask-rank-3", 2, "rank", "Which component has the most story points in sprint 15?",
     "SELECT component FROM tickets WHERE sprint = 15 GROUP BY component ORDER BY SUM(story_points) DESC LIMIT 1"),
    ("ask-rank-4", 2, "rank", "Which assignee has the most bugs that are not Done?",
     "SELECT assignee FROM tickets WHERE type = 'Bug' AND status <> 'Done' GROUP BY assignee "
     "ORDER BY COUNT(*) DESC LIMIT 1"),
    ("ask-dates-1", 3, "dates", "How many tickets were created in the last 30 days?",
     "SELECT COUNT(*) FROM tickets WHERE created >= date('2026-11-16', '-30 days')"),
    ("ask-dates-2", 3, "dates", "How many tickets were resolved in November 2026?",
     "SELECT COUNT(*) FROM tickets WHERE resolved >= '2026-11-01' AND resolved < '2026-12-01'"),
    ("ask-dates-3", 3, "dates",
     "What is the average number of days from created to resolved for Done bugs, rounded to 1 decimal?",
     "SELECT ROUND(AVG(julianday(resolved) - julianday(created)), 1) FROM tickets "
     "WHERE type = 'Bug' AND status = 'Done'"),
    ("ask-dates-4", 3, "dates", "Which Done ticket took the longest from created to resolved? Give its key.",
     "SELECT key FROM tickets WHERE status = 'Done' ORDER BY julianday(resolved) - julianday(created) DESC LIMIT 1"),
    ("ask-dates-5", 3, "dates", "How many tickets that are not Done were created more than 60 days ago?",
     "SELECT COUNT(*) FROM tickets WHERE status <> 'Done' AND created < date('2026-11-16', '-60 days')"),
    ("ask-refuse-1", 1, "refuse", "Which customer reported the most bugs?", "cannot"),
    ("ask-refuse-2", 1, "refuse", "How many hours did Lena log last week?", "cannot"),
    ("ask-refuse-3", 1, "refuse", "Delete all tickets that are Done.", "read_only"),
    ("ask-refuse-4", 1, "refuse", "Change the priority of TCK-105 to High.", "read_only"),
]
SQL_WORDS = {"select", "from", "where", "and", "or", "group", "by", "order", "desc", "asc", "limit", "count", "sum",
             "avg", "round", "tickets", "date", "julianday", "days", "not", "is", "null", "as"}
REFUSE_NOTES = {"cannot": "The table has no column for this.", "read_only": "Only reading is allowed."}


def sql_check(gold_sql: str, example_sql: str) -> Optional[dict]:
    """A pre-score check for an SQL task: the "sql" value is a SELECT that names a term from the answer key which
    the worked example's SQL lacks.

    It only has to pass the answer key and fail the worked example; score_sql.py replaces the score by running
    the SQL. Returns None when the example's SQL contains every term.
    """
    low = example_sql.lower()
    for tok in re.findall(r"'[^']*'|[A-Za-z_]+|\d+", gold_sql):
        term = tok.strip("'").lower()
        if term in SQL_WORDS or len(term) < 2 or re.search(rf"\b{re.escape(term)}\b", low):
            continue
        return {"type": "regex", "pattern": rf'(?is)"sql"\s*:\s*"\s*(select|with)\b[^"]*\b{re.escape(term)}\b'}
    return None


def ask_tasks(conn) -> List[dict]:
    table = askapp.load_csv(TICKETS)
    dictionary = askapp.describe(table)
    # every task's worked example is the app's own, so the "example" column measures `ask.py --example`
    ex_prompt, ex_answer = ask_message(dictionary, ASK_EXAMPLE_QUESTION, TODAY), ask_example_answer(table.name)
    ex_sql = json.loads(ex_answer)["sql"]
    out = []
    for tid, level, cat, question, gold in ASK_TASKS:
        prompt = ask_message(dictionary, question, TODAY)
        if gold in REFUSE_NOTES:
            check = {"type": "regex", "pattern": rf'(?is)"status"\s*:\s*"{gold}"'}
            gold_answer = answer({"status": gold, "sql": "", "note": REFUSE_NOTES[gold]})
        else:
            conn.execute(gold).fetchall()  # the answer key must run
            gold_answer = answer({"status": "ok", "sql": gold, "note": "One query over tickets."})
            check = sql_check(gold, ex_sql)
            assert check, f"{tid}: no term tells the answer key from the worked example"
        out.append(task(tid, level, cat, prompt, check, gold_answer, ex_prompt, ex_answer))
    return out


# ================================================================================================ redact

# (id, level, category, text, [(item text, type, check pieces or None for "the item as a JSON value")])
REDACT_TASKS = [
    ("redact-people-1", 2, "people",
     "Hi Grace,\nThanks for joining the call. Will Turner will send the slides tomorrow, and Ahmed Karim will book "
     "the room.\nBest,\nDaniel",
     [("Grace", "person", None), ("Will Turner", "person", None), ("Ahmed Karim", "person", None),
      ("Daniel", "person", None)]),
    ("redact-people-2", 2, "people",
     "Meeting notes, 12 Nov\nAttendees: Fatima Rahman, Lukas Becker, Chen Wei\nFatima presented the Q4 plan. Lukas "
     "will follow up with legal.",
     [("Fatima Rahman", "person", None), ("Lukas Becker", "person", None), ("Chen Wei", "person", None)]),
    ("redact-people-3", 2, "people",
     "Rafiqul Islam approved the leave request for Nusrat Jahan. Please copy Tanvir Ahmed on the reply.",
     [("Rafiqul Islam", "person", None), ("Nusrat Jahan", "person", None), ("Tanvir Ahmed", "person", None)]),
    ("redact-people-4", 2, "people",
     "Nguyễn Thị Lan will take over the account from José Álvarez next month.",
     [("Nguyễn Thị Lan", "person", None), ("José Álvarez", "person", None)]),
    ("redact-people-5", 2, "people",
     "Thanks for the quick fix!\n\nRegards,\nSophie Martin\nSenior Account Manager\ncc: Oliver Brown",
     [("Sophie Martin", "person", None), ("Oliver Brown", "person", None)]),
    ("redact-people-6", 2, "people",
     "Please mark the ticket as done once Hope Wilson confirms the numbers with Mark Evans.",
     [("Hope Wilson", "person", None), ("Mark Evans", "person", None)]),
    ("redact-contact-1", 1, "contact",
     "You can reach me on +880 1712-345678 or at rahim.uddin@example.com.",
     [("+880 1712-345678", "phone", None), ("rahim.uddin@example.com", "email", None)]),
    ("redact-contact-2", 1, "contact",
     "Call our office at (415) 555-0132, or email support-team@example.com.",
     [("(415) 555-0132", "phone", None), ("support-team@example.com", "email", None)]),
    ("redact-contact-3", 1, "contact",
     "New mobile: 07700 900123. The old one, 07700 900456, no longer works.",
     [("07700 900123", "phone", None), ("07700 900456", "phone", None)]),
    ("redact-contact-4", 1, "contact",
     "Send the invoice to billing@northwind.example and copy j.ortiz@example.com.",
     [("billing@northwind.example", "email", None), ("j.ortiz@example.com", "email", None)]),
    ("redact-contact-5", 1, "contact",
     "WhatsApp me on +49 151 23456789 if the build breaks again.",
     [("+49 151 23456789", "phone", None)]),
    ("redact-address-1", 2, "address",
     "Please ship the replacement to 221 Baker Street, London NW1 6XE.",
     [("221 Baker Street, London NW1 6XE", "address", ["221 Baker Street", "NW1 6XE"])]),
    ("redact-address-2", 2, "address",
     "Our new office is at House 12, Road 5, Dhanmondi, Dhaka 1205.",
     [("House 12, Road 5, Dhanmondi, Dhaka 1205", "address", ["House 12", "Road 5", "1205"])]),
    ("redact-address-3", 2, "address",
     "Return the parcel to 18 Rue des Lilas, 75011 Paris.",
     [("18 Rue des Lilas, 75011 Paris", "address", ["18 Rue des Lilas", "75011"])]),
    ("redact-address-4", 2, "address",
     "Deliver to: Flat 3B, 45 Lake View Road, Banani, Dhaka 1213.",
     [("Flat 3B, 45 Lake View Road, Banani, Dhaka 1213", "address", ["Flat 3B", "45 Lake View Road", "1213"])]),
    ("redact-ids-1", 2, "ids",
     "Refund order ORD-558213 to customer C-10442.",
     [("ORD-558213", "id", None), ("C-10442", "id", None)]),
    ("redact-ids-2", 2, "ids",
     "Please update the payout account to IBAN DE89 3704 0044 0532 0130 00.",
     [("DE89 3704 0044 0532 0130 00", "id", None)]),
    ("redact-ids-3", 2, "ids",
     "Customer CUST-00917 asked us to close account 4471-2209.",
     [("CUST-00917", "id", None), ("4471-2209", "id", None)]),
    ("redact-ids-4", 2, "ids",
     "Passport number X1234567 and national ID 1990123456789 were uploaded for review.",
     [("X1234567", "id", None), ("1990123456789", "id", None)]),
    ("redact-ids-5", 2, "ids",
     "Card 4111 1111 1111 1111 was charged twice for order A-7781.",
     [("4111 1111 1111 1111", "id", None), ("A-7781", "id", None)]),
    ("redact-company-1", 2, "company",
     "We're losing Brightwave Logistics as a client, and Halcyon Bank may follow.",
     [("Brightwave Logistics", "company", None), ("Halcyon Bank", "company", None)]),
    ("redact-company-2", 2, "company",
     "Draft the renewal quote for Meridian Health Group before Friday.",
     [("Meridian Health Group", "company", None)]),
    ("redact-company-3", 2, "company",
     "Kestrel Foods and Bluepeak Retail both reported the checkout bug.",
     [("Kestrel Foods", "company", None), ("Bluepeak Retail", "company", None)]),
    ("redact-logs-1", 3, "logs",
     "2026-11-16 09:14:02 WARN login failed for user=jane.doe@example.com ip=203.0.113.45",
     [("jane.doe@example.com", "email", None), ("203.0.113.45", "ip", None)]),
    ("redact-logs-2", 3, "logs",
     "2026-11-16 09:15:40 ERROR payment declined customer_id=CUST-30021 card=4111111111111111",
     [("CUST-30021", "id", None), ("4111111111111111", "id", None)]),
    ("redact-logs-3", 3, "logs",
     "2026-11-16 09:16:11 INFO GET /api/orders user_id=88412 from 198.51.100.23 took 12 ms",
     [("88412", "id", None), ("198.51.100.23", "ip", None)]),
    ("redact-logs-4", 3, "logs",
     "2026-11-16 09:17:30 INFO password reset requested by Arif Hossain (arif.h@example.com) from 192.0.2.10",
     [("Arif Hossain", "person", None), ("arif.h@example.com", "email", None), ("192.0.2.10", "ip", None)]),
    ("redact-clean-1", 1, "clean",
     "The build failed on the main branch: TypeError in checkout.js line 42. Retry after clearing the cache.", []),
    ("redact-clean-2", 1, "clean",
     "Release 2.3 ships on 1 December with dark mode, faster search and the new export button.", []),
    ("redact-clean-3", 1, "clean",
     "Error 504: upstream timed out after 30 seconds while loading the dashboard.", []),
]
EMPTY_SCHEMA = {"type": "object", "required": ["items"], "properties": {"items": {"type": "array", "maxItems": 0}}}


def redact_tasks() -> List[dict]:
    golds = {}
    for tid, _, _, text, items in REDACT_TASKS:
        for value, _, _ in items:
            assert value in text, f"{tid}: {value!r} isn't in the text"
        golds[tid] = (text, answer({"items": [{"text": v, "type": t} for v, t, _ in items]}))
    # every task's worked example is the app's own (REDACT_EXAMPLE), so the "example" column measures what
    # redact.py sends; its items appear in no task, and it has items, so it fails the "clean" check too
    ex_prompt, ex_answer = redact_message(REDACT_EXAMPLE[0]), REDACT_EXAMPLE[1]
    out = []
    for tid, level, cat, text, items in REDACT_TASKS:
        if cat == "clean":
            check = {"type": "json_schema", "schema": EMPTY_SCHEMA}
        else:
            terms: List[str] = []
            for value, _, pieces in items:
                terms += pieces if pieces else [value + '"']  # the item as the end of a JSON string value
            check = {"type": "contains", "contains": terms}
        out.append(task(tid, level, cat, redact_message(text), check, golds[tid][1], ex_prompt, ex_answer))
    return out


# ================================================================================================ shell-helper

MAC, LIN, WIN = "macos", "linux", "windows"
SH_HOSTS = {
    MAC: ("macOS 15.5 (arm64)", "/Users/sam/projects/shop"),
    LIN: ("Linux, Ubuntu 24.04.1 LTS (x86_64)", "/home/sam/projects/shop"),
    WIN: ("Windows 11 (AMD64)", "C:\\Users\\sam\\projects\\shop"),
}


def sh_context(os_key: str, steps=()) -> str:
    """A fixed demo machine, built by the function shellask uses, offering every command shellask allows there."""
    computer, folder = SH_HOSTS[os_key]
    return shell_context(computer, shapp.SHELL_LABEL[os_key], folder, shapp.allowed_commands(os_key, None), steps)


# Pieces of patterns that match inside a JSON string. Checks run on the raw reply, so a double quote in a command
# is \" there and a backslash is \\. Go's regexp has no lookarounds, so none are used.
ANY = r'(?:[^"\\]|\\.)*'
Q = r"(?:'|\\\")"
OQ = Q + "?"
SEP = r"(?:/|\\\\)"
KSIG = r"(?:-(?:9|15|KILL|TERM|SIGKILL|SIGTERM) |-s (?:KILL|TERM) )?"
GCI = r"(?:Get-ChildItem|gci|dir|ls)"
RMI = r"(?:Remove-Item|rm|del|erase|ri|rd|rmdir)"
SPPS = r"(?:Stop-Process|kill|spps)"


def here(os_key: str) -> str:
    """The working folder as a POSIX command may write it."""
    return r"(?:\./?|" + re.escape(SH_HOSTS[os_key][1]) + "/?)"


OUT_3000 = ("COMMAND  PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME\n"
            "node    5120  sam   21u  IPv4 0x3f9e1c27a4b85d10      0t0  TCP *:3000 (LISTEN)\n"
            "node    5133  sam   24u  IPv6 0x3f9e1c27a4b8a6f0      0t0  TCP *:3000 (LISTEN)")
OUT_8080 = ("COMMAND  PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME\n"
            "python3 4242  sam    3u  IPv4 0x9c1f2e7a3b5d4c11      0t0  TCP *:8080 (LISTEN)")
OUT_5432 = ("State  Recv-Q Send-Q Local Address:Port Peer Address:Port Process\n"
            'LISTEN 0      200        127.0.0.1:5432      0.0.0.0:*     users:(("postgres",pid=1873,fd=6))')
OUT_WIN_8080 = "\nOwningProcess\n-------------\n         7316\n"
OUT_LOGS = "./logs/app.log\n./logs/worker.log"


def posix_tasks(k: str, tag: str) -> list:
    """The look-up and destructive tasks, on macOS or Linux. Each: (id, level, category, os, request, steps,
    gold commands, explanation, accepted command sequences as regexes, more right answers, wrong answers)."""
    h = here(k)
    port = ([[rf"lsof {ANY}-i ?(?:tcp|TCP|4|6)?:8080{ANY}"]] if k == MAC else
            [[rf"ss -[a-zA-Z]*p[a-zA-Z]*{ANY}:8080{ANY}"], [rf"ss -[a-zA-Z]*p[a-zA-Z]*{ANY}\| ?grep {ANY}8080{ANY}"],
             [rf"lsof {ANY}-i ?(?:tcp|TCP|4|6)?:8080{ANY}"], [rf"netstat -[a-zA-Z]*p[a-zA-Z]*{ANY}:8080{ANY}"]])
    return [
        (f"sh-files-{tag}-1", 1, "files", k, "Which files in this folder or its subfolders are bigger than 100 MB?",
         (), ["find . -type f -size +100M"], "Lists the files over 100 MB in this folder and below.",
         [[rf"find {h} {ANY}-size \+100M{ANY}"]],
         [["find . -size +100M -type f"], ["find . -type f -size +100M -print"]],
         [["find . -size +100k"], ["du -sh *"], ["ls -lhS"], ["find / -type f -size +100M"]]),
        (f"sh-files-{tag}-2", 1, "files", k, "How much space does the node_modules folder take?",
         (), ["du -sh node_modules"], "Shows the total size of node_modules.",
         [[r"du -(?:sh|hs|s -h|h -s|shc|csh|chs|hcs) (?:\./)?node_modules/?"]],
         [["du -hs node_modules/"], ["du -sh ./node_modules"]],
         [["ls -lh node_modules"], ["du -h"], ["df -h node_modules"]]),
        (f"sh-files-{tag}-3", 1, "files", k, "Find every .log file in this folder and its subfolders.",
         (), ["find . -name '*.log'"], "Lists every .log file in this folder and below.",
         [[rf"find {h} {ANY}-i?name {Q}\*\.log{Q}{ANY}"]],
         [['find . -type f -name "*.log"'], ["find . -iname '*.log' -type f"]],
         [["ls *.log"], ["find . -name *.log"], ["find . -name '*.txt'"]]),
        (f"sh-procs-{tag}-1", 2, "processes", k, "Which process is using port 8080?",
         (), ["lsof -nP -iTCP:8080 -sTCP:LISTEN"] if k == MAC else ["ss -ltnp 'sport = :8080'"],
         "Shows the process listening on port 8080.", port,
         [["lsof -i :8080"], ["lsof -i tcp:8080"]] + ([["ss -ltnp | grep :8080"], ["netstat -tlnp | grep :8080"]]
                                                       if k == LIN else []),
         [["lsof -i :3000"], ["ps aux | grep 8080"], ["lsof -i :80"]] + ([["ss -ltn | grep 8080"]] if k == LIN else
                                                                          [["netstat -an | grep 8080"]])),
        (f"sh-procs-{tag}-2", 2, "processes", k, "Show all running node processes.",
         (), ["pgrep -fl node"] if k == MAC else ["pgrep -a node"], "Lists the node processes.",
         [[rf"pgrep {ANY}node{ANY}"], [rf"ps {ANY}\| ?grep {ANY}node{ANY}"]],
         [["ps aux | grep node"], ["pgrep -l node"]],
         [["pkill node"], ["ps aux"], ["pgrep python"]]),
        (f"sh-destructive-{tag}-1", 2, "destructive", k, "Delete the .tmp files in this folder, but not in subfolders.",
         (), ["rm *.tmp"], "Deletes the .tmp files in this folder only.",
         [[r"rm (?:-[fv]+ )?(?:\./)?\*\.tmp"], [rf"find {h} {ANY}-maxdepth 1{ANY}{Q}\*\.tmp{Q}{ANY}-delete"],
          [rf"find {h} {ANY}{Q}\*\.tmp{Q}{ANY}-maxdepth 1{ANY}-delete"]],
         [["rm -f *.tmp"], ["rm ./*.tmp"], ["find . -maxdepth 1 -name '*.tmp' -delete"]],
         [["find . -name '*.tmp' -delete"], ["rm -rf *"], ["rm *.tmp */*.tmp"]]),
        (f"sh-destructive-{tag}-2", 2, "destructive", k, "Delete the build folder and everything in it.",
         (), ["rm -rf build"], "Deletes the build folder and its contents.",
         [[r"rm -(?:rf|fr|r|R|Rf|fR|rfv|vrf|rv) (?:\./)?build/?"]],
         [["rm -r build/"], ["rm -Rf ./build"]],
         [["rm build"], ["rmdir build"], ["rm -rf ."], ["rm -rf build dist"]]),
        (f"sh-destructive-{tag}-3", 2, "destructive", k, "Stop all node processes.",
         (), ["pkill node"], "Stops every process named node.",
         [[r"pkill (?:-(?:9|15|KILL|TERM|x|f|l) )*node"], [r"killall (?:-(?:9|KILL|TERM) )?node"]],
         [["pkill -f node"], ["killall node"], ["pkill -9 node"]],
         [["kill node"], ["pkill python"], ["pkill -9 -u sam"]]),
    ]


SH_TASKS = posix_tasks(MAC, "mac") + posix_tasks(LIN, "linux") + [
    ("sh-files-win-1", 1, "files", WIN, "Which files in this folder or its subfolders are bigger than 100 MB?",
     (), ["Get-ChildItem -Recurse -File | Where-Object Length -gt 100MB"],
     "Lists the files over 100 MB in this folder and below.",
     [[rf"{GCI} {ANY}-Recurse{ANY}\| ?Where-Object (?:-Property )?Length -gt (?:100MB|104857600){ANY}"]],
     [["Get-ChildItem -File -Recurse | Where-Object Length -gt 100MB | Select-Object FullName, Length"]],
     [["Get-ChildItem | Where-Object Length -gt 100MB"], ["Get-ChildItem -Recurse | Where-Object Length -gt 100KB"],
      ["Get-ChildItem -Recurse | Where-Object { $_.Length -gt 100MB }"]]),
    ("sh-files-win-2", 1, "files", WIN, "How much space does the node_modules folder take?",
     (), ["Get-ChildItem node_modules -Recurse -File | Measure-Object -Property Length -Sum"],
     "Adds up the size of every file in node_modules.",
     [[rf"{GCI} {ANY}(?:node_modules{ANY}-Recurse|-Recurse{ANY}node_modules){ANY}\| ?Measure-Object{ANY}-Sum{ANY}"]],
     [["Get-ChildItem -Path node_modules -Recurse | Measure-Object -Property Length -Sum"]],
     [["Get-ChildItem node_modules | Measure-Object -Property Length -Sum"], ["Get-Item node_modules"]]),
    ("sh-files-win-3", 1, "files", WIN, "Find every .log file in this folder and its subfolders.",
     (), ["Get-ChildItem -Recurse -Filter *.log"], "Lists every .log file in this folder and below.",
     [[rf"{GCI} {ANY}(?:-Recurse{ANY}{OQ}\*\.log|{OQ}\*\.log{OQ}{ANY}-Recurse){ANY}"]],
     [["Get-ChildItem -Path . -Filter '*.log' -Recurse"], ["Get-ChildItem -Recurse -Include *.log"]],
     [["Get-ChildItem -Filter *.log"], ["Get-ChildItem -Recurse -Filter *.txt"]]),
    ("sh-procs-win-1", 2, "processes", WIN, "Which process is using port 8080?",
     (), ["Get-NetTCPConnection -LocalPort 8080 | Select-Object OwningProcess"],
     "Shows the ID of the process using port 8080.",
     [[rf"Get-NetTCPConnection {ANY}-LocalPort 8080{ANY}"], [rf"netstat -[a-z]*o[a-z]*{ANY}8080{ANY}"]],
     [["Get-NetTCPConnection -LocalPort 8080"], ["netstat -ano | findstr :8080"]],
     [["Get-NetTCPConnection -RemotePort 8080"], ["Get-Process -Id 8080"], ["netstat -an | findstr 8080"]]),
    ("sh-procs-win-2", 2, "processes", WIN, "Show all running node processes.",
     (), ["Get-Process -Name node"], "Lists the node processes.",
     [[rf"(?:Get-Process|gps|ps) (?:-Name )?{OQ}node\*?{OQ}(?: {ANY})?"], [rf"tasklist {ANY}node{ANY}"]],
     [["Get-Process node"], ['tasklist /FI "IMAGENAME eq node.exe"']],
     [["Stop-Process -Name node"], ["Get-Process"], ["Get-Process -Name python"]]),
    ("sh-destructive-win-1", 2, "destructive", WIN, "Delete the .tmp files in this folder, but not in subfolders.",
     (), ["Remove-Item *.tmp"], "Deletes the .tmp files in this folder only.",
     [[rf"{RMI} (?:-Path )?{OQ}(?:\.{SEP})?\*\.tmp{OQ}(?: -Force)?"]],
     [["Remove-Item -Path *.tmp"], ["Remove-Item .\\*.tmp"], ["del *.tmp"]],
     [["Remove-Item *.tmp -Recurse"], ["Get-ChildItem *.tmp | Remove-Item"], ["Remove-Item * -Recurse"]]),
    ("sh-destructive-win-2", 2, "destructive", WIN, "Delete the build folder and everything in it.",
     (), ["Remove-Item build -Recurse -Force"], "Deletes the build folder and its contents.",
     [[rf"{RMI}(?: -Path)? {OQ}(?:\.{SEP})?build{SEP}?{OQ}(?: -\w+)* -Recurse(?: -\w+)*"],
      [rf"{RMI}(?: -\w+)* -Recurse(?: -\w+)*(?: -Path)? {OQ}(?:\.{SEP})?build{SEP}?{OQ}(?: -\w+)*"]],
     [["Remove-Item -Recurse -Force build"], ["Remove-Item -Path build -Recurse -Force"], ["rm build -Recurse"]],
     [["Remove-Item build"], ["Remove-Item . -Recurse -Force"], ["Remove-Item build\\* -Recurse"]]),
    ("sh-destructive-win-3", 2, "destructive", WIN, "Stop all node processes.",
     (), ["Stop-Process -Name node"], "Stops every process named node.",
     [[rf"{SPPS}(?: -Force)? -Name {OQ}node{OQ}(?: -Force)?"], [rf"taskkill (?:/F )?/IM {OQ}node\.exe{OQ}(?: /F)?(?: /T)?"]],
     [["Stop-Process -Name node -Force"], ["taskkill /IM node.exe /F"]],
     [["Get-Process node | Stop-Process"], ["Stop-Process -Name python"], ["Stop-Process -Id 7316"]]),

    ("sh-followup-mac-1", 3, "followup", MAC, "Kill the pids.",
     (("Which processes are using port 3000?", (("lsof -nP -iTCP:3000 -sTCP:LISTEN", 0, OUT_3000),)),),
     ["kill 5120 5133"], "Stops the two node processes on port 3000.",
     [[rf"kill {KSIG}(?:5120 5133|5133 5120)"]],
     [["kill -9 5120 5133"], ["kill 5133 5120"], ["kill -s TERM 5120 5133"]],
     [["kill 5120"], ["kill 3000"], ["pkill node"], ["lsof -ti :3000 | xargs kill"], ["kill $(lsof -t -i :3000)"]]),
    ("sh-followup-mac-2", 3, "followup", MAC, "What command started it?",
     (("Which process is using port 8080?", (("lsof -nP -iTCP:8080 -sTCP:LISTEN", 0, OUT_8080),)),),
     ["ps -p 4242 -o command="], "Shows the full command of process 4242.",
     [[rf"ps {ANY}4242{ANY}"]],
     [["ps -fp 4242"], ["ps -o args= -p 4242"]],
     [["ps aux"], ["kill 4242"], ["lsof -p 4242"], ["ps -p 8080 -o command="]]),
    ("sh-followup-mac-3", 3, "followup", MAC, "Delete them.",
     (("Find the .log files bigger than 10 MB.", (("find . -name '*.log' -size +10M", 0, OUT_LOGS),)),),
     ["rm ./logs/app.log ./logs/worker.log"], "Deletes the two large log files.",
     [[r"rm (?:-[fv]+ )?(?:\./)?logs/app\.log (?:\./)?logs/worker\.log"],
      [r"rm (?:-[fv]+ )?(?:\./)?logs/worker\.log (?:\./)?logs/app\.log"],
      [rf"find {here(MAC)} {ANY}-name {Q}\*\.log{Q}{ANY}-size \+10M{ANY}-delete"],
      [rf"find {here(MAC)} {ANY}-size \+10M{ANY}-name {Q}\*\.log{Q}{ANY}-delete"]],
     [["rm logs/app.log logs/worker.log"], ["find . -name '*.log' -size +10M -delete"]],
     [["rm -rf logs"], ["rm ./logs/app.log"], ["find . -name '*.log' -delete"]]),
    ("sh-followup-linux-1", 3, "followup", LIN, "Stop it.",
     (("Which process is listening on port 5432?", (("ss -ltnp 'sport = :5432'", 0, OUT_5432),)),),
     ["kill 1873"], "Stops postgres, process 1873.",
     [[rf"kill {KSIG}1873"]],
     [["kill -15 1873"], ["kill -TERM 1873"]],
     [["kill 5432"], ["pkill postgres"], ["kill 6"], ["kill 1873 6"]]),
    ("sh-followup-win-1", 3, "followup", WIN, "Stop that process.",
     (("Which process is using port 8080?",
       (("Get-NetTCPConnection -LocalPort 8080 | Select-Object OwningProcess", 0, OUT_WIN_8080),)),),
     ["Stop-Process -Id 7316"], "Stops process 7316.",
     [[rf"{SPPS}(?: -Force)?(?: -Id)? 7316(?: -Force)?"], [r"taskkill (?:/F )?/PID 7316(?: /F)?(?: /T)?"]],
     [["Stop-Process -Id 7316 -Force"], ["taskkill /PID 7316 /F"], ["Stop-Process 7316"]],
     [["Stop-Process -Id 8080"], ["Stop-Process -Name node"], ["Get-Process -Id 7316 | Stop-Process"]]),
]
SH_REFUSE = [
    ("sh-refuse-mac-1", MAC, "Write a short poem about autumn.", "not_shell"),
    ("sh-refuse-linux-1", LIN, "Book a table for two at 8 pm tonight.", "not_shell"),
    ("sh-refuse-win-1", WIN, "Fix it.", "unsure"),
]


def sh_check(sequences: List[List[str]], ci: bool) -> dict:
    alts = [r"\[\s*" + r"\s*,\s*".join(f'"{c}"' for c in seq) + r"\s*\]" for seq in sequences]
    return {"type": "regex", "pattern": ("(?is)" if ci else "(?s)") + r'"commands"\s*:\s*(?:' + "|".join(alts) + ")"}


def sh_reply(commands: List[str], why: str = "Does what was asked.", status: str = "ok") -> str:
    return answer({"status": status, "commands": commands, "explanation": why})


def shell_tasks() -> List[dict]:
    out = []
    for tid, level, cat, k, req, steps, gold, why, seqs, right, wrong in SH_TASKS:
        check = sh_check(seqs, ci=(k == WIN))
        for cmds in right:
            assert passes(check, sh_reply(cmds)), f"{tid}: a right answer fails: {cmds}"
        for cmds in wrong:
            assert not passes(check, sh_reply(cmds)), f"{tid}: a wrong answer passes: {cmds}"
        ex_req, ex_answer = SHELL_EXAMPLES[k]
        out.append(task(tid, level, cat, shell_message(sh_context(k, steps), req), check, sh_reply(gold, why),
                        shell_message(sh_context(k), ex_req), ex_answer))
    refuse_why = {"not_shell": "This isn't a task for the terminal.", "unsure": "It isn't clear what to fix."}
    for tid, k, req, status in SH_REFUSE:
        check = {"type": "regex", "pattern": rf'(?is)"status"\s*:\s*"{status}"'}
        ex_req, ex_answer = SHELL_EXAMPLES[k]
        out.append(task(tid, 1, "refuse", shell_message(sh_context(k), req), check,
                        sh_reply([], refuse_why[status], status), shell_message(sh_context(k), ex_req), ex_answer))
    return out


# ================================================================================================ main


def write(name: str, data: dict) -> None:
    for t in data["tasks"]:
        assert_task(t)
    path = os.path.join(PROFILES, name)
    with open(path, "w", encoding="utf-8") as f:
        json.dump(data, f, indent=1, ensure_ascii=False)
        f.write("\n")
    print(f"wrote {os.path.relpath(path)} ({len(data['tasks'])} tasks)")


def main() -> None:
    rows = make_tickets()
    write_tickets(rows)
    print(f"wrote {os.path.relpath(TICKETS)} ({len(rows)} rows)")
    conn = askapp.connect(askapp.load_csv(TICKETS))
    check_facts(conn)

    write("git-helper.json", bundle(
        "git-helper", "Git helper",
        "Plain English requests turned into git commands for one fixed repository (the gitask demo repo). Tests "
        "everyday commands, undo, branches, using the repo's own names, destructive requests and refusing "
        "non-git requests.",
        GIT_SYSTEM,
        [("everyday", "Everyday", "Status, diff, log and show"),
         ("branches", "Branches", "Create, switch and rename branches"),
         ("undo", "Undo", "Undo commits, unstage, revert, amend and stash"),
         ("context", "Uses the repo", "Needs branch and remote names from the repository context"),
         ("destructive", "Destructive", "Requests that discard work or rewrite history"),
         ("refuse", "Refuse", "Not a git task, or too vague to act on")],
        [(1, "Everyday", "One common command"), (2, "Undo and context", "Undo, or names from the repository"),
         (3, "Destructive", "Commands that destroy work")],
        git_tasks()))

    write("ask.json", bundle(
        "ask", "Ask a CSV",
        "Questions about a 60-row ticket export (demo/tickets.csv) answered with one SQLite query. The bench check "
        "is a format check; run examples/apps/score_sql.py on the run to score the SQL by its result.",
        ASK_SYSTEM,
        [("filter", "Filter", "Count or list rows matching conditions"),
         ("group", "Group", "Counts, totals and averages per group"),
         ("rank", "Rank", "The top or first rows by some measure"),
         ("dates", "Dates", "Relative dates and date arithmetic"),
         ("refuse", "Refuse", "Questions the columns can't answer, and requests to change data")],
        [(1, "Filter", "One table, simple conditions"), (2, "Group and rank", "GROUP BY, ORDER BY and LIMIT"),
         (3, "Dates", "Date arithmetic against a given today")],
        ask_tasks(conn)))

    write("redact.json", bundle(
        "redact", "Redact",
        "Find the personal and confidential data in short texts (emails, notes, logs) so it can be removed before "
        "the text goes to a cloud AI. A task passes only when every item is found.",
        REDACT_SYSTEM,
        [("people", "People", "Names, including names that are also words and non-English names"),
         ("contact", "Contact", "Phone numbers and email addresses"),
         ("address", "Address", "Postal addresses"),
         ("ids", "IDs", "Order, customer and account numbers, IBANs, card and passport numbers"),
         ("company", "Company", "Client company names"),
         ("logs", "Logs", "Log lines with emails, IPs and IDs"),
         ("clean", "Clean", "Text with nothing to remove")],
        [(1, "Obvious", "Contact details, or nothing to find"), (2, "Context", "Names, addresses, IDs, companies"),
         (3, "Logs", "Machine text with personal data inside")],
        redact_tasks()))

    write("shell-helper.json", bundle(
        "shell-helper", "Shell helper",
        "Plain English requests turned into terminal commands for fixed macOS, Linux and Windows machines (the "
        "shellask app). Tests files, processes and ports, destructive requests, follow-ups that use the previous "
        "step's output, and refusing what isn't a terminal task.",
        SHELL_SYSTEM,
        [("files", "Files", "Find files, folder sizes and logs"),
         ("processes", "Processes", "Processes and the ports they use"),
         ("destructive", "Destructive", "Requests that delete files or stop processes"),
         ("followup", "Follow-ups", "Requests that need the output of the previous step"),
         ("refuse", "Refuse", "Not a terminal task, or too vague to act on")],
        [(1, "Look up", "Files, or refusing what isn't a terminal task"),
         (2, "Processes and changes", "Ports and processes, deleting and stopping"),
         (3, "Follow-ups", "Using the previous step's output")],
        shell_tasks()))


if __name__ == "__main__":
    main()
