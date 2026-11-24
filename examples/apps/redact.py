#!/usr/bin/env python3
"""redact: clean text before you paste it into a cloud AI, and put the real values back afterwards.

    python3 redact.py demo/escalation.txt          # or no file: reads the clipboard
    python3 redact.py --restore demo/cloud-reply.txt

The model lists the personal and confidential data. Code keeps only items that appear word for word in the text,
adds what a regex safety net finds (emails, phone numbers, IPs, IBANs, card numbers), swaps each value for a
placeholder such as [PERSON_1], and copies the result to the clipboard. The mapping stays on this machine
(~/.redact/last.json, readable only by you), so --restore can put the real values back into the cloud's answer.
"""
import argparse
import datetime as dt
import json
import os
import re
import subprocess
import sys
from typing import Dict, List, NamedTuple, Optional, Tuple

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from local_llm import LLMError, ask_json  # noqa: E402
from prompts import REDACT_SCHEMA, REDACT_SYSTEM, REDACT_TYPES, redact_prompt  # noqa: E402

DEFAULT_MODEL = os.environ.get("REDACT_MODEL", "granite4.2:3b")
DEFAULT_MAP = os.path.join(os.path.expanduser("~"), ".redact", "last.json")

LABEL = {"person": "PERSON", "company": "COMPANY", "email": "EMAIL", "phone": "PHONE", "address": "ADDRESS",
         "id": "ID", "ip": "IP"}
PLURAL = {"person": ("person", "people"), "company": ("company", "companies"), "email": ("email", "emails"),
          "phone": ("phone", "phones"), "address": ("address", "addresses"), "id": ("ID", "IDs"),
          "ip": ("IP", "IPs")}

EMAIL_RE = re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}")
IBAN_RE = re.compile(r"\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,3})?\b")
IPV4_RE = re.compile(r"(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?![\d.])")
PHONE_RE = re.compile(r"(?<![\w+])(?:\+\d{1,3}[ .-]?)?(?:\(\d{2,4}\)[ .-]?)?\d{2,5}(?:[ .-]\d{2,5}){1,4}(?![\w])")
CARD_RE = re.compile(r"(?<!\d)(?:\d[ -]?){12,18}\d(?!\d)")
PLACEHOLDER_RE = re.compile(r"\[?\b(" + "|".join(LABEL.values()) + r")_(\d+)\b\]?")


class Entry(NamedTuple):
    value: str
    type: str
    source: str  # "model" or "regex"


# ---------------------------------------------------------------------------------------------- finding


def iban_ok(s: str) -> bool:
    c = s.replace(" ", "")
    if not 15 <= len(c) <= 34:
        return False
    digits = "".join(str(int(ch, 36)) for ch in c[4:] + c[:4])
    return int(digits) % 97 == 1


def luhn_ok(digits: str) -> bool:
    total = 0
    for i, d in enumerate(reversed(digits)):
        n = int(d) * (2 if i % 2 else 1)
        total += n - 9 if n > 9 else n
    return total % 10 == 0


def phone_ok(s: str) -> bool:
    digits = re.sub(r"\D", "", s)
    if not 9 <= len(digits) <= 15:
        return False
    return s.startswith("+") or s.startswith("(") or s.startswith("0")


def regex_finds(text: str) -> List[Tuple[int, int, str, str]]:
    """(start, end, value, type) found by patterns, in priority order."""
    out = []
    for m in EMAIL_RE.finditer(text):
        out.append((m.start(), m.end(), m.group(), "email"))
    for m in IBAN_RE.finditer(text):
        if iban_ok(m.group()):
            out.append((m.start(), m.end(), m.group(), "id"))
    for m in IPV4_RE.finditer(text):
        if all(int(p) <= 255 for p in m.group().split(".")):
            out.append((m.start(), m.end(), m.group(), "ip"))
    for m in PHONE_RE.finditer(text):
        if phone_ok(m.group()):
            out.append((m.start(), m.end(), m.group(), "phone"))
    for m in CARD_RE.finditer(text):
        digits = re.sub(r"\D", "", m.group())
        if 13 <= len(digits) <= 19 and luhn_ok(digits):
            out.append((m.start(), m.end(), m.group(), "id"))
    return out


