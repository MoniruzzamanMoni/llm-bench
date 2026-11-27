# Plan: "Evaluate by AI", a check scored by a judge model

**Status: plan, not built (2026-11-27).** Asked for in the second dashboard review:
"Bench › New task › Check type › Evaluate by AI, with a section to set the AI (Ollama or cloud) that reads the
response, verifies it and replies pass or fail."

Every check today is code: equals, regex, numeric, JSON keys and so on. Some tasks have no single right string,
for example "summarise this email in one sentence" or "explain why this command is destructive". For those, a
second model (the **judge**) reads the task, what a good answer must do, and the answer, and replies pass or fail
with a reason.

---

## 1. What the user sees

**Task editor (Bench › New task).** The check type list gains **Evaluate by AI**. Choosing it replaces the check
fields with a section of its own:

| Field | What it is |
|---|---|
| What a correct answer must do | The criteria, in plain words: "Names the deadline (Friday) and the deliverable (the Q3 report). One sentence." Required. |
| Reference answer | Optional. A good answer the judge can compare with. It is the task's `gold`. |
| Judge | "The bench's judge (qwen3:8b on This Mac)" by default, or another one for this task only: This Mac / Cloud, the provider, the model. |
| Test | Sends the reference answer (or any text you type) to the judge and shows its verdict and reason. |

**Bench card.** A **Judge** tile: This Mac or Cloud, the provider and the model used by every AI-checked task in
the bench. It's set once, and the task editor picks it up.

**Run setup.** When the chosen benches have AI-checked tasks, a line under the estimate says so:
"12 tasks are judged by qwen3:8b on This Mac: +12 requests per model." It warns when the judge is also one of the
models being tested ("a model judging its own answers tends to pass them").

**Result.** AI-checked answers show the judge's reason where other checks show theirs, marked "judged by
qwen3:8b". Nothing else changes: pass rates, rankings and charts count them like any other check.

---

## 2. Decisions, with the proposed answer

### 2.1 Where the judge is set

**Proposed: per bench, with an optional override per task.** It's the "section to set the AI" asked for, without
choosing a model on every task. The run records which judge was used (§2.6).

The alternatives were a judge per run (changing it would change past results) or per task only (tedious, and
benches end up judged by a mix of models).

### 2.2 The check's shape

```json
{
  "type": "ai",
  "criteria": "Names the deadline (Friday) and the deliverable (the Q3 report). One sentence.",
  "judge": { "provider": "ollama", "model": "qwen3:8b" }
}
```

`judge` is optional and falls back to the bench's judge, stored in the bench's `meta.json` as
`"judge": {"provider", "model"}`. API keys are never stored: cloud judges use the provider's environment variable,
as cloud runs already do.

### 2.3 How the judge is asked

- **System message:** "You grade one answer to one task. Decide only whether it meets the criteria. Reply with
  only a JSON object: {"pass": true or false, "reason": "one short sentence"}."
- **User message:** the task's prompt, the criteria, the reference answer if there is one, and the answer, each
  under its own heading.
- **Settings:** temperature 0, a fixed seed, thinking off, at most 300 tokens, and the run's timeout.
- **The reply** is parsed with the same code as the `json_keys` check, so code fences are allowed.

### 2.4 Where scoring happens

`Check.Evaluate` stays pure and synchronous. In the runner, after the answer comes back, `runOne` calls the judge
when `check.type == "ai"`, through the same provider code (`realProvider`) and the same pacing and retries a run
uses.

- **Judge error or an unreadable reply:** the result is an **error** ("judge: timeout", "judge: no JSON"), not a
  fail. It's left out of pass rates and can be resumed, like any other error.
- **Lenient scoring** gives the same verdict as strict.

### 2.5 The gold answer

Import and the task editor reject a task whose gold fails its own check. A judge can't run at import time, so:

**Proposed:** for `ai` checks, `gold` is optional and isn't checked on import. It's sent to the judge as the
reference answer. **Test** in the task editor is how you check a task, and that does call the judge.

### 2.6 What is stored

- **Each result** gains `judge` (`provider/model`). Its `reason` is the judge's sentence.
- **The run file** records the bench's judge and a version of the judge prompt, so a result can be traced to
  what scored it.
- **The offline report** shows the stored verdicts and recomputes nothing.

### 2.7 Cost and pace

Each AI-checked answer is one more request.

- The run estimate counts these requests.
- A cloud judge follows the same rate limits and retries as a cloud run.
- A local judge shares Ollama with the models being tested, so the run is slower but every number stays honest.
  Judge time isn't counted in the "per answer" time.

### 2.8 The prompts that write tasks

The AI-drafting prompt (Add tasks) and the new bench template both describe the `ai` type, with one rule: "use it
only when no program can check the answer". A bench made mostly of AI-checked tasks is slower and less
repeatable.

---

## 3. Work, by file

| Where | Change |
|---|---|
| `internal/bench/tasks.go` | `Check` gains `Criteria` and `Judge`; `validate` accepts `ai` (criteria required); `Evaluate` returns "needs a judge" for `ai` |
| `internal/bench/library.go` | `checkTask` skips the gold test for `ai`; `Meta` gains `Judge` |
| `internal/bench/judge.go` (new) | the judge prompt, the call and the reply parser |
| `internal/bench/runner.go` | call the judge in `runOne`; record it in `Result` and the run file; count judge requests in the plan |
| `internal/server` | build the judge provider; `POST /api/library/check` calls the judge for `ai`; bench judge in `PUT /api/profiles/{id}` |
| `internal/bench/aiprompt.go` | describe `ai` in `checkTypesText` |
| `web/app.js`, `web/index.html` | the editor's section, the bench's Judge tile, the Run setup line and warning, "judged by" in Result |

**Tests:**

- the judge's reply parsing (fenced, bare, malformed);
- a run with a fake judge: pass, fail, and errors stay errors and can be resumed;
- an `ai` task imports without a gold check;
- the run file records the judge;
- the report renders stored verdicts.

**Size:** medium, about a day. Most of it is the runner and the editor's section.

---

## 4. Decisions needed before building

1. **Where the judge is set:** per bench with an optional per-task override (proposed), per task only, or per
   run?
2. **The default judge for a new bench:** none until you choose one (proposed, so nothing is judged by a model
   you didn't pick), or the first model on This Mac?
3. **The reference answer:** optional and unchecked on import (proposed), or required?
