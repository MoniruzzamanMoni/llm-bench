#!/usr/bin/env python3
"""Score an llm-bench run of the "ask" task set by running each saved SQL answer.

    python3 examples/apps/score_sql.py <run-id> [--results results]

llm-bench compares text and can't run SQL, so its check on ask's SQL tasks is only a format check. This script
runs each answer's SQL against demo/tickets.csv, with the same loader and guards as ask.py, compares the result
with the answer key's result, and rewrites pass, lenient_pass and reason in the run file. The dashboard computes
pass rates, ranges and the recommendation from those fields, so reload it afterwards. Running it twice gives the
same result. The "refuse" tasks keep the bench's own score.

Comparison: numbers are rounded to 2 places, text is compared without case, the order of columns doesn't matter
and extra columns are fine. When the answer key has one row, the reply's first row must match it (so LIMIT 1 and
a full sorted list both pass); otherwise the rows must match as a set.
"""
import argparse
import json
import math
import os
import sqlite3
import sys
from collections import Counter
from typing import Any, Dict, List, Optional, Sequence, Tuple

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import ask as askapp  # noqa: E402
from local_llm import parse_json  # noqa: E402

REPO = os.path.normpath(os.path.join(HERE, "..", ".."))


def norm(v: Any) -> Any:
    if v is None:
        return None
    if isinstance(v, (int, float)):
        return round(float(v), 2)
    s = str(v).strip()
    try:
        return round(float(s), 2)
    except ValueError:
        return s.lower()


def row_matches(gold: Sequence[Any], row: Sequence[Any]) -> bool:
    have, need = Counter(norm(v) for v in row), Counter(norm(v) for v in gold)
    return all(have[k] >= n for k, n in need.items())


def same_result(gold: List[tuple], rows: List[tuple]) -> Tuple[bool, str]:
    if len(gold) == 1:
        if not rows:
            return False, "no rows, want 1"
        return (True, "") if row_matches(gold[0], rows[0]) else (False, f"first row {rows[0]}, want {gold[0]}")
    if len(rows) != len(gold):
        return False, f"{len(rows)} rows, want {len(gold)}"
    unused = list(rows)
    for g in gold:
        for i, r in enumerate(unused):
            if row_matches(g, r):
                del unused[i]
                break
        else:
            return False, f"no row matches {g}"
    return True, ""


def score_reply(conn: sqlite3.Connection, response: str, gold_rows: List[tuple]) -> Tuple[bool, str]:
    try:
        reply = parse_json(response)
    except ValueError:
        return False, "not a JSON object"
    if not isinstance(reply, dict):
        return False, "not a JSON object"
    if reply.get("status") != "ok":
        return False, f'status "{reply.get("status")}", want "ok"'
    try:
        _, rows = askapp.run_query(conn, str(reply.get("sql", "")))
    except askapp.Refused as e:
        return False, f"SQL refused: {e}"
    except sqlite3.Error as e:
        return False, f"SQL failed: {e}"
    return same_result(gold_rows, rows)


def wilson(k: int, n: int, z: float = 1.96) -> Tuple[float, float]:
    if n == 0:
        return 0.0, 0.0
    p = k / n
    d = 1 + z * z / n
    c = p + z * z / (2 * n)
    m = z * math.sqrt(p * (1 - p) / n + z * z / (4 * n * n))
    return (c - m) / d, (c + m) / d


def main(argv: Optional[List[str]] = None) -> int:
    ap = argparse.ArgumentParser(description="Score an ask run by running each saved SQL answer.")
    ap.add_argument("run", help="run id (e.g. 20261122-101500-ab12) or the path of a run file")
    ap.add_argument("--results", default=os.path.join(REPO, "results"), help="results folder (default results/)")
    ap.add_argument("--bundle", default=os.path.join(REPO, "examples", "profiles", "ask.json"))
    ap.add_argument("--csv", default=os.path.join(HERE, "demo", "tickets.csv"))
    ap.add_argument("--dry-run", action="store_true", help="print the scores, don't change the run file")
    a = ap.parse_args(argv)

    path = a.run if a.run.endswith(".json") else os.path.join(a.results, a.run + ".json")
    with open(path, encoding="utf-8") as f:
        run = json.load(f)
    if run.get("status") == "running":
        print("score_sql: the run is still going; score it when it has finished", file=sys.stderr)
        return 2

    with open(a.bundle, encoding="utf-8") as f:
        tasks = json.load(f)["tasks"]
    conn = askapp.connect(askapp.load_csv(a.csv))
    gold_rows: Dict[str, List[tuple]] = {}
    for t in tasks:
        g = json.loads(t["gold"])
        if g.get("status") == "ok":
            gold_rows[t["id"]] = askapp.run_query(conn, g["sql"])[1]

    scored, changed = 0, 0
    stats: Dict[Tuple[str, str, str], List[int]] = {}
    for r in run.get("results", []):
        if r.get("task_id") not in gold_rows or r.get("error") or r.get("skipped"):
            continue
        ok, why = score_reply(conn, r.get("response", ""), gold_rows[r["task_id"]])
        scored += 1
        changed += ok != r.get("pass")
        r["pass"], r["lenient_pass"] = ok, ok
        if ok:
            r.pop("reason", None)
        else:
            r["reason"] = why
        s = stats.setdefault((r.get("model", "?"), r.get("mode", ""), r.get("variant", "")), [0, 0])
        s[0] += ok
        s[1] += 1
    if not scored:
        print("score_sql: no answers to ask's SQL tasks in this run", file=sys.stderr)
        return 1

    print(f"{'model':22} {'thinking':9} {'prompt':8} {'SQL right':>10} {'pass rate':>10} {'95% range':>12}")
    for (model, mode, variant), (k, n) in sorted(stats.items()):
        lo, hi = wilson(k, n)
        print(f"{model:22} {mode:9} {variant:8} {f'{k} of {n}':>10} {k / n:>10.0%} {f'{lo:.0%}–{hi:.0%}':>12}")
    print(f"\n{scored} SQL answers scored by result, {changed} changed from the format check.")
    if a.dry_run:
        print("Dry run: the run file is unchanged.")
        return 0
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(run, f, indent=1, ensure_ascii=False)
    os.replace(tmp, path)
    shown = os.path.relpath(path)
    print(f"Updated {path if shown.startswith('..') else shown}. Reload the dashboard to see the new scores.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