def spans(text: str, value: str) -> List[Tuple[int, int]]:
    out, i = [], text.find(value)
    while i >= 0:
        out.append((i, i + len(value)))
        i = text.find(value, i + 1)
    return out


def collect(text: str, model_items: List[dict]) -> Tuple[List[Entry], List[str]]:
    """Entries to replace, and the model's items that were dropped because they aren't in the text."""
    entries: List[Entry] = []
    dropped: List[str] = []
    seen = set()
    claimed: List[Tuple[int, int]] = []
    for it in model_items:
        value = str(it.get("text", "")).strip()
        typ = it.get("type") if it.get("type") in LABEL else "id"
        if not value:
            continue
        if value not in text:
            dropped.append(value)
            continue
        if value in seen:
            continue
        seen.add(value)
        entries.append(Entry(value, typ, "model"))
        claimed += spans(text, value)
    for start, end, value, typ in regex_finds(text):
        if value in seen or any(start < e and s < end for s, e in claimed):
            continue
        seen.add(value)
        entries.append(Entry(value, typ, "regex"))
        claimed.append((start, end))
    return entries, dropped


def build_mapping(text: str, entries: List[Entry]) -> Tuple[Dict[str, str], Dict[str, str]]:
    """(value -> placeholder, including short names; placeholder -> original value)."""
    ordered = sorted(entries, key=lambda e: text.find(e.value))
    counters: Dict[str, int] = {}
    to_ph: Dict[str, str] = {}
    from_ph: Dict[str, str] = {}
    for e in ordered:
        counters[e.type] = counters.get(e.type, 0) + 1
        ph = f"[{LABEL[e.type]}_{counters[e.type]}]"
        to_ph[e.value] = ph
        from_ph[ph] = e.value
    # short names: "Priya" gets the placeholder of "Priya Nair" when it appears on its own
    alias_owner: Dict[str, Optional[str]] = {}
    for e in ordered:
        if e.type != "person":
            continue
        words = [w.strip(".,") for w in e.value.split()]
        if len(words) < 2:
            continue
        for w in {words[0], words[-1]}:
            if len(w) < 2 or not w[0].isupper() or not w.isalpha() or w in to_ph:
                continue
            if not re.search(r"(?<!\w)" + re.escape(w) + r"(?!\w)", text):
                continue
            owner = to_ph[e.value]
            alias_owner[w] = owner if alias_owner.get(w, owner) == owner else None  # None: two people share it
    for w, owner in alias_owner.items():
        if owner:
            to_ph[w] = owner
    return to_ph, from_ph


def replace_all(text: str, to_ph: Dict[str, str]) -> str:
    """One pass, longest values first, at word boundaries, so a placeholder is never replaced again."""
    if not to_ph:
        return text
    parts = []
    for v in sorted(to_ph, key=len, reverse=True):
        p = re.escape(v)
        if re.match(r"\w", v):
            p = r"(?<!\w)" + p
        if re.search(r"\w$", v):
            p += r"(?!\w)"
        parts.append(p)
    return re.sub("|".join(parts), lambda m: to_ph[m.group(0)], text)


def redact(text: str, model_items: List[dict]) -> Tuple[str, Dict[str, str], List[Entry], List[str]]:
    entries, dropped = collect(text, model_items)
    to_ph, from_ph = build_mapping(text, entries)
    return replace_all(text, to_ph), from_ph, entries, dropped


def restore(text: str, from_ph: Dict[str, str]) -> Tuple[str, int, List[str]]:
    """Put real values back. Accepts placeholders with or without brackets."""
    used, unknown = [0], []

    def sub(m: "re.Match") -> str:
        ph = f"[{m.group(1)}_{m.group(2)}]"
        if ph in from_ph:
            used[0] += 1
            return from_ph[ph]
        unknown.append(m.group(0))
        return m.group(0)

    return PLACEHOLDER_RE.sub(sub, text), used[0], unknown


def summary(entries: List[Entry]) -> str:
    counts = {t: sum(1 for e in entries if e.type == t) for t in REDACT_TYPES}
    parts = [f"{n} {PLURAL[t][0 if n == 1 else 1]}" for t, n in counts.items() if n]
    return f"Replaced {len(entries)} item{'s' if len(entries) != 1 else ''}" + (": " + ", ".join(parts) if parts else "")


