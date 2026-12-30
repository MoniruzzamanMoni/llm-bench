# LLM Strength Radar

*(repo and command: `llm-bench`)*

A standalone app for benchmarking language models on 100 fixed tasks across 10 difficulty levels, with an
interactive dashboard and exportable HTML reports. It runs local models (**Ollama**, **LM Studio**, **llama.cpp**)
and free cloud tiers (**OpenRouter**, **Groq**, **Google AI Studio**, **Cerebras**, **Mistral**, **GitHub Models**, or
any other OpenAI-compatible server).

It is one Go binary with no dependencies: the task set, the dashboard and the chart library are compiled in.

## Quick start

```bash
go build -o llm-bench ./cmd/llm-bench      # Go 1.22+, no go mod download needed
./llm-bench                                # dashboard on http://127.0.0.1:7860
```

Open the dashboard, press **＋** in the dock, pick the levels, where the models run and which models, set thinking
and prompt options, and press **Start**. Progress streams live; results are saved to `results/` after every answer,
so stopping a run (or the app) keeps what is done.

To see the dashboard with real data straight away:

```bash
./llm-bench -results examples/results      # your earlier level 1 and level 6–10 runs, converted
```

**Coming from a tool?** In [Private AI Tools](https://github.com/MoniruzzamanMoni/private-ai-tools), press **Test models**, then
**Test a tool** and **Paste** here. The ranking goes back to the tool's model menu ([how it works](docs/apps.md#test-a-tool)).

## Providers

| Provider | Kind | Key | Default address | Thinking on/off |
|---|---|---|---|---|
| `ollama` | local | – | `http://localhost:11434` (`OLLAMA_BASE_URL`) | yes (`think`) |
| `lmstudio` | local | – | `http://localhost:1234/v1` | no switch: "off" works for models that don't reason; use "model default" otherwise |
| `llamacpp` | local | – | `http://localhost:8080/v1` | `chat_template_kwargs.enable_thinking` (start `llama-server --jinja`) |
| `openrouter` | cloud | `OPENROUTER_API_KEY` | `https://openrouter.ai/api/v1` | yes (`reasoning`) |
| `anthropic` | cloud | `ANTHROPIC_API_KEY` (Claude Console; billed separately from Claude Pro or Max) | `https://api.anthropic.com` (native Messages API) | no switch (model default) |
| `groq` | cloud | `GROQ_API_KEY` | `https://api.groq.com/openai/v1` | `reasoning_effort` (supported values vary by model) |
| `google` | cloud | `GEMINI_API_KEY` | `https://generativelanguage.googleapis.com/v1beta/openai` | `reasoning_effort` (Gemini 2.5 can turn it off; Gemini 3 and 2.5 Pro cannot) |
| `cerebras` | cloud | `CEREBRAS_API_KEY` | `https://api.cerebras.ai/v1` | `reasoning_effort` where supported |
| `mistral` | cloud | `MISTRAL_API_KEY` | `https://api.mistral.ai/v1` | no switch |
| `github` | cloud | `GITHUB_TOKEN` (needs `models:read`) | `https://models.github.ai/inference` | no switch |
| `custom` | any | `OPENAI_COMPAT_API_KEY` | set in the form or `-base-url` | no switch |

Pick the provider in the run form. Keys can be set as environment variables before starting the app or pasted into
the form (used for that run only, never written to disk); the dropdown marks providers whose key is set with ✓. Every
address can be changed with `<NAME>_BASE_URL` (e.g. `LMSTUDIO_BASE_URL`), and the local and custom ones in the form.
If a model is not in the list (or the list cannot be fetched), type its ID under the list. `llm-bench providers` shows
which keys are set.

**Thinking control is checked, not assumed.** Each service accepts different switches, so the app reads what the model
actually does: if "off" was requested and the model still reasoned, the rest of that mode is skipped as "cannot switch
thinking off" instead of being reported as a no-thinking result; if a service rejects "on", it is skipped as
unsupported. "Model default" always works.

**Free tiers** (reported in 2026; they change — the provider's console shows your real limits): Groq about 30
requests/minute with daily limits per model; Google AI Studio roughly 5–15 requests/minute (Pro models are paid since
April 2026); Mistral's free plan may use requests for training; GitHub Models about 15 requests/minute. Each preset
spaces requests accordingly (editable per run), retries rate limits, and stops cleanly at a daily limit so the run can
be resumed the next day.

**Cloudflare Workers AI** works through `custom` with the address
`https://api.cloudflare.com/client/v4/accounts/<account-id>/ai/v1` and an API token in `OPENAI_COMPAT_API_KEY`.

**Speed numbers:** for local servers and most clouds, tokens/s is measured end to end (network and queueing included
for clouds), so compare speeds only within one provider. Groq and Cerebras report their own generation time, which
the app uses when it is plausible.

## OpenRouter

```bash
export OPENROUTER_API_KEY=sk-or-...
./llm-bench
```

Choose **OpenRouter** in the run form; "Free models only" lists models whose prompt and completion prices are both
zero. You can also paste a key into the form instead of setting the variable; it is used for that run only and never
written to disk.

Free-model limits (checked November 2026 — they change): **20 requests a minute**, and **50 a day** on accounts that
have never bought $10 of credits (1,000 a day after a one-time $10 purchase). The app:

- spaces requests 3.2 s apart to stay under the per-minute limit (adjustable: "Seconds between requests", `-interval`);
- retries 429 and 5xx responses with backoff, honouring `Retry-After` (adjustable: "Retries when busy", `-retries`);
- stops the run cleanly when the **daily** limit is reached, keeping the results so far;
- shows the request count and minimum duration before you start.

### "status 429: Provider returned error"

This is not your account limit. Free models are served by third-party hosts and shared by every free user; when a
host is overloaded it refuses requests, and OpenRouter passes that on as a 429 with the real reason hidden in the error's
metadata (for example *"… is temporarily rate-limited upstream. Please retry shortly, or add your own key …"*). The app:

- shows that real reason and the host's name in the progress feed and the Responses table;
- waits longer before retrying a busy model: 15 s, 30 s, then 60 s;
- after **3 requests in a row** fail this way, stops sending to that model and records its remaining requests as
  "not sent", so a busy model does not use up your daily quota; the other models in the run carry on;
- **does not count errors as wrong answers**: pass rates are computed over answered requests only, and the Errors
  column shows what is missing;
- lets you **Resume** the run later (button on the progress card and in Saved runs, or `llm-bench resume <run-id>`),
  which re-sends only the failed and unsent requests and fills them into the same run.

What helps: resume later (these limits usually clear within minutes to hours), pick a less popular free model, use a
longer gap between requests, or add your own key for that host under OpenRouter → Settings → Integrations. OpenRouter's
docs do not say whether failed free requests count toward the 50-a-day limit, so the app keeps retries modest.

Thinking control uses OpenRouter's `reasoning` parameter: **on** sends `{"enabled": true}`, **off** sends
`{"effort": "none"}`. Models without reasoning are skipped for "on"; models whose reasoning is mandatory are skipped
for "off". Tokens per second for OpenRouter are end-to-end (network and queueing included), so compare them only with
other OpenRouter results.

`OPENROUTER_BASE_URL` points the app at an OpenRouter-compatible gateway if you need one.

## Command line

```bash
./llm-bench run -provider ollama -models "gemma4:e4b,llama3.2:3b" -level all -think off,on -prompts plain,example
./llm-bench run -provider openrouter -models "some/model:free" -level 1-3
./llm-bench run -provider groq -models "llama-3.1-8b-instant" -level all -think off,on
./llm-bench run -provider lmstudio -models "gemma-3-4b-it" -level 1-5        # LM Studio's server running
./llm-bench run -provider custom -base-url http://localhost:8000/v1 -models "my-model"
./llm-bench run -provider ollama -models "gemma4:e4b" -profile invoices,support -level all   # your own task sets
./llm-bench providers                             # providers, addresses, which keys are set
./llm-bench models -provider openrouter -free
./llm-bench report -o report.html                 # every saved run, or list run IDs
./llm-bench import bench-20261109-094310.json     # results from the Local AI Workbench (make bench)
./llm-bench resume 20261110-075700-ab12          # re-send a run's failed and unsent requests
```

`run` flags: `-profile` (task sets, comma-separated; default `default`), `-level` (`1`, `1,3,5`, `2-4`, `all`), `-think` (`off,on,default`), `-prompts` (`plain,example`),
`-runs` (repetitions, each with a new seed), `-temperature`, `-max-tokens` (cap without thinking, default 2048),
`-think-max-tokens` (cap for thinking modes `on` and `default`, reasoning included, default 8000),
`-timeout`, `-name`, and for cloud providers `-interval` (default: the provider's) and `-retries` (default 3), and
`-base-url` for OpenAI-compatible servers. `serve` flags: `-addr`, `-results`, `-tasks`, `-profiles`, `-ollama`, and `-web DIR` to serve the dashboard
from disk while editing it.

## The dashboard

Runs are combined by **configuration** = provider + model + thinking mode + prompt. Two runs of the same model on
different levels merge into one difficulty curve. Filters (levels, thinking, prompt, categories) apply to every chart.

A wrong answer that ran into the token cap is **cut off**: like a request error, it is shown (Cut off column, runner
cells, answer lists) but left out of every pass rate, since the model was stopped before it could finish.

**Refine bench** (Result header) copies a prompt for any AI assistant: the bench's system prompt and every failed task
with its check, gold answer and the models' wrong answers. The assistant tells model mistakes from bench mistakes and
replies with JSON holding only the tasks it fixed (and, if needed, a new system prompt); paste the reply into the import
dialog it opens, which checks every task and shows what changes before anything is saved.

| Section | What it shows |
|---|---|
| Summary tiles | best accuracy, the fastest configuration within 10 points of the best, fastest generation |
| Leaderboard | pass rate with its 95% range, levels covered, average and median time, tokens, tokens/s, errors, token-cap hits, format compliance — sortable; click rows to compare |
| Recommendation | the smallest model that meets your limits on model size, time per answer and pass rate, and the Pareto front of real trade-offs |
| Strengths by task type | radar of pass rate per category for up to 6 compared configurations |
| Difficulty curve | pass rate per level |
| Accuracy vs. time | every configuration on one log-time scatter, compared ones coloured |
| Generation speed | tokens/s for every configuration |
| Category strength map | every configuration × every category heatmap |
| Category × level | where one configuration breaks down, plus its failure reasons |
| What thinking and examples change | per model, the pass-rate change per category from turning thinking on and from adding the worked example, measured only on tasks both settings ran, with the time multiplier |
| Task matrix | every task × every configuration; click a cell to read all the answers |
| Responses | searchable, filterable list of every answer |

**How sure is a pass rate?** Every pass rate shows its 95% range (a Wilson interval), as a light band on its bar and
as text. With 10 answers the range is wide (9/10 → 60–98%); with 100 it narrows (89/100 → 81–94%). The leader is the
configuration with the highest *low end* of its range, so 97 of 100 outranks a lucky 10 of 10, and configurations
whose range reaches the leader's are marked **≈ top**: too close to call without more tasks.

**Strict or lenient scoring.** Strict scoring (the default) requires the format the task asks for. The **Scoring**
switch changes every chart to lenient scoring, which forgives format slips ("The answer is 44.", "17 + 26 = 43", a
final answer after some reasoning, one JSON object inside a sentence) but never guesses: "44, not 45", several lines
without an answer marker, or two JSON objects still fail. The **Format** column shows how often a right answer also
followed the format exactly. Runs made before lenient scoring existed are counted strictly.

**Recommendation.** Set the largest model size (download size; RAM use is higher once context is loaded), the
slowest average answer and the lowest pass rate you accept. The card names the smallest configuration that meets all
three, with at least 20 answers (or every task of a smaller set). If none does, it shows the most accurate model that
fits the size limit and what it misses. Sizes come from each run's model record, or from installed Ollama models.

**Same tasks?** Each run records a fingerprint of the tasks it used per profile. If the selected runs used different
versions of a profile's tasks (they were edited in between), the dashboard says so.

**Compare fairly:** when configurations covered different levels, their overall pass rates are not comparable. Turn
on **Common tasks only** to score everyone on the tasks they all ran.

**Reports:** under **Saved runs**, tick runs and press **Download HTML report**. The file contains the full
interactive dashboard and the data, works offline, and needs no server — suitable for sharing.

Light and dark themes follow the system; the button in the top bar switches them.

## Tasks

The built-in set is `tasks/level-01.json` … `level-10.json`, 10 tasks each, one per category: counting, string
operations, arithmetic, sorting, logic, JSON output, tool use, extraction, formatting, conversion. `tasks/meta.json`
holds the category labels and descriptions and optional level names. Each task has a `check`, a `gold` answer that
must pass that check, and an `example` on a different item for the
"with worked example" prompt.

### Profiles: your own task sets

A **profile** is a separate task set with its own tasks, levels and categories, for testing models on one use case
(say, invoice extraction or support-email triage). The set described above is the **Default** profile, in `tasks/`.
Every other profile is a folder under `profiles/` (the `-profiles` flag) with the same files:

```
profiles/invoices/meta.json        name, description, categories, level names
profiles/invoices/level-01.json    tasks, one level per file
```

In the **Tasks** tab, the profile menu switches between profiles; everything on the page (tasks, coverage, levels,
categories, import, export, AI prompt) applies to the selected one only. **New profile…** creates one in one of four
ways: empty (you define the categories), empty with the 10 standard categories, a copy of another profile, or
imported from an exported file or an AI reply. Creating never touches an existing profile, and a failed import
leaves nothing behind.

The profile's **description** is the brief for **Prompt for AI…**. Write what the models must be good at, and the
assistant is asked for tasks from that domain. If the profile has no categories yet, the assistant is asked to
propose them as well. **Delete** moves the profile's folder to `profiles/.trash/`, so you can move it back to restore
it. The Default profile can't be deleted.

**System prompt:** a profile can set a system prompt, sent as the system message before every task, the way the use
case would run in production. Runs record the prompt they used, and resume sends the same one even if the profile
changed since.

**Running profiles:** in **New run**, tick one or more profiles. The level chips and the request estimate add up the
tasks of the ticked profiles; a profile that lacks a chosen level simply adds no tasks for it. Every result records
its profile, so the same task id can exist in several profiles. Resume re-sends each request against its own profile.

**Reading results:** the dashboard shows one profile at a time, because pass rates on different task sets can't be
compared. When the selected runs cover several profiles, a **Profile** filter appears. It starts on the newest run's
profile. **All, side by side** gives each model one row per profile. **Saved runs** has a Profile column. Runs made
before profiles existed count as Default.

**Example profiles** in `examples/profiles/` show what real-world task sets look like, and are ready to import
(**New profile… → Import tasks from a file**):

| File | Tasks | What it tests |
|---|---|---|
| `invoice-extraction.json` | 24 | invoice numbers, vendors, totals (next to distracting amounts), due dates, JSON and schema output, VAT and totals the invoice doesn't state |
| `support-triage.json` | 29 | ticket language, order numbers, category, sentiment, priority by written rules, a JSON triage record, tickets with mixed signals |
| `policy-qa.json` | 18 | a travel policy given in full: look-ups, yes/no rule checks, combined rules, reimbursable amounts |

They are generated by `examples/profiles/generate.py` from structured records, so every gold answer is computed, not
typed. Edit the records and rerun it to make your own variants.

Four more profiles go with the small apps in [examples/apps/](examples/apps/README.md). Each one is built from the
exact prompt its app sends, so its score is the app's score:

| File | Tasks | What it tests |
|---|---|---|
| `git-helper.json` | 24 | plain English → git commands for a described repo: everyday commands, branches, undo, the repo's own state, destructive requests, refusing what isn't git |
| `ask.json` | 24 | a question about a CSV → one read-only SQLite query: filters, groups, rankings, dates, refusing writes and missing columns; `examples/apps/score_sql.py` re-scores the run by running each query |
| `redact.json` | 30 | names, companies, emails, phones, addresses, IDs and IPs (in prose and in logs) to replace before text goes to a cloud AI, and leaving clean text alone |
| `shell-helper.json` | 32 | plain English → terminal commands on fixed macOS, Linux and Windows machines: files, ports and processes, deleting and stopping, follow-ups that use the previous step's output, refusing what isn't a terminal task |

They are generated by `examples/apps/make_tasks.py`.

Whether `profiles/` belongs in git is up to you: commit it to share task sets, or add it to `.gitignore` to keep
them local.

### Check types

| Type | Passes when the reply… | Example |
|---|---|---|
| `equals` | equals `expected`, ignoring case, surrounding spaces, quotes and a trailing period | `{"type": "equals", "expected": "44"}` |
| `one_of` | equals one of several answers | `{"type": "one_of", "one_of": ["billing", "payments"]}` |
| `numeric` | holds exactly one number within `tolerance` of `expected`; `1,250.50`, `$` and units are fine, "44, not 45" fails | `{"type": "numeric", "expected": "1250.5", "tolerance": 0.01}` |
| `contains` | contains every listed phrase (case-insensitive) | `{"type": "contains", "contains": ["refund", "4417"]}` |
| `regex` | matches a Go (RE2) pattern | `{"type": "regex", "pattern": "^\\s*apple\\s*$"}` |
| `words` | has exactly `words` words, optionally including one of `any_word` | `{"type": "words", "words": 7, "any_word": ["rain"]}` |
| `json_keys` | is a JSON object with `keys`, optionally with fixed `values` | `{"type": "json_keys", "keys": ["x"], "values": {"x": "3"}}` |
| `json_schema` | is JSON matching `schema`. Supported keywords: `type`, `properties`, `required`, `items`, `enum`, `const`, `additionalProperties`, `minItems`, `maxItems`; any other keyword is rejected when the task is saved | `{"type": "json_schema", "schema": {"type": "object", "required": ["total"]}}` |

### Managing tasks in the dashboard

The **Tasks** tab is the task library of the selected profile:

- **Coverage** is a category × level grid of task counts. Click a cell, row or column to filter the list.
- **Tasks** lists every task. Click one to edit its id, level, category, prompt, check, gold answer and worked example.
  The editor scores the gold and example answers as you type, using the same check the runner uses. A task whose
  gold answer fails its check cannot be saved. There's also a box to try any answer.
- **Levels** lets you name and describe levels and add new ones, up to level 20.
- **Categories** lets you add categories, edit their labels and descriptions, and reorder them. A category's id is
  stored in results, so it never changes.
- A task, level or category can be deleted only when nothing depends on it. If you edit a task that saved runs used,
  the editor warns you: the dashboard merges results by task id, so changing a task in place mixes old and new
  results. **Save as new** keeps the old task instead.

Edits are written to the `-tasks` folder (default `tasks/`). If that folder doesn't exist yet, your first change
creates it from the built-in set. Files keep the same one-task-per-line format, so diffs stay small. Results are
only comparable on the same task set.

### Import, export and writing tasks with an AI

**Export JSON** downloads a bundle. **Import JSON** accepts that bundle, a plain array of tasks, or a whole chat reply
containing a ```` ```json ```` block:

```json
{
  "format": "llm-bench-tasks", "version": 1,
  "categories": [{"id": "translate", "label": "Translation", "description": "Translate short phrases."}],
  "levels": [{"level": 11, "name": "Expert"}],
  "tasks": [
    {"id": "ai-l3-math-1", "level": 3, "category": "math",
     "prompt": "What is 12 × 13? Reply with only the number.",
     "check": {"type": "equals", "expected": "156"}, "gold": "156",
     "example": {"prompt": "What is 11 × 14? Reply with only the number.", "answer": "154"}}
  ]
}
```

**Preview** validates everything first and lists what would be added, updated or deleted, with each problem tied to
its task number. Import is all-or-nothing. **Merge** adds new ids and updates existing ones. **Replace** makes the
library exactly the file. Categories defined in the file are created. Tasks without a `level` take the one you choose
in the dialog.

**Prompt for AI…** builds instructions for Claude or another assistant: the format, the check types and their rules,
your category ids and descriptions, two of your real tasks as examples, and an id prefix so new ids don't clash. Pick
how many tasks, which levels and categories, optionally a new category and extra notes. Then copy the prompt, paste
the assistant's reply into **Import**, and preview it.

The API is under `/api/library` (`GET`, `POST /tasks`, `PUT|DELETE /tasks/{id}`, `PUT|DELETE /categories/{id}`,
`PUT|DELETE /levels/{n}`, `GET /export`, `POST /import?mode=merge|replace&dry_run=1&level=N`, `POST /ai-prompt`,
`POST /check`); each takes `?profile=<id>` (default: the Default profile). Profiles themselves are under
`/api/profiles` (`GET`, `POST {id, name, description, from, standard_categories, bundle}`, `PUT|DELETE /{id}`).

The "with worked example" prompt writes the example into the same message:

```
Example request: <example prompt>
Example reply: <example answer>

Now the real request:
<task prompt>
```

## Results format

Each run is `results/<id>.json`: settings, the tasks it used, and one record per request with the answer, pass/fail
and reason, timing (`seconds` excludes rate-limit waits and retries), token counts (including `reasoning_tokens` when
the provider reports them) and `tokens_per_second` with its `tps_source`: `eval` is the server's own generation time;
`wall` is end-to-end time, used for OpenRouter and when Ollama reports an impossible generation time (longer than the
whole request — it happens).

Each result also has `profile` (absent for the Default profile) and `lenient_pass`. To make a run reproducible, the
run records:

| Field | What it holds |
|---|---|
| `tasks[].check` | how each task was scored when the run was made |
| `system_prompts` | the system prompt per profile |
| `task_sets` | a fingerprint per profile of the exact tasks and system prompt used |
| `model_info` | per local model: digest, family, parameter size, quantization, size on disk, context length |
| `app_version` | the git commit llm-bench was built from |

Runs made before a field existed simply lack it and still load.

## Development

```bash
make dev     # build, then serve the dashboard from web/ on http://127.0.0.1:7860
make test    # go vet and every Go test: engine, providers (fake servers), store, importer, server, report
```

- **Changed only files in `web/`:** reload the browser. No rebuild or restart needed.
- **Changed Go code, pulled, or switched branches:** stop the server (Ctrl-C) and run `make dev` again.
- **`./llm-bench` on its own** shows the dashboard built into the binary, so it won't show `web/` edits until you
  rebuild. Use it to try a finished build, not while developing.

Layout: `internal/provider` (Ollama, OpenRouter, OpenAI-compatible presets, shared retry and rate-limit client), `internal/bench` (tasks, checks, runner, store, importer),
`internal/server` (API, run manager, live events), `internal/report` (standalone HTML), `web/` (dashboard: plain
HTML, CSS and JavaScript with Chart.js 4.6.1, MIT licence in `web/chart.LICENSE.md`).

The server listens on 127.0.0.1 by default. Do not expose it on a network you do not trust: it has no authentication,
can start runs with your API keys, and connects to whatever server address the form is given.
