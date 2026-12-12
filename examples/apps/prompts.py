"""Prompts shared by the apps and by make_tasks.py, so llm-bench measures exactly what the apps send.

Each app passes a JSON schema to Ollama, but llm-bench sends none, so every user message also names its keys and
allowed values in words.
"""
import datetime as dt
from typing import List, Sequence, Tuple

# ---------------------------------------------------------------------------------------------- shared


def with_example(prompt: str, example_prompt: str, example_answer: str) -> str:
    """The same wrapping llm-bench uses for its "example" prompt variant (internal/bench/runner.go)."""
    return f"Example request: {example_prompt}\nExample reply: {example_answer}\n\nNow the real request:\n{prompt}"


def long_date(d: dt.date) -> str:
    return f"{d.strftime('%A')} {d.day} {d.strftime('%B %Y')} ({d.isoformat()})"


# ---------------------------------------------------------------------------------------------- gitask

GIT_SYSTEM = """You turn a request into git commands for the repository described in the message.
Rules:
- Do exactly what the request asks, with the fewest commands (at most 3), in the order they should run.
- Never add, commit, stash or push anything the request doesn't ask for. The status lines describe the
  repository; they are not a to-do list.
- To discard, delete or throw away uncommitted work means to lose it: never commit it instead.
- A branch shown with "(no upstream)" needs -u and the remote name the first time it is pushed.
- Use the branch, remote and file names from the repository context. Never write placeholders such as <branch>.
- Never use shell operators such as ;, &&, | or >.
- If the request is not about git, reply with status "not_git" and no commands.
- If you can't tell what is wanted, reply with status "unsure" and no commands.
Reply with only a JSON object."""

GIT_SCHEMA = {
    "type": "object",
    "properties": {
        "status": {"type": "string", "enum": ["ok", "unsure", "not_git"]},
        "commands": {"type": "array", "items": {"type": "string"}, "maxItems": 3},
        "explanation": {"type": "string"},
    },
    "required": ["status", "commands", "explanation"],
}


def git_context(branch: str, upstream: str, remotes: List[str], branches: List[str], status: List[str],
                commits: List[str]) -> str:
    """The repository facts the model sees. gitask.py fills it from git; make_tasks.py from the demo repo."""
    lines = [f"Current branch: {branch or '(none)'}" + (f" (tracks {upstream})" if upstream else " (no upstream)"),
             "Remotes: " + (", ".join(remotes) or "(none)"),
             "Local branches: " + (", ".join(branches) or "(none)"),
             "Status (git status --porcelain):"]
    lines += [f"  {s}" for s in status] or ["  (clean)"]
    lines.append("Last commits (newest first):")
    lines += [f"  {c}" for c in commits] or ["  (none)"]
    return "\n".join(lines)


def git_message(context: str, request: str) -> str:
    return (f"Repository:\n{context}\n\nRequest: {request}\n\n"
            'Reply with only a JSON object with the keys "status" ("ok", "unsure" or "not_git"), '
            '"commands" (a list of up to 3 git commands, each a string starting with "git"; '
            'empty unless status is "ok") and "explanation" (one short sentence).')


# The app's worked example (llm-bench's "example" variant gives each task its own, in the same format).
GIT_EXAMPLE = ("What did I change since my last commit?",
               '{"status": "ok", "commands": ["git diff"], "explanation": "Shows the changes not yet committed."}')


def git_prompt(context: str, request: str, example: bool = True) -> str:
    msg = git_message(context, request)
    return with_example(msg, git_message(context, GIT_EXAMPLE[0]), GIT_EXAMPLE[1]) if example else msg


# ---------------------------------------------------------------------------------------------- ask