# ---------------------------------------------------------------------------------------------- io

UTF8_ENV = dict(os.environ, LANG="en_US.UTF-8", LC_ALL="en_US.UTF-8")
USE_COLOR = sys.stdout.isatty() and "NO_COLOR" not in os.environ


def paint(text: str, code: str) -> str:
    return f"\033[{code}m{text}\033[0m" if USE_COLOR else text


def read_input(path: Optional[str]) -> str:
    if path:
        with open(path, encoding="utf-8") as f:
            return f.read()
    return subprocess.run(["pbpaste"], capture_output=True, text=True, env=UTF8_ENV).stdout


def copy(text: str) -> None:
    subprocess.run(["pbcopy"], input=text, text=True, env=UTF8_ENV, check=True)


def save_mapping(path: str, from_ph: Dict[str, str]) -> None:
    os.makedirs(os.path.dirname(path), mode=0o700, exist_ok=True)
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        json.dump({"created": dt.datetime.now().isoformat(timespec="seconds"), "placeholders": from_ph}, f,
                  ensure_ascii=False, indent=1)


def load_mapping(path: str) -> Dict[str, str]:
    with open(path, encoding="utf-8") as f:
        return json.load(f)["placeholders"]


def highlight(text: str) -> str:
    return PLACEHOLDER_RE.sub(lambda m: paint(m.group(0), "1;36"), text)


def main(argv: Optional[List[str]] = None) -> int:
    ap = argparse.ArgumentParser(description="Clean text before you paste it into a cloud AI; restore it after.")
    ap.add_argument("file", nargs="?", help="text file (default: the clipboard)")
    ap.add_argument("--restore", action="store_true", help="put the real values back into the text")
    ap.add_argument("--model", default=DEFAULT_MODEL, help=f"Ollama model (default {DEFAULT_MODEL})")
    ap.add_argument("--map", default=DEFAULT_MAP, help="where the mapping is kept (default ~/.redact/last.json)")
    ap.add_argument("--no-copy", action="store_true", help="don't write the result to the clipboard")
    ap.add_argument("--no-example", action="store_true", help="send the text without the worked example")
    a = ap.parse_args(argv)

    text = read_input(a.file)
    if not text.strip():
        print("redact: nothing to read" + ("" if a.file else " (the clipboard is empty)"), file=sys.stderr)
        return 2

    if a.restore:
        try:
            from_ph = load_mapping(a.map)
        except FileNotFoundError:
            print(f"redact: no mapping at {a.map}; redact something first", file=sys.stderr)
            return 2
        out, used, unknown = restore(text, from_ph)
        print(out.rstrip("\n"))
        print()
        print(f"Restored {used} placeholder{'s' if used != 1 else ''}.")
        if unknown:
            print(paint("Unknown placeholders left as they are: " + ", ".join(sorted(set(unknown))), "33"))
        if not a.no_copy:
            copy(out)
            print("Copied to the clipboard.")
        return 0

    try:
        reply, secs = ask_json(a.model, REDACT_SYSTEM, redact_prompt(text, not a.no_example), REDACT_SCHEMA)
    except LLMError as e:
        print(f"redact: {e}", file=sys.stderr)
        return 2
    items = reply.get("items") if isinstance(reply.get("items"), list) else []
    out, from_ph, entries, dropped = redact(text, [i for i in items if isinstance(i, dict)])
    save_mapping(a.map, from_ph)

    print()
    print(highlight(out.rstrip("\n")))
    print()
    found_by_regex = sum(1 for e in entries if e.source == "regex")
    extra = f" ({found_by_regex} by the regex safety net)" if found_by_regex else ""
    print(summary(entries) + extra + " " + paint(f"({a.model}, {secs:.1f} s)", "2"))
    if dropped:
        print(paint("Ignored, not in the text: " + ", ".join(repr(d) for d in dropped), "2"))
    if not a.no_copy:
        copy(out)
        print("Copied to the clipboard. Check the highlighted text before you paste it.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
