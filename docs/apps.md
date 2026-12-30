# Apps (v2 flow)

An **app** is a bench made for something you are building: the bench profile plus its description. Home shows one
card per app with four steps — Describe, Bench, Run, Results — and a button for the next one. Every step stays
clickable, so results lead back to the description and the bench.

## Describe and make the bench

`#apps/new` (or **New app** on Home) asks for a name and what the app should do, with optional real inputs, reply
format, system prompt and size (default 5 levels × 4 categories × 2 tasks = 40). Today the bench is made with
**Copy prompt**: `POST /api/apps/prompt` fills the bench prompt in from the description; paste it into any assistant
and paste the reply back. The reply is checked as you paste (`POST /api/profiles` with `dry_run: true`, which creates
nothing) and saved with the app's provenance (`app.source`, `via: "copy-prompt"`).

The builder model chosen under **Bench generation** is stored with the app (`app.generation.builder`) and can be
checked with **Test** (`POST /api/providers/test`). Writing the bench with it directly is the next milestone.

App information lives in the profile's `meta.json` under `app` and does not change the bench's version
(fingerprint): only the tasks and system prompt do.

## Test a tool

A tool such as Redact in [Private AI Tools](https://github.com/MoniruzzamanMoni/private-ai-tools) can hand over its own
test questions. Its **Test models** button copies one text; **Test a tool** on Home (`#tools/paste`) reads it, ticks the
local Ollama models that weren't tested yet, and starts a run with the tool's own prompt, reply format and token limit,
thinking off and temperature 0.

- The text is a normal bundle with `tool` set: `app`, `version`, `reply_schema` and `max_tokens`. `profile.id` names the
  bench, and task ids start with that id and a dot. Pasting a newer version replaces those tasks and keeps the ones you added.
- `POST /api/tools/bench` (`{"text", "dry_run"}`) takes the text.
- `GET /api/tools/{id}/ranking` is what the tool asks for afterwards: the latest result of each local model on the bench as
  it is now. **Save results** and **Copy results**, on the bench's Results page, give the same answer as JSON, for the tool on another computer.
- `reply_schema` is sent to Ollama as `format`. Other providers ignore it.
- A `contains` check can also list `excludes`: strings the reply must not contain.

## Claude

- **Claude API** (`anthropic`): set `ANTHROPIC_API_KEY`. Uses the native Messages API. It is billed separately from a
  Claude Pro or Max plan. Usable as a builder and as a model to benchmark.
- **Your local Claude Code login** (`claude-code`): off by default; turn it on in More. It runs your own installed
  `claude -p` in an empty temporary folder and reads its JSON result, so llm-bench never handles the login. It is
  for writing and checking benches only; runs refuse it, because Claude Code adds its own instructions to every call.
  Anthropic does not allow third-party products to offer claude.ai login unless approved, which is why this stays an
  opt-in local setting.

## Models across apps

`#across` reads every finished run (`GET /api/across`): per model configuration and app, the latest run on the
bench's current version, or else the latest on an older version (shown faded). It shows a model × app heatmap, an
overall table with coverage, speed against pass rate, and a page per model. **Only apps every model ran** (on by
default) averages over the shared apps; when there are none, models that ran more apps rank first. **Best setting per
model** (on by default) keeps each model's best thinking and prompt setting per app.
