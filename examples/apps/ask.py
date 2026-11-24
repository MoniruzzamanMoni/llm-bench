#!/usr/bin/env python3
"""ask: ask a CSV file a question in plain English.

    python3 ask.py demo/tickets.csv "which component has the most open bugs?"

The model writes one SQLite SELECT. Code loads the CSV into an in-memory database (the file is only read), allows
only one read-only SELECT, stops it after 2 seconds, and prints the SQL above the result so anyone can check it.
"""
import argparse
import csv
import datetime as dt
import os
import re
import sqlite3
import sys
import time
from typing import Any, List, NamedTuple, Optional, Sequence, Tuple

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from local_llm import LLMError, ask_json  # noqa: E402
from prompts import ASK_SCHEMA, ASK_SYSTEM, ask_prompt  # noqa: E402

DEFAULT_MODEL = os.environ.get("ASK_MODEL", "qwen2.5-coder:3b")
MAX_ROWS = 20
TIME_LIMIT = 2.0
LIST_UP_TO = 12  # columns with this many distinct values or fewer list them all

DATE_RE = re.compile(r"^\d{4}-\d{2}-\d{2}$")
INT_RE = re.compile(r"^-?\d+$")
REAL_RE = re.compile(r"^-?\d+\.\d+$")


class Table(NamedTuple):
    name: str
    columns: List[Tuple[str, str]]  # (name, INTEGER | REAL | DATE | TEXT)
    rows: List[Tuple[Any, ...]]
    path: str


class Refused(Exception):
    """SQL that ask will not run."""


# ---------------------------------------------------------------------------------------------- loading


def sql_name(s: str) -> str:
    out = re.sub(r"[^0-9a-zA-Z_]+", "_", s.strip()).strip("_").lower() or "col"
    return "_" + out if out[0].isdigit() else out


def infer_type(values: Sequence[str]) -> str:
    vals = [v for v in values if v != ""]
    if not vals:
        return "TEXT"
    if all(INT_RE.match(v) for v in vals):
        return "INTEGER"
    if all(INT_RE.match(v) or REAL_RE.match(v) for v in vals):
        return "REAL"
    if all(DATE_RE.match(v) for v in vals):
        return "DATE"
    return "TEXT"


def load_csv(path: str) -> Table:
    with open(path, newline="", encoding="utf-8-sig") as f:
        reader = csv.reader(f)
        header = next(reader)
        raw = [r for r in reader if any(c.strip() for c in r)]
    names = [sql_name(h) for h in header]
    types = [infer_type([r[i].strip() if i < len(r) else "" for r in raw]) for i in range(len(names))]

    def convert(v: str, t: str) -> Any:
        v = v.strip()
        if v == "":
            return None
        if t == "INTEGER":
            return int(v)
        if t == "REAL":
            return float(v)
        return v

    rows = [tuple(convert(r[i] if i < len(r) else "", types[i]) for i in range(len(names))) for r in raw]
    table = sql_name(os.path.splitext(os.path.basename(path))[0])
    return Table(table, list(zip(names, types)), rows, path)


def describe(t: Table) -> str:
    """The data dictionary the model sees: columns, types, and the exact values of short lists."""
    lines = [f'"{t.name}", {len(t.rows)} rows. Columns:']
    for i, (name, typ) in enumerate(t.columns):
        vals = [r[i] for r in t.rows if r[i] is not None]
        nulls = len(t.rows) - len(vals)
        distinct = sorted(set(vals))
        if typ == "DATE":
            desc = f"date as TEXT (YYYY-MM-DD), from {distinct[0]} to {distinct[-1]}" if distinct else "date as TEXT"
        elif typ in ("INTEGER", "REAL") and len(distinct) <= LIST_UP_TO:
            desc = f"{typ}, one of " + ", ".join(str(v) for v in distinct)
        elif typ in ("INTEGER", "REAL"):
            desc = f"{typ}, from {distinct[0]} to {distinct[-1]}"
        elif len(distinct) <= LIST_UP_TO:
            desc = "TEXT, one of " + ", ".join(f'"{v}"' for v in distinct)
        else:
            desc = "TEXT, e.g. " + ", ".join(f'"{v}"' for v in vals[:3])
        if nulls:
            desc += f"; NULL in {nulls} rows"
        lines.append(f"- {name}: {desc}")
    return "\n".join(lines)


# ---------------------------------------------------------------------------------------------- running

SQLITE_READ, SQLITE_SELECT, SQLITE_FUNCTION, SQLITE_RECURSIVE = 20, 21, 31, 33


def _only_reads(action: int, *_: Any) -> int:
    ok = action in (SQLITE_READ, SQLITE_SELECT, SQLITE_FUNCTION, SQLITE_RECURSIVE)
    return sqlite3.SQLITE_OK if ok else sqlite3.SQLITE_DENY


