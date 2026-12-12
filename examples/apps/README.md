# Example apps: small jobs for a local model

Four small command-line apps that run on a local model through Ollama. Each one follows the same idea: **the model
proposes, code guards.** Each also has a task set in llm-bench built from exactly the prompt the app sends, so
llm-bench can pick the model for it.

| App | What it does | The guard in code | Default model |
|---|---|---|---|
| `gitask.py` | Plain English → git commands | Allows only known subcommands, classifies the risk, never uses a shell, runs nothing until you approve it | `qwen2.5-coder:3b` |
| `ask.py` | Ask a CSV file a question in plain English | Only one SELECT runs, on an in-memory copy; the SQL is always shown | `qwen2.5-coder:3b` |
| `redact.py` | Clean text before pasting it into a cloud AI, and put the real values back afterwards | Keeps only items that appear word for word; a regex safety net; the mapping stays on your machine | `granite4.2:3b` |
| `shellask.py` | Plain English → terminal commands on macOS, Linux or Windows, with follow-ups ("kill it") | Allows only listed commands joined by `\|`, never uses a shell on macOS and Linux, classifies the risk, writes the warning, runs nothing until you approve it | `qwen2.5-coder:3b` |

The defaults come from spot checks on the demo inputs. Replace them with the picks from your llm-bench runs (see
[Measure them with llm-bench](#measure-them-with-llm-bench)), either with `--model` or with the environment variables
`GITASK_MODEL`, `ASK_MODEL`, `REDACT_MODEL` and `SHELLASK_MODEL`.

**Needs:**

- Python 3.9 or later, standard library only
- Ollama running, with the models pulled
- For `redact.py` on the clipboard: macOS (`pbcopy` and `pbpaste`). With a file argument it works anywhere.
- For `demo/git-demo.sh`: macOS, because it uses BSD `sed -i ''`.
- For `shellask.py`: macOS or Linux, or Windows with PowerShell (5.1, which comes with Windows, or 7).

## Run the demos

```sh
cd examples/apps
```

**`gitask`.** Create or reset the demo repo first: `~/llm-bench-demo/repo`, with a local bare repo as `origin`, so a
push touches no network.

```sh
demo/git-demo.sh
R=~/llm-bench-demo/repo
python3 gitask.py --repo $R "undo my last commit but keep the changes"
python3 gitask.py --repo $R "push this branch"
python3 gitask.py --repo $R "throw away all my uncommitted changes, including untracked files"
python3 gitask.py --repo $R "book me a flight to London"
```

Answer `y` to the first two. The third shows a red warning: answer `no`. The fourth is refused. Instead of
`--repo $R` you can `cd` into the demo repo.

The command blocks here have no `#` comments on purpose: a zsh terminal doesn't treat `#` as a comment unless
`setopt interactive_comments` is on, so a pasted comment becomes extra arguments.

- **To run a command:** press Enter for read-only commands, answer `y` for changes, and type `yes` for destructive
  ones.
- **`--dry-run`** shows the commands and never runs them.
- **Read the warning, not the explanation:** the red warning names what would be lost, from `git status`. It is
  written by code, not the model, so it's correct even when the model's explanation isn't.
- **Reset before every rehearsal:** run `demo/git-demo.sh` each time. The model's answers depend on the repo state:
  after step 1, step 3 got different commands.

**`ask`**

```sh
python3 ask.py demo/tickets.csv "which component has the most open bugs?"
python3 ask.py demo/tickets.csv "who finished the most story points in sprint 14?"
python3 ask.py demo/tickets.csv "delete all closed tickets"
python3 ask.py demo/tickets.csv "which customer reported the most bugs?"
```

Expect, in order:

1. The SQL, then Checkout.
2. Lena · 21.
3. Refused: read-only.
4. "There's no customer column".

Add `--today YYYY-MM-DD` for questions about dates, so the answers don't change from day to day.

Any CSV works. The model sees a data dictionary: the columns, their types and, for short lists, the exact values.
`--example` adds a worked example to the prompt.

**`redact`**

```sh
python3 redact.py demo/escalation.txt
python3 redact.py --restore demo/cloud-reply.txt
```

- **The first command:** the names, email, phone, address, order ID and IP become placeholders.
- **The second:** a cloud answer written for the redacted text gets the real values back.

- **No file:** without a file argument, both commands read the clipboard and write the result back to it.
- **The mapping** is kept in `~/.redact/last.json`, readable only by you.
- **Short names:** "Priya" gets the same placeholder as "Priya Nair", so on restore it comes back as the full name.

**`shellask`.** Start something on port 8080 in a second terminal first: `python3 -m http.server 8080`. Then:

```sh
python3 shellask.py "which process is using port 8080?"
```

Press Enter to run it. At **Next**, type `kill it`. The red warning names the process, read from the process table
by code. Type `yes`, or press Enter to cancel. An empty **Next** ends the session.

- **Follow-ups:** a session sends the last 3 steps with each request: the commands and their output, shortened to
  30 lines each. That is how "kill it" or "delete them" knows the PIDs or files.
- **What it runs:** only the commands on its list, which the prompt shows the model, joined by `|` at most. No `;`,
  `&&`, redirection, variables, `sudo`, `xargs` or `find -exec`.
  - On macOS and Linux nothing goes through a shell: code splits the command, expands `*` and `~` itself, and runs
    each part of a pipe. The warning and the run use the same expanded list.
  - On Windows the checked command goes to PowerShell (`-EncodedCommand`). `$`, `( )`, `{ }`, `;`, `&`, `@` and
    curly quotes are refused, so filters use the simple form: `Where-Object Length -gt 100MB`.
- **Risk:** as in `gitask`: Enter for read-only, `y` for changes, `yes` for destructive. The warning is written by
  code: process names for `kill` and `Stop-Process`, what a `find … -delete` would remove (from the same search with
  `-print` in its place), files `cp` or `mv` would overwrite, also inside a copied folder.
- **Never:** PID 0, 1 or a negative PID, `shellask` itself or the terminal running it, a name that matches more than
  10 processes, and deleting or moving the disk's root, system folders, your home folder, or the working folder and
  the folders above it, however the path is spelled. `find` may delete inside your home or working folder only with a
  filter such as `-name`, `-size` or `-mtime`, and only with `-delete` at the end: earlier, it deletes everything.
- **No preview, no run:** `pkill`, `killall` or `find … -delete` is refused when the check can't tell what it would
  stop, or when the search takes more than 10 s.
- **Options:** `--dir` picks the folder, `--once` answers one request and exits, `--dry-run` never runs anything,
  `--timeout` stops a command after 60 s by default.

## Measure them with llm-bench

The commands in this section run from the repo root, after `make build`.

```sh
python3 examples/apps/make_tasks.py
```

This writes `demo/tickets.csv` and `examples/profiles/{git-helper,ask,redact,shell-helper}.json`. They are already in the repo;
rerun it only after changing a prompt or a task.

1. Import each bundle in the dashboard: **Tasks → New profile… → Import tasks from a file**.
2. Run each set. Thinking is off, as in the apps:

   ```sh
   ./llm-bench run -provider ollama -profile git-helper -models "qwen2.5-coder:3b,qwen3.5:4b,granite4.2:3b" -level all -think off -prompts plain,example -name "git-helper v1"
   ./llm-bench run -provider ollama -profile ask        -models "qwen2.5-coder:3b,qwen3.5:4b,granite4.2:3b" -level all -think off -prompts plain,example -name "ask v1"
   ./llm-bench run -provider ollama -profile redact     -models "granite4.2:3b,qwen3.5:4b,gemma4:e4b"       -level all -think off -prompts plain,example -name "redact v1"
   ./llm-bench run -provider ollama -profile shell-helper -models "qwen2.5-coder:3b,qwen3.5:4b,granite4.2:3b" -level all -think off -prompts plain,example -name "shell-helper v1"
   ```

3. Re-score the `ask` run by running its SQL:

   ```sh
   python3 examples/apps/score_sql.py <run-id of "ask v1">
   ```

   llm-bench compares text and can't run SQL, so its check on `ask`'s SQL tasks is only a format check.
   `score_sql.py` runs each saved query against `tickets.csv`, compares the result with the answer key's, and
   rewrites the scores in the run file. Reload the dashboard to see them.

**Same prompt in the app and the bench.** The apps send the same system prompt and the same user message the tasks
use (both come from `prompts.py`). `gitask`, `redact` and `shellask` add one fixed worked example, in the format of llm-bench's
"example" variant; `ask` sends none unless asked. In spot checks the example helped the small models a lot:

- `granite4.2:3b` found all 8 items in the demo email instead of 4.
- `qwen3.5:4b` stopped committing work it had been asked to discard.

The bench's `plain` and `example` columns tell you which setup to keep.

**Same worked example too.** Every task's worked example is the app's own, so the `example` column measures
exactly what the app sends. The one exception is `git-everyday-1`: its answer, `git diff`, is the example's answer,
so it borrows another task's example.

**Thinking off.** Ollama turns thinking on for models that support it unless told otherwise, and that made warm
calls take 20–100 s instead of 2–5 s. The apps send `think: false`, which is what `-think off` sends in llm-bench.

## Files

| File | Purpose |
|---|---|
| `local_llm.py` | Ollama client over `urllib` (JSON schema in `format`, `think: false`, one retry on bad JSON) |
| `prompts.py` | System prompts, message builders, schemas and worked examples, shared with `make_tasks.py` |
| `gitask.py`, `ask.py`, `redact.py`, `shellask.py` | The apps |
| `make_tasks.py` | Generates `demo/tickets.csv` and the four task bundles; answer keys are computed, and the demo facts are asserted |
| `score_sql.py` | Re-scores an `ask` run by running each SQL answer |
| `test_apps.py` | Offline tests: `python3 -m unittest discover -s examples/apps -p 'test_*.py'` |
| `demo/` | `git-demo.sh`, `tickets.csv`, `escalation.txt` and `cloud-reply.txt`; all synthetic, `example.com` addresses only |