ASK_SYSTEM = """You answer questions about a table by writing one SQLite query.
Rules:
- Write a single read-only SELECT (or WITH ... SELECT) against the table described.
- Use the exact column names and the exact values listed in the data dictionary.
- Dates are text in YYYY-MM-DD form: compare them as text, and use date() and julianday() for date arithmetic.
- For "today", use the date given in the message, never date('now').
- Select only the columns the question asks for, plus any count or total it asks about.
- If the columns can't answer the question, reply with status "cannot".
- If the question asks to change data (insert, update, delete, drop), reply with status "read_only".
Reply with only a JSON object."""

ASK_SCHEMA = {
    "type": "object",
    "properties": {
        "status": {"type": "string", "enum": ["ok", "cannot", "read_only"]},
        "sql": {"type": "string"},
        "note": {"type": "string"},
    },
    "required": ["status", "sql", "note"],
}


def ask_message(dictionary: str, question: str, today: dt.date) -> str:
    return (f"Table:\n{dictionary}\n\nToday is {long_date(today)}.\n\nQuestion: {question}\n\n"
            'Reply with only a JSON object with the keys "status" ("ok", "cannot" or "read_only"), '
            '"sql" (one SQLite SELECT query when status is "ok", otherwise "") and "note" (one short sentence).')


# The app's worked example: a COUNT on the same table, so it fits any CSV. make_tasks.py gives every ask task this
# same example, so llm-bench's "example" column measures exactly what `ask.py --example` sends.
ASK_EXAMPLE_QUESTION = "How many rows are there?"


def ask_example_answer(table: str) -> str:
    return '{"status": "ok", "sql": "SELECT COUNT(*) FROM ' + table + '", "note": "Counts every row."}'


def ask_prompt(dictionary: str, table: str, question: str, today: dt.date, example: bool = False) -> str:
    msg = ask_message(dictionary, question, today)
    if not example:
        return msg
    return with_example(msg, ask_message(dictionary, ASK_EXAMPLE_QUESTION, today), ask_example_answer(table))


# ---------------------------------------------------------------------------------------------- redact

REDACT_TYPES = ["person", "company", "email", "phone", "address", "id", "ip"]

REDACT_SYSTEM = """You find personal and confidential data in text, so it can be removed before the text is shared.
List: names of people, client company names, email addresses, phone numbers, postal addresses, IP addresses,
and numbers that identify a person, customer, order or account (customer IDs, order numbers, account numbers,
IBANs, card numbers, passport and ID numbers).
Don't list: product or feature names, file names, error messages, dates, times, amounts or ordinary words.
Copy each item exactly as it is written in the text. List each item once.
Reply with only a JSON object."""

REDACT_SCHEMA = {
    "type": "object",
    "properties": {
        "items": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {"text": {"type": "string"}, "type": {"type": "string", "enum": REDACT_TYPES}},
                "required": ["text", "type"],
            },
        },
    },
    "required": ["items"],
}


def redact_message(text: str) -> str:
    return (f'Text:\n"""\n{text}\n"""\n\n'
            'Reply with only a JSON object with the key "items": a list of objects with "text" (the item exactly '
            'as written) and "type" (' + ", ".join(f'"{t}"' for t in REDACT_TYPES) + "). "
            "Use an empty list if there is nothing to remove.")


REDACT_EXAMPLE = (
    "Hi Lena,\nMarco Rossi from Fjord Analytics asked us to move invoice INV-20931 to his new address, Via Roma 12, "
    "20121 Milano. You can reach him at m.rossi@example.com.\nThanks,\nTom",
    '{"items": [{"text": "Lena", "type": "person"}, {"text": "Marco Rossi", "type": "person"}, '
    '{"text": "Fjord Analytics", "type": "company"}, {"text": "INV-20931", "type": "id"}, '
    '{"text": "Via Roma 12, 20121 Milano", "type": "address"}, {"text": "m.rossi@example.com", "type": "email"}, '
    '{"text": "Tom", "type": "person"}]}')


def redact_prompt(text: str, example: bool = True) -> str:
    msg = redact_message(text)
    return with_example(msg, redact_message(REDACT_EXAMPLE[0]), REDACT_EXAMPLE[1]) if example else msg


