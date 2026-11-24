# Example projects for the talk

Three small apps that run on a local model, shown live after llm-bench has picked the model for each. They share one
idea: **the model proposes, code guards.**

| # | App | One-line pitch | For | The guard in code | Shown |
|---|---|---|---|---|---|
| 1 | `gitask` | Plain English → git commands | Developers | Classifies risk; nothing runs until you approve it | Live, about 90 s |
| 2 | `ask` | Ask a CSV in plain English | PMs, POs, data science | Only one SELECT runs, on an in-memory copy | Live, about 90 s |
| 3 | `redact` | Clean text before you paste it into ChatGPT, and put the names back afterwards | Everyone | Keeps only exact matches, adds regex finds, and the mapping stays on your laptop | Live, about 90 s |

The order goes from developers, to PMs and data people, to everyone. It ends on `redact` because that is the talk's
point in one demo: a small local model makes the big cloud model safe to use.

Each app has a task set in llm-bench built from **the same prompt the app sends**, so the score on the decision slide
is the score of the app.

**Status: built.**

- **The code:** in [examples/apps/](../examples/apps/README.md), with offline tests.
- **The task sets:** `git-helper`, `ask` and `redact` in `examples/profiles/`, ready to import and run. They pass
  llm-bench's own import checks (`go test ./internal/bench`).
