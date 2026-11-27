# llm-bench: roadmap and presentation plan

Goal: make llm-bench the tool people reach for when they ask **"which local or free model can do *my* task well
enough, on *my* machine?"**, and show with evidence that open-weight models can do real work professionally.

---

## 1. Where the app stands

| Area | What exists today |
|---|---|
| Providers | Ollama, LM Studio, llama.cpp, and free cloud tiers (OpenRouter, Groq, Google, Cerebras, Mistral, GitHub Models, any OpenAI-compatible server) |
| Task sets | Profiles: separate task sets with their own levels and categories; a task editor that checks gold answers live; import/export; an AI prompt builder |
| Runs | Several models × thinking on/off × plain or worked-example prompt × repetitions; resume after errors and rate limits |
| Analysis | Leaderboard, radar by category, difficulty curve, accuracy vs time, speed, heatmaps, effect of thinking and examples, task matrix, response explorer |
| Sharing | Offline HTML report |

The engine is solid. The gaps are about **trust** (are the numbers reliable enough to act on?) and **decisions** (the
app shows data but doesn't yet say "use this model").

---

## 2. What your results already show

All local runs were on an **Apple M4 with 16 GB of RAM**, on the built-in Default profile.

| Model (size on disk) | Setting | Pass rate | Answers | Avg time | Note |
|---|---|---|---|---|---|
| gemma4:12b (8 GB) | model default | **97%** | 110 | 34.7 s | best, slow (8 tok/s) |
| gemma4:e4b (6.6 GB) | model default | **91%** | 120 | 8.7 s | best balance |
| granite4.2:3b (2.2 GB) | model default | **89%** | 100 | 15 s | 98% on levels 1–5, 80% on 6–10 |
| qwen3.5:4b (3.3 GB) | model default | 86% | 100 | 37 s | |
| gemma3:4b (3.4 GB) | model default | 66% | 100 | 0.7 s | fast, no reasoning |
| openai/gpt-oss-20b (Groq, free) | model default | 96% | 30 | 0.5 s | levels 1–3 only |

**Thinking is the biggest lever on hard tasks** (levels 6–10, plain prompt, the same 50 tasks on both sides):

| Model | Thinking off | Thinking on | Time per answer |
|---|---|---|---|
| gemma4:12b | 66% | 92% | 2.6 s → 38 s |
| gemma4:e4b | 60% | 88% | 1.6 s → 12 s |
| granite4.2:3b | 42% | 72% | 0.9 s → 15 s |

**A worked example is the cheap lever** (thinking off, levels 6–10): gemma4:12b 66% → 78%, gemma4:e4b 60% → 72%,
granite4.2:3b 42% → 52%, gemma3:4b 48% → 56%, llama3.2:3b 50% → 52%, at almost no extra time. With 50 answers per cell
the ranges still overlap: a strong hint, not yet proof. (An earlier version of this page said examples help only big
models; that compared different level sets.)

**Caveat before you present these:** with 10 tasks per level, one answer is 10 points. 89 out of 100 has a 95%
range of about 81–94%; 9 out of 10 has a range of about 60–98%. The ranking at the top is not yet statistically
solid, and the built-in tasks are generic, not a real job. Sections 3.1 and 5 fix both.

---

## 3. Improvements

Effort: **S** = a day or less, **M** = a few days, **L** = a week or more.

### 3.1 Make the numbers trustworthy (do these before presenting)

| Idea | Why | Effort |
|---|---|---|
| **Confidence ranges** on every pass rate (Wilson interval), and a "too close to call" marker on the leaderboard | Stops people over-reading a 3-point gap on 10 tasks | S |
| **Task templates**: a task with placeholders (`What is {a} × {b}?`) and a formula for the gold answer, expanded into 20–50 fresh items per run | More items, so tighter ranges; fresh numbers, so models can't have memorised them | M |
| **Repeat at temperature > 0** and show **consistency** (did the model give the same right answer 5 times out of 5?) | For real work, a model that is right 80% of the time but unpredictably is worse than it looks | S (runs exist; add the metric) |
| **Lenient scoring mode**: trim, strip "The answer is", take the last number, then check; report **format compliance** as its own score | Separates "can't do it" from "did it but chatted" | S |
| **Reproducibility record** in each run: Ollama model digest, quantization, parameter size, app version, and a hash of the task set | "gemma4:e4b" changes when you re-pull it; results must say exactly what ran | S |
| **Anchor to a public benchmark**: an optional profile with 100 items from GSM8K and IFEval | Shows your rankings agree with known results, which makes the custom profiles credible | M |

### 3.2 Answer "which model for my task?" (the core usability goal)

| Idea | Why | Effort |
|---|---|---|
| **Task-first wizard**: describe the job → the AI prompt drafts tasks → review and import → pick candidate models → run → a recommendation | Turns four tabs into one guided flow; this is the story you will demo | M |
| **Recommendation card** per profile: "Best under constraints". The user sets limits (RAM ≤ 8 GB, ≤ 5 s per answer, ≥ 90% pass) and gets the cheapest model that meets them, plus the Pareto front | The question people actually ask is "what's the smallest model that is good enough?" | M |
| **Hardware awareness**: read model size, quantization and context length from Ollama (`/api/show`), memory in use (`/api/ps`), load time and time to first token; flag models that won't fit in RAM | Local users choose by what fits their machine | M |
| **Candidate list and one-click pull**: suggest models by size class and task type, and pull them through Ollama's API with a progress bar | Removes the "which tags should I even try?" step | M |
| **A vs B view**: tasks where two models disagree, with both answers side by side | The fastest way to understand *why* one model wins | S |
| **Profile settings**: a system prompt and a prompt template per profile (e.g. "You are a support agent…") | Real deployments always use a system prompt; results without one mislead | S |
| **Input documents**: attach a text file to a task (an invoice, a contract, a log) instead of pasting it into the prompt, with a context-length sweep (1k, 4k, 16k tokens) | Professional tasks are "read this document, then answer"; small models often fail as context grows | M |
| **Native structured output** as a prompt variant: Ollama `format` with a JSON schema, OpenAI `response_format` | Shows how much schema-constrained output improves small models on extraction | S |
| **Real tool calling**: send function schemas and score the function name and arguments | Today's "tool" category is multiple choice; agents need real calls | M |

### 3.3 Score real-world, open-ended work

The current checks need one exact answer. Much professional work (summaries, emails, replies, rewrites) has many
good answers.

| Idea | Why | Effort |
|---|---|---|
| **More check types**: `contains` / `contains_all`, `numeric` with a tolerance, `one_of` (several right answers), `json_schema`, `set_equals` (order-free lists), `max_words` | Covers most extraction and formatting work without hand-written regexes | S–M |
| **LLM-as-judge** with a rubric per task, using a strong local model (or a free cloud one) as the judge; store the judge's reason | Makes open-ended tasks scoreable; local judges keep everything offline | M |
| **Human review mode**: rate answers 1–5 or pass/fail in the response explorer, and use those labels to measure how often the judge agrees | Grounds the judge; human ratings make a strong slide | M |
| **Image tasks** for vision models (you have minicpm-v4.6): attach an image to a task | Opens OCR, receipt and diagram tasks | M |

### 3.4 Everyday usability

| Idea | Why | Effort |
|---|---|---|
| **Run queue**: line up several runs (overnight), with a desktop notification when done | Local benchmarks are slow; let them run unattended | M |
| **Saved run presets** ("my 6 candidates, levels 1–10, thinking on/off") | One click to re-test after pulling new models | S |
| **Regression view**: the same profile and model over time (new version, new quantization) | Answers "did the update make it worse?" | S |
| **"Fix this task" from a failure**: when every model fails the same task, link straight to the editor; it is often the task's fault | Keeps task sets clean | S |
| **Profile gallery**: a public GitHub repo of shared profiles (invoices, support, SQL, legal Q&A), importable by URL | Community growth: people contribute task sets for their field | M |
| **Install in one line**: prebuilt binaries per OS (GoReleaser), Homebrew tap, Docker image | Lowers the barrier for your audience | S–M |
| **Model notes**: free-text notes and tags per model ("good at JSON, verbose") shown in the leaderboard | Captures what the numbers miss | S |

---

## 4. Roadmap

**Now: done (2026-11-14)**
1. ✅ Confidence ranges and a "too close to call" marker
2. ✅ Reproducibility record: model digest, quantization, app version, task-set fingerprint
3. ✅ Lenient scoring and a format-compliance score
4. ✅ Profile system prompt
5. ✅ `contains`, `numeric`, `one_of`, `json_schema` checks
6. ✅ Recommendation card with model-size, time and accuracy limits, plus the Pareto front
7. ✅ Three real profiles for the presentation, in `examples/profiles/`
8. ✅ Three live demo apps for the talk (`gitask`, `ask`, `redact`), each with its own task set, in `examples/apps/`
   ([plan](example-projects.md))

**Next (weeks 3–5): real-world depth**
- Dashboard redesign: one card per job (create a bench, run it, read the result), with a Stage mode for the talk (L)
  ([plan](ux-redesign.md))
- Evaluate by AI: a check scored by a judge model, set per bench (M) ([plan](ai-check.md))
- Task templates (M)
- Hardware awareness and one-click pull (M)
- LLM-as-judge and human review (M)
- Input documents with a context sweep (M)
- Structured-output variant (S)
- Run queue and presets (M)

**Later: reach**
- Real tool calling, image tasks, a public-benchmark anchor profile, the profile gallery, release binaries and Docker,
  a docs site.

---

## 5. The presentation

> **Update (2026-11-15):** for the tech-team audience the talk now centres on mail check and document Q&A. See
> [talk-outline.md](talk-outline.md) and [real-tasks.md](real-tasks.md). The three profiles below remain as worked
> examples.

### Thesis

> "You don't need a paid API for many real tasks. A 3–12B open-weight model on a laptop can do them reliably, if you
> measure which one, with which settings, on your own task. llm-bench makes that measurement take an afternoon."

### Three real profiles to build (with Prompt for AI → review → import)

Pick tasks your audience recognises and that have checkable answers:

| Profile | Example tasks | Check types | What it proves |
|---|---|---|---|
| **Invoice and email extraction** | invoice number, total, due date, vendor from messy text → JSON | `json_keys` with values, `numeric` | small models extract reliably, especially with structured output |
| **Support ticket triage** | category (billing / bug / account), priority, language, sentiment | `equals`, `one_of` | classification is a 3B-model job; it doesn't need a 70B model |
| **Policy or contract Q&A** | yes/no and short answers from a pasted clause | `equals`, `contains` | reasoning over a document; thinking helps; where small models stop |

Aim for 30–50 tasks per profile over 3–5 levels, so pass rates have ranges of about ±10 points or better.

### Storyline (10–12 slides, or a 15-minute talk)

1. **The question**: "Can I use a free local model for X?" Everyone asks it; leaderboards don't answer it for *your* X.
2. **Why public leaderboards aren't enough**: generic tasks, big GPUs, contamination.
3. **The tool**: one Go binary, local and free cloud models, your own task sets. Show the dashboard.
4. **Live: build a task set in 2 minutes**: write the profile description → Prompt for AI → paste the reply → preview
   catches a bad gold answer → import.
5. **Live: run 5–6 local models**: start the run, show answers streaming. Use pre-recorded results if time is short.
6. **Result 1: size vs accuracy**: a 2.2 GB model at about 90% and an 8 GB model at about 97%, on a 16 GB laptop.
7. **Result 2: thinking is the lever**: +26–30 points on hard tasks, at 8–17× the time. Know when to pay for it.
8. **Result 3: one worked example**: +8–12 points for four of five models, at almost no cost; try it before thinking.
9. **The recommendation**: for each real profile, "use model M with settings S: N% at T seconds, fits in R GB".
10. **Honest limits**: where the open models failed (longest documents, hardest levels) and what the ranges are.
11. **Take-home**: the repo, the profile gallery, and how to bring your own task.

### Demo tips

- Pre-pull every model and warm each one up with a 1-task run, so the first answer isn't a cold start.
- Keep a finished run of each profile; open the **offline HTML report** if Wi-Fi or Ollama misbehaves.
- Turn on a profile filter before the talk so the first dashboard view is the clean one-profile view.
- Show one failure in the response explorer; audiences trust tools that show failures.

### Assets to publish alongside

- README with a 30-second GIF of the Prompt for AI → import → run → dashboard flow
- A short blog post: "Which local model should I use for invoice extraction? I measured 8 of them."
- The three profiles in the gallery repo, so others can reproduce your numbers on their own machines

---

## 6. Models worth testing

The field moves every month, so treat this as a starting set, check the Ollama library for newer tags, and let
llm-bench decide.

| Size (fits in) | Installed now | Use for |
|---|---|---|
| ≤ 1 GB (any laptop) | lfm2.5-thinking, tinyllama | baseline, phones and edge devices; expect low scores |
| 2–3.5 GB (8 GB RAM) | granite4.2:3b, granite4.1:3b, llama3.2:3b, ministral-3:3b, phi4-mini, qwen3:4b, qwen3.5:4b, gemma3:4b, qwen2.5-coder:3b | the main contest for "small enough"; qwen2.5-coder for code and SQL profiles |
| 6–8 GB (16 GB RAM) | gemma4:e4b, gemma4:12b | upper bound on your machine |
| vision | minicpm-v4.6:1b | image tasks, once supported |

Free cloud tiers (Groq, Google AI Studio, OpenRouter `:free`) are useful as a **reference ceiling**: "the local 3B
model gets 90% of what a large free cloud model gets, offline and with no data leaving the machine."

Worth adding to the comparison on your 16 GB machine: a 7–9B model at 4-bit quantization from each major family
(Qwen, Llama, Mistral, Gemma), and the same model at two quantizations (for example `q4_K_M` vs `q8_0`) to show
what quantization costs.