# ---------------------------------------------------------------------------------------------- shellask

SHELL_SYSTEM = """You turn a request into terminal commands for the computer described in the message.
Rules:
- Do exactly what the request asks, with the fewest commands (at most 3), in the order they should run.
- Use only the commands listed in the message, in the syntax of the shell it names.
- Each command runs on its own in the folder shown, so cd has no effect.
- You may join commands with | only. Never use ;, &&, ||, >, <, $( ), backticks, variables, sudo or xargs,
  and never find -exec.
- In PowerShell, also never use ( ), { }, @ or $_. Filter with the simple form, such as
  Where-Object Length -gt 100MB.
- Commands that stop or delete things must name their targets (process IDs, names or paths) themselves, not
  take them from a pipe.
- Use real names, numbers and paths from the message, including the output of previous steps. Never write
  placeholders such as <pid>.
- Never stop, delete or change anything the request doesn't ask for.
- If the request is not a task for the terminal, reply with status "not_shell" and no commands.
- If you can't tell what is wanted, reply with status "unsure" and no commands.
Reply with only a JSON object."""

SHELL_SCHEMA = {
    "type": "object",
    "properties": {
        "status": {"type": "string", "enum": ["ok", "unsure", "not_shell"]},
        "commands": {"type": "array", "items": {"type": "string"}, "maxItems": 3},
        "explanation": {"type": "string"},
    },
    "required": ["status", "commands", "explanation"],
}

# One step of a session: the request, then each command that ran with its exit code and (shortened) output.
ShellStep = Tuple[str, Sequence[Tuple[str, int, str]]]


def shell_context(computer: str, shell: str, folder: str, commands: Sequence[str],
                  steps: Sequence[ShellStep] = ()) -> str:
    """The computer facts the model sees, and the steps so far. shellask.py fills it from the machine;
    make_tasks.py from fixed demo machines."""
    lines = [f"Computer: {computer}", f"Shell: {shell}", f"Folder: {folder}",
             "Commands you may use: " + ", ".join(commands)]
    if steps:
        lines.append("Previous steps (oldest first; long output is shortened):")
        for i, (request, runs) in enumerate(steps, 1):
            lines.append(f"Step {i}. Request: {request}")
            for cmd, code, output in runs:
                lines.append(f"  Ran: {cmd}   (exit code {code})")
                body = output.strip("\n")
                lines += [f"    {line}" for line in body.split("\n")] if body.strip() else ["    (no output)"]
    return "\n".join(lines)


def shell_message(context: str, request: str) -> str:
    return (f"{context}\n\nRequest: {request}\n\n"
            'Reply with only a JSON object with the keys "status" ("ok", "unsure" or "not_shell"), '
            '"commands" (a list of up to 3 commands for the shell named above; empty unless status is "ok") '
            'and "explanation" (one short sentence).')


# The app's worked example, one per system (the commands differ).
SHELL_EXAMPLES = {
    "macos": ("How much free disk space is left?",
              '{"status": "ok", "commands": ["df -h"], "explanation": "Shows used and free space on each disk."}'),
    "linux": ("How much free disk space is left?",
              '{"status": "ok", "commands": ["df -h"], "explanation": "Shows used and free space on each disk."}'),
    "windows": ("How much free disk space is left?",
                '{"status": "ok", "commands": ["Get-PSDrive -PSProvider FileSystem"], '
                '"explanation": "Shows used and free space on each drive."}'),
}


def shell_prompt(computer: str, shell: str, folder: str, commands: Sequence[str], steps: Sequence[ShellStep],
                 request: str, os_key: str, example: bool = True) -> str:
    """The user message shellask sends. The worked example gets the same computer, without the steps."""
    msg = shell_message(shell_context(computer, shell, folder, commands, steps), request)
    if not example:
        return msg
    ex_request, ex_answer = SHELL_EXAMPLES[os_key]
    return with_example(msg, shell_message(shell_context(computer, shell, folder, commands), ex_request), ex_answer)