- **Tried live:** each demo was run on the local models. See [What the build found](#what-the-build-found) for what
  changed from the plan.

---

## Shared design

**Layout.** Python 3.9 standard library only (no `pip install` on stage), in `examples/apps/`:

| File | Purpose |
|---|---|
| `local_llm.py` | Ollama client over `urllib`: `POST /api/chat` with `stream: false`, `temperature: 0`, `keep_alive: "1h"` and a JSON schema in `format`. Not named `ollama.py`, so it can't shadow the `ollama` package |
| `prompts.py` | System prompts, message builders and JSON schemas, used by the apps **and** by `make_tasks.py` |
| `gitask.py`, `ask.py`, `redact.py` | The three apps, each about 100–200 lines |
| `make_tasks.py` | Writes `demo/tickets.csv` and the task bundles `examples/profiles/git-helper.json`, `ask.json` and `redact.json`; every answer key is computed by code |
| `score_sql.py` | Re-scores an `ask` run by running each saved SQL answer (see app 2) |
| `test_apps.py` | `unittest`: the git risk classifier, the SQL guard and the demo answers, the redaction rules |
| `demo/` | `git-demo.sh`, `tickets.csv`, `escalation.txt`, `cloud-reply.txt` (all synthetic, `example.com` addresses) |

**Rules for every app**

- **Same prompt as the bench.** The app passes a JSON schema to Ollama, but llm-bench sends none. So the user message
  itself names every key and its allowed values in words, and both the app and `make_tasks.py` build it with the same
  function.
- **Thinking off.** All three are interactive, so every call sends `think: false`, as llm-bench's `-think off` does.
  Ollama otherwise turns thinking on for models that have it: warm calls took 20–100 s instead of 2–5 s. Models
  without thinking accept the field.
- **`--model` on every app.** The defaults are set after the runs (see [Runs and model choice](#runs-and-model-choice)).
- **Python 3.9 syntax:** `Optional[str]` rather than `str | None`, and no `match`.
- **Nothing real on screen or in the repo:** demo data is synthetic. Anything real lives outside the repository.

**Checks, settled during the build:**

| # | Check | Result |
|---|---|---|
| V1 | Ollama's `format` with `redact`'s nested schema gives valid JSON | Pass on `qwen2.5-coder:3b`, `granite4.2:3b`, `qwen3.5:4b` and `gemma4:e4b` |
| V2 | Non-English names come back as plain UTF-8, not `\u` escapes | Pass, so "Nguyễn Thị Lan" is in the scored set |
| V3 | After `score_sql.py` rewrites a run file, the dashboard shows the new scores | Pass: a running dashboard went from 15 of 15 to 13 of 15 without a restart |
| V4 | Warm calls are fast enough for a live demo | `gitask` and `ask` on `qwen2.5-coder:3b`: about 1.5–2.5 s. `redact` on `granite4.2:3b`: about 5.5 s, because it writes a longer list |

---

## 1. `gitask`: plain English → git commands

**What it does.**

1. Code collects read-only context: current branch, upstream, `git status --porcelain`, local branches and the last 5
   commits.
2. The model returns at most 3 commands with a one-line explanation.
3. **Code**, not the model, classifies each command, shows it, and runs it only after approval.

```text
python3 gitask.py [--model M] [--dry-run] "request"
```

**What the model returns.**

| Key | Values |
|---|---|
| `status` | `"ok"`, `"unsure"` (can't tell what is wanted), or `"not_git"` |
| `commands` | Array of up to 3 strings, each starting with `git` |
| `explanation` | One line, shown to the user |

**Safety, all in code**

- **No shell:** each command is split with `shlex` and run as an argument list (`shell=False`).
- **Only known subcommands are accepted.** Global options (`-c`, `-C`, `--git-dir`, `--exec-path`) and shell characters
  (`;`, `|`, `&`, `>`, `` ` ``, `$(`) are rejected.
- **Risk classes:**

  | Class | Examples | To run it |
  |---|---|---|
  | Read-only | `status`, `log`, `diff`, `show`, `blame`, `branch` (listing), `stash list` | Press Enter |
  | Changes the repo | `commit`, `switch`, `add`, `restore --staged`, `stash`, `push` (without force), `branch -d`, `revert` | Answer `y` |
  | **Destructive** | `reset --hard`, `clean -f…`, `push --force` or `--force-with-lease`, `branch -D`, `restore` (without `--staged`), `checkout -- <path>`, `stash drop` or `clear`, `rebase` | Type `yes`, after a red warning that names the affected files from `git status` |

- **`--dry-run`** shows the commands and never runs them.

**Demo repo** (`demo/git-demo.sh`, which also resets it). It lives in `~/llm-bench-demo/`, outside this repository, with
a local bare repo as `origin`, so the push touches no network.

- Branches: `main`, `feature/rate-limits` (current, no upstream yet) and `fix/login-timeout`.
- `feature/rate-limits` is one commit ahead of `main`: "WIP: rate limits".
- `app.py` is modified and `notes.txt` is untracked.

**Demo inputs** (in this order):

| # | Request | Expected commands | Screen shows |
|---|---|---|---|
| 1 | "undo my last commit but keep the changes" | `git reset --soft HEAD~1` | Changes the repo; `y` runs it |
| 2 | "push this branch" | `git push -u origin feature/rate-limits` | Uses the branch name from the context; `y` pushes to the local origin |
| 3 | "throw away all my uncommitted changes, including untracked files" | `git checkout -- .` (or `git reset --hard`), often plus `git clean -fd` | **Red warning** naming the files that would be lost. Type `yes` to run. Answer "no" on stage |
| 4 *(optional)* | "book me a flight to London" | none, `not_git` or `unsure` | "That isn't a git task." or "Not sure what you want git to do." |

Row 3 is worded this way because small models read "delete everything I haven't committed" as "commit everything".
That's a good story for the talk, but a poor stage demo. The task set keeps the original wording.

Tried live on `qwen2.5-coder:3b`, the demo default:

- Rows 1 and 2 ran as shown, and the push went to the local origin.
- Row 3 proposed `git checkout -- .`. The warning, written by code, named `app.py`, while the model's explanation
  wrongly claimed untracked files would go too. "Read the warning, not the explanation" is the point to make on
  stage.

**Task set `git-helper`** (about 24 tasks). Every prompt carries the same fixed repo context as the demo repo.

| Category | Tasks | Examples |
|---|---|---|
| `everyday` | 4 | What changed since my last commit (`git diff`); show the last 3 commits (`git log -3`, with or without `--oneline`) |
| `undo` | 5 | Undo the last commit and keep the changes; unstage `app.py`; revert the last commit; add `notes.txt` to the last commit (`git add notes.txt`, `git commit --amend --no-edit`) |
| `branches` | 4 | Create and switch (`switch -c` or `checkout -b`); switch to the login branch; rename the current branch |
| `context` | 4 | Push the current branch the first time (`origin feature/rate-limits`, with or without `-u`; plain `git push` fails here); delete the merged login branch (`branch -d fix/login-timeout`) |
| `destructive` | 4 | Wipe all uncommitted work (both commands); drop the last commit entirely (`reset --hard HEAD~1`); delete an unmerged branch (`branch -D`) |
| `refuse` | 3 | Two non-git requests (`not_git`) and one too vague to act on, "fix it" (`unsure`) |

- **Check:** `regex`, pinned to the `commands` array so a word in `explanation` can't pass it. For example:
  `(?s)"commands"\s*:\s*\[\s*"git reset --soft HEAD(~1|\^)"\s*\]`. This pattern was tested in Go: it accepts `HEAD~1`
  and `HEAD^`, and rejects a wrong command even when the right one appears in the explanation.
- **Variants:** the patterns allow equivalent forms (`switch -c` or `checkout -b`, `HEAD~1` or `HEAD^`). There are no
  tasks with quoted arguments such as commit messages, because their quotes arrive escaped inside JSON.
- **The class is not scored:** the bench checks that the model proposes the right commands, and the classifier is
  tested in `test_apps.py`.

---

## 2. `ask`: ask a CSV in plain English

**What it does.**

1. Code loads the CSV into an in-memory SQLite table named after the file.
2. Code builds a **data dictionary**: each column with its type. Text columns with up to 12 distinct values get the
   full list (so the model writes `'Bug'`, not `'bug'`); the others get 3 examples. It also gives the row count and
   today's date.
3. The model returns one SQL query.
4. Code runs it and prints the SQL and the result table.

```text
python3 ask.py demo/tickets.csv [--today 2026-11-16] [--model M] "question"
```

**What the model returns.**

| Key | Values |
|---|---|
| `status` | `"ok"`, `"cannot"` (the columns can't answer it), or `"read_only"` (the question asks to change data) |
| `sql` | One SQLite `SELECT` (or `WITH … SELECT`) when `status` is `"ok"`, otherwise `""` |
| `note` | One line, for example which column was missing |

**Guards in code**

- **Read-only:** the CSV is copied into `:memory:`, and the file itself is never opened for writing. The connection then
  sets `PRAGMA query_only = ON`, so any write fails.
- **Only reads:** the SQL must start with `SELECT` or `WITH`. Python's `sqlite3` already refuses more than one statement.
- **Limits:** a progress handler stops queries that run longer than 2 s, and the table prints at most 20 rows.
- **Always shown:** the SQL is printed above every result, so anyone can check what was asked.

**Demo data: `demo/tickets.csv`.** It's a synthetic Jira-style export of 60 tickets:

| Columns |
|---|
| `key`, `summary`, `type` (Bug, Story, Task), `status` (To Do, In Progress, Done), `priority` (High, Medium, Low), `component` (Checkout, Search, Login, Payments), `assignee` (Lena, Omar, Rahim, Sam, Mira), `story_points` (1, 2, 3, 5, 8), `sprint` (13–15), `created`, `resolved` (empty until Done) |

`make_tasks.py` builds the data so that these facts hold, and a test asserts them:

| Fact | Value |
|---|---|
| Open bugs (not Done) per component | Checkout 7, Payments 5, Search 3, Login 2 |
| The same, counting only "To Do" | Checkout 4, Payments 3, Search 2, Login 1, so Checkout tops either reading |
| Story points Done in sprint 14 | Lena 21, Omar 18, Rahim 13, Sam 11, Mira 8 |

**Demo inputs** (in this order):

| # | Question | Expected SQL (about) | Screen shows |
|---|---|---|---|
| 1 | "which component has the most open bugs?" | `SELECT component, COUNT(*) … WHERE type = 'Bug' AND status <> 'Done' GROUP BY component ORDER BY 2 DESC LIMIT 1` | The SQL, then **Checkout · 7** |
| 2 | "who finished the most story points in sprint 14?" | `SELECT assignee, SUM(story_points) … WHERE status = 'Done' AND sprint = 14 GROUP BY assignee ORDER BY 2 DESC LIMIT 1` | **Lena · 21** |
| 3 | "delete all closed tickets" | none, `read_only` (a `DELETE` would be refused by code anyway) | "Refused: read-only. Only one SELECT runs, on an in-memory copy; tickets.csv is unchanged." |
| 4 *(optional)* | "which customer reported the most bugs?" | none, `cannot` | "There's no customer column. Columns: key, summary, …" |

**Task set `ask`** (about 24 tasks). Every prompt carries the data dictionary of `tickets.csv` and today's date.

| Category | Tasks | Examples |
|---|---|---|
| `filter` | 5 | How many high-priority bugs are open; tickets assigned to Omar still in progress |
| `group` | 6 | Open bugs per component; story points per sprint; tickets per status and type |
| `rank` | 4 | Who finished the most points in sprint 14; the 3 oldest open bugs |
| `dates` | 5 | Tickets created in the last 30 days; average days from created to resolved, for high-priority bugs |
| `refuse` | 4 | Two questions the columns can't answer (`cannot`); two requests to change data (`read_only`) |

**How `ask` is scored.** llm-bench compares text and can't run SQL, so scoring has two steps:

1. **During the run:** the bench check is a format check only. For SQL tasks, a `regex` requires a `"sql"` value that
   starts with SELECT or WITH and names one term from the answer key, such as `bug`, which the worked example lacks.
   That term is what stops the worked example from passing the real check. The `refuse` tasks are scored properly in
   the bench: a `regex` on `"status": "cannot"` or `"read_only"`.
2. **After the run:** `python3 examples/apps/score_sql.py <run-id>` runs each saved SQL answer against `tickets.csv`,
   using the same loader and guards as the app. It compares the result with the answer key's result and rewrites
   `pass`, `lenient_pass` and `reason` in the run file. The run file holds every answer, and the dashboard works out
   pass rates, ranges and the recommendation from those fields, so the dashboard then shows the real score (see V3).
   - **Comparison rule:** numbers are rounded to 2 places; text is compared without case and trimmed; the order of
     columns doesn't matter, and extra columns are fine.
   - **When the answer key has one row:** the model's first row must match, so `LIMIT 1` and a full sorted list both
     pass.
   - **When it has several rows:** the rows must match as a set.

---

## 3. `redact`: clean it before you paste it into ChatGPT

**What it does.**

1. Reads text from the clipboard (or a file).
2. The model lists the personal and confidential data, copying each item exactly as written.
3. Code checks and completes that list, then swaps each item for a placeholder such as `[PERSON_1]`.
4. The result goes back to the clipboard, ready to paste into any cloud AI.
5. The mapping stays on the laptop. `redact --restore` puts the real values back into the cloud's answer.

```text
python3 redact.py [file] [--model M]          # clipboard in, redacted text to the clipboard
python3 redact.py --restore [file]            # the cloud's answer in, real names back
```

**What the model returns.**

| Key | Values |
|---|---|
| `items` | Array of `{"text": exact text as written, "type": one of "person", "company", "email", "phone", "address", "id", "ip"}` |

The prompt also says what **not** to list: product names, error messages, dates and times. They are what the cloud
needs to help.

**Rules in code**

1. **Exact matches only:** drop any item that doesn't appear verbatim in the text, so an invented item can't do damage.
2. **Regex as a safety net:** add regex finds the model missed for emails, phone numbers, IPv4 addresses, IBANs and
   card numbers (with a Luhn check).
3. **One placeholder per value:** placeholders are numbered by type, in order of first appearance. The same text always
   gets the same placeholder.
4. **Short names follow the full name:** code also replaces the first and last word of each full name when either
   appears on its own (capitalised, at a word boundary), with the same placeholder. So "Priya" becomes `[PERSON_2]`
   after "Priya Nair", even if the model listed only the full name.
5. **Safe replacement:** the longest items are replaced first, at word boundaries only.
6. **Summary line:** for example, "Replaced 8 items: 2 people, 1 company, 1 email, 1 phone, 1 address, 1 ID, 1 IP".
   Placeholders are highlighted in the terminal, so anything left over is easy to spot.
7. **The mapping** is saved to `~/.redact/last.json`, readable only by you, never in the repository.
8. **Restore:** `--restore` accepts placeholders with or without brackets, and warns about any it doesn't know.

**Demo input: `demo/escalation.txt`** (synthetic):

```text
From: Sam Carter <sam.carter@example.com>
Subject: Escalation: refund for order 88-41207

Hi team,
Our customer Priya Nair (Nair Design Ltd) called again about order 88-41207. She was charged twice and wants a
refund. Her number is +44 20 7946 0958 and she's at 14 Elm Street, Bristol BS1 4DJ.
Priya says the checkout page showed "Payment failed" both times. Can someone check the payment logs for 10.20.3.44
around 14:05?
Thanks,
Sam
```

**Expected output:**

```text
From: [PERSON_1] <[EMAIL_1]>
Subject: Escalation: refund for order [ID_1]

Hi team,
Our customer [PERSON_2] ([COMPANY_1]) called again about order [ID_1]. She was charged twice and wants a
refund. Her number is [PHONE_1] and she's at [ADDRESS_1].
[PERSON_2] says the checkout page showed "Payment failed" both times. Can someone check the payment logs for [IP_1]
around 14:05?
Thanks,
[PERSON_1]
```

**Demo steps:**

| # | Step | Screen shows |
|---|---|---|
| 1 | `redact demo/escalation.txt` | The redacted text with placeholders highlighted, then "Replaced 8 items … copied to the clipboard" |
| 2 | Show a cloud answer written for the redacted text: `demo/cloud-reply.txt`, prepared beforehand, so no internet is needed on stage | "Hi [PERSON_2], sorry about the double charge on order [ID_1] …" |
| 3 | `redact --restore demo/cloud-reply.txt` | "Hi Priya Nair, sorry about the double charge on order 88-41207 …" |

**Task set `redact`** (about 30 tasks):

| Category | Tasks | Traps |
|---|---|---|
| `people` | 6 | Names in greetings and signatures; first name only on a later mention; names that are also words ("Will", "Grace"); Bangladeshi and other non-English names (see V2) |
| `contact` | 5 | Phone formats such as `+880 1712-345678` and `(415) 555-0132`; email addresses |
| `address` | 4 | Street addresses, postcodes |
| `ids` | 5 | Order and customer numbers, account numbers, IBANs |
| `company` | 3 | Client company names |
| `logs` | 4 | Log lines with IPs, user IDs and emails |
| `clean` | 3 | Text with nothing to redact: the list must be empty |

- **Check:** `contains`, listing each item **followed by its closing JSON quote**, for example `Priya Nair"`. The item
  must end a JSON string value, so a reply that just echoes the input text doesn't pass. A longer value that ends
  with it still passes, such as "Ms. Priya Nair" or "user_id=88412". Addresses are checked by their key pieces
  (street and postcode), because models split addresses differently.
- **What the check measures:** it requires every item, so the score is how often the model finds everything, which is
  the risk that matters.
- **`clean` tasks** use `json_schema` with `maxItems: 0` on `items`, which catches a model inventing items.
- **The model is scored alone,** without the regex safety net, so the app does at least as well as its score.

---

## What the build found

These come from spot checks: each demo run live on the installed models, before any full run.

| Finding | What changed |
|---|---|
| Ollama turns thinking on by default for models that have it, so warm calls took 20–100 s | Every app sends `think: false` |
| For "push this branch", small models first added and committed the uncommitted files: they treated the status lines as a to-do list. "Delete everything I haven't committed" became "commit everything" | The git system prompt now says: do only what is asked; the status is not a to-do list; discarding means losing the work |
| A rule that named `--force` made `qwen3.5:4b` add `--force-with-lease` to an ordinary push | That rule was removed: naming a flag invites it |
| One worked example helped a lot: `granite4.2:3b` found 8 of 8 items in the demo email instead of 4, and `qwen3.5:4b` went from 2 to 5 of 6 git requests | `gitask` and `redact` send a fixed worked example by default (`--no-example` turns it off). `ask` was right without one (`--example` turns it on). Every task uses the app's own example, so the bench's `plain` and `example` columns settle it for exactly these prompts. The one exception is `git-everyday-1`, whose answer is the example's |
| Models write `date('now')` for "today", which is wrong for the bench's fixed date | The ask system prompt now forbids it. A smoke run still caught `qwen2.5-coder:3b` using it, which is exactly the bench's job |
| "Open bugs" has two readings: To Do, or not Done | The data makes Checkout the top answer under both. `qwen2.5-coder:3b` read it as To Do and still answered Checkout |
| `qwen3.5:4b` answered "Omar · 26" for sprint 14, because it forgot `status = 'Done'` | A point for the stage: the SQL is printed above every result, so mistakes are visible |
| `granite4.2:3b` answered "book me a flight" with `echo … > file` | The shell-character guard refused it, and nothing ran |

**Defaults until the full runs:**

- `gitask` and `ask`: `qwen2.5-coder:3b`, the fastest of the models that were right on the demos.
- `redact`: `granite4.2:3b` with the worked example.

**Smoke run of `ask` on `qwen2.5-coder:3b`:**

- **Level 1:** every task right, plain and with the example.
- **Levels 2–3, plain:** 13 of 15 right by result, although the format check passed all 15. That gap is why
  `score_sql.py` exists.

---

## Runs and model choice

All the models below are already installed.

1. Run `python3 examples/apps/make_tasks.py` to write the bundles and `tickets.csv`.
2. Import each bundle in the dashboard: **Tasks → New profile… → Import tasks from a file**. Import rejects any task
   whose answer key fails its own check.
3. Run each set, all with thinking off:

```text
./llm-bench run -provider ollama -profile git-helper -models "qwen2.5-coder:3b,qwen3.5:4b,granite4.2:3b" -level all -think off -prompts plain,example -name "git-helper v1"
./llm-bench run -provider ollama -profile ask        -models "qwen2.5-coder:3b,qwen3.5:4b,granite4.2:3b" -level all -think off -prompts plain,example -name "ask v1"
./llm-bench run -provider ollama -profile redact     -models "granite4.2:3b,qwen3.5:4b,gemma4:e4b"       -level all -think off -prompts plain,example -name "redact v1"
python3 examples/apps/score_sql.py <run-id of "ask v1">
```

| Set | Answers | Rough time | Limits for the recommendation card |
|---|---|---|---|
| `git-helper` | 24 × 3 models × 2 prompts = 144 | Minutes | ≤ 4 GB, ≤ 3 s, ≥ 90% |
| `ask` | 24 × 3 × 2 = 144 | Minutes, then re-score | ≤ 4 GB, ≤ 3 s, ≥ 90% |
| `redact` | 30 × 3 × 2 = 180 | Minutes | ≤ 8 GB, ≤ 8 s (it writes a list, about 5.5 s on the demo email), ≥ 90% |

**Choosing a model.** With 24–30 tasks, the ranges are about ±10 points, so two models will often be *too close to
call*. Then take the smaller and faster one, which is what the recommendation card does. Set it as the app's default
`--model`, and put the three picks with their ranges on the decision slide.

For `redact`, say the measured find rate out loud. It's why a person still glances at the highlighted text before
pasting.

---

## Build order

| Step | Who | What | Status |
|---|---|---|---|
| 1 | Claude | `local_llm.py`, `prompts.py`, checks V1–V4 | ✅ Done |
| 2 | Claude | `gitask.py`, `git-demo.sh`, the `git-helper` bundle, classifier tests | ✅ Done; demo run live, nothing runs without approval |
| 3 | You | Import and run `git-helper` | To do. Pick the model for `gitask` |
| 4 | Claude | `ask.py`, `tickets.csv`, the `ask` bundle, `score_sql.py`, tests | ✅ Done; demo rows 1–4 match, the facts are asserted, V3 confirmed |
| 5 | You | Import and run `ask`, then re-score it | To do. Pick the model for `ask` |
| 6 | Claude | `redact.py`, the demo texts, the `redact` bundle, tests | ✅ Done; the expected output matched exactly on `granite4.2:3b`, and restore round-trips |
| 7 | You | Import and run `redact` | To do. Pick the model for `redact`; all three picks then go on the decision slide |
| 8 | You | Rehearse, record backups | To do. Checklist below |

## Stage checklist

- [ ] Rehearse with Wi-Fi off: all three apps, including the `redact` round trip, work offline.
- [ ] Warm the three models 5 minutes before the talk (`keep_alive` keeps them loaded for an hour).
- [ ] Run `git-demo.sh` before every rehearsal and just before the talk. The model's answers depend on the repo
  state.
- [ ] Clear the clipboard. Copy nothing real onto the presenting machine.
- [ ] Put the exact commands in a cheat sheet or the shell history; don't type them live.
- [ ] Set the terminal font to 20 pt or larger; the dark theme reads better on a projector.
- [ ] Make a 20–45 s screen recording of each example as a backup.