def connect(t: Table) -> sqlite3.Connection:
    """An in-memory copy of the table that refuses anything but reading."""
    conn = sqlite3.connect(":memory:")
    cols = ", ".join(f'"{n}" {"TEXT" if typ == "DATE" else typ}' for n, typ in t.columns)
    conn.execute(f'CREATE TABLE "{t.name}" ({cols})')
    conn.executemany(f'INSERT INTO "{t.name}" VALUES ({", ".join("?" for _ in t.columns)})', t.rows)
    conn.commit()
    conn.execute("PRAGMA query_only = ON")
    conn.set_authorizer(_only_reads)
    return conn


def check_sql(sql: str) -> str:
    s = sql.strip().rstrip(";").strip()
    if not re.match(r"(?is)^(select|with)\b", s):
        first = s.split()[0].upper() if s.split() else "nothing"
        raise Refused(f"only a SELECT runs (the model wrote {first})")
    return s


def run_query(conn: sqlite3.Connection, sql: str, limit: float = TIME_LIMIT) -> Tuple[List[str], List[tuple]]:
    s = check_sql(sql)
    deadline = time.time() + limit
    conn.set_progress_handler(lambda: 1 if time.time() > deadline else 0, 10000)
    try:
        cur = conn.execute(s)
        rows = cur.fetchall()
    except sqlite3.Warning:  # Python 3.9: more than one statement
        raise Refused("only one statement runs") from None
    except sqlite3.DatabaseError as e:
        if "one statement" in str(e):  # newer Pythons raise ProgrammingError instead
            raise Refused("only one statement runs") from None
        if "not authorized" in str(e):
            raise Refused("only reading is allowed") from None
        if "interrupted" in str(e):
            raise Refused(f"the query ran longer than {limit:g} s") from None
        raise
    finally:
        conn.set_progress_handler(None, 0)
    return [d[0] for d in cur.description or []], rows


# ---------------------------------------------------------------------------------------------- terminal

USE_COLOR = sys.stdout.isatty() and "NO_COLOR" not in os.environ


def paint(text: str, code: str) -> str:
    return f"\033[{code}m{text}\033[0m" if USE_COLOR else text


def cell(v: Any) -> str:
    if v is None:
        return ""
    if isinstance(v, float):
        return f"{v:.2f}".rstrip("0").rstrip(".")
    s = str(v)
    return s if len(s) <= 40 else s[:39] + "…"


def print_table(cols: List[str], rows: List[tuple]) -> None:
    shown = [[cell(v) for v in r] for r in rows[:MAX_ROWS]]
    widths = [max([len(c)] + [len(r[i]) for r in shown]) for i, c in enumerate(cols)]
    print("  " + " | ".join(paint(c.ljust(w), "1") for c, w in zip(cols, widths)))
    print("  " + "-+-".join("-" * w for w in widths))
    for r in shown:
        print("  " + " | ".join(v.ljust(w) for v, w in zip(r, widths)))


def main(argv: Optional[List[str]] = None) -> int:
    ap = argparse.ArgumentParser(description="Ask a CSV file a question in plain English.")
    ap.add_argument("csv", help="the CSV file (it is only read)")
    ap.add_argument("question", nargs="+")
    ap.add_argument("--model", default=DEFAULT_MODEL, help=f"Ollama model (default {DEFAULT_MODEL})")
    ap.add_argument("--today", type=dt.date.fromisoformat, default=dt.date.today(), help="YYYY-MM-DD (default today)")
    ap.add_argument("--example", action="store_true", help="add a worked example to the prompt")
    a = ap.parse_args(argv)
    question = " ".join(a.question)

    table = load_csv(a.csv)
    prompt = ask_prompt(describe(table), table.name, question, a.today, a.example)
    try:
        reply, secs = ask_json(a.model, ASK_SYSTEM, prompt, ASK_SCHEMA)
    except LLMError as e:
        print(f"ask: {e}", file=sys.stderr)
        return 2
    status, sql, note = reply.get("status"), str(reply.get("sql", "")).strip(), str(reply.get("note", "")).strip()
    timing = paint(f"({a.model}, {secs:.1f} s)", "2")
    fname = os.path.basename(a.csv)
    if status == "read_only":
        print(f"Refused: read-only. Only one SELECT runs, on an in-memory copy; {fname} is unchanged. {timing}")
        return 1
    if status == "cannot" or not sql:
        print(f"Can't answer that from this table." + (f" {note}" if note else "") + f" {timing}")
        print("Columns: " + ", ".join(n for n, _ in table.columns))
        return 1

    print()
    print("  " + paint(" ".join(sql.split()), "36"))
    print()
    conn = connect(table)
    try:
        cols, rows = run_query(conn, sql)
    except Refused as e:
        print(f"Refused: read-only, {e}. {fname} is unchanged. {timing}")
        return 1
    except sqlite3.Error as e:
        print(f"The query failed: {e} {timing}")
        return 1
    print_table(cols, rows)
    more = f", showing {MAX_ROWS}" if len(rows) > MAX_ROWS else ""
    print(paint(f"  ({len(rows)} row{'s' if len(rows) != 1 else ''}{more})", "2") + " " + timing)
    return 0


if __name__ == "__main__":
    sys.exit(main())
