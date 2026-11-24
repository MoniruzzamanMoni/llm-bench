"""A tiny Ollama client for the example apps: standard library only, Python 3.9+.

Named local_llm.py (not ollama.py) so it can't shadow the `ollama` package.
"""
import json
import os
import time
import urllib.error
import urllib.request
from typing import Any, Optional, Tuple

BASE_URL = os.environ.get("OLLAMA_BASE_URL", "http://localhost:11434").rstrip("/")


class LLMError(Exception):
    """Ollama could not be reached, or returned an error."""


def chat(model: str, system: str, user: str, schema: Optional[dict] = None, think: Optional[bool] = False,
         timeout: float = 120) -> Tuple[str, float]:
    """Send one chat turn and return (reply text, seconds).

    schema, when given, goes to Ollama's `format` so the reply must match it.
    think is False by default: Ollama turns thinking on for models that have it, which made warm calls take
    20-100 s instead of 2-5 s (measured on an M4). Models without thinking accept False; None omits the field.
    llm-bench's "-think off" sends the same.
    """
    body: dict = {
        "model": model,
        "messages": [{"role": "system", "content": system}, {"role": "user", "content": user}],
        "stream": False,
        "keep_alive": "1h",
        "options": {"temperature": 0},
    }
    if schema is not None:
        body["format"] = schema
    if think is not None:
        body["think"] = think
    req = urllib.request.Request(BASE_URL + "/api/chat", data=json.dumps(body).encode("utf-8"),
                                 headers={"Content-Type": "application/json"})
    start = time.time()
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            data = json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as e:
        detail = e.read().decode("utf-8", errors="replace")
        raise LLMError(f"Ollama returned {e.code}: {detail}") from None
    except urllib.error.URLError as e:
        raise LLMError(f"can't reach Ollama at {BASE_URL} ({e.reason}). Is it running?") from None
    if data.get("error"):
        raise LLMError(f"Ollama: {data['error']}")
    return data.get("message", {}).get("content", ""), time.time() - start


def parse_json(text: str) -> Any:
    """The JSON object in a reply. Tolerates a ```json fence or text around one object."""
    s = text.strip()
    if s.startswith("```"):
        s = s[3:]
        if s.lower().startswith("json"):
            s = s[4:]
        if s.rstrip().endswith("```"):
            s = s.rstrip()[:-3]
    try:
        return json.loads(s)
    except ValueError:
        pass
    start, end = s.find("{"), s.rfind("}")
    if start >= 0 and end > start:
        return json.loads(s[start:end + 1])
    raise ValueError("no JSON object in the reply")


def ask_json(model: str, system: str, user: str, schema: dict, retries: int = 1) -> Tuple[dict, float]:
    """chat() plus parse_json(), retrying once when the reply isn't a JSON object."""
    total = 0.0
    last = ""
    for _ in range(retries + 1):
        text, secs = chat(model, system, user, schema=schema)
        total += secs
        last = text
        try:
            obj = parse_json(text)
            if isinstance(obj, dict):
                return obj, total
        except ValueError:
            continue
    raise LLMError(f"the model didn't reply with a JSON object: {last[:200]!r}")
