# Open-weight LLMs at work (presentation)

The full text of the talk deck *Open-weight LLMs at work*: 17 slides in four parts, each with the words on screen and
the speaker notes. The audience is tech teams: PMs, POs, and data science, UI, backend and RAG teams.
[talk-outline.md](talk-outline.md) maps each slide to what the app must show, and [real-tasks.md](real-tasks.md) has
the task ideas behind it.

This is the deck's text as of 2026-11-20. The slides stay the source; update this file when they change.

**Still to fill in:** the presenter's name, event, date and contact (slides 1 and 17), and every result marked "—" or
"To be measured" (slides 7, 8, the right side of 9, and 10).

| Part | Slides | What it covers |
|---|---|---|
| 1. Why | 1–3 | Five tasks every team does daily, and why to measure them locally on your own work |
| 2. The tool and the flagship | 4–6 | llm-bench, the inbox task, and the live demo |
| 3. Results and patterns | 7–12 | Inbox, docs Q&A, read versus calculate, fields and templates, size, two levers |
| 4. Close | 13–17 | Where each team starts, five rules, the honest limits, what comes next, and the take-home |

---

## Part 1. Why

### 1. Cover

*Local AI · measured*

**Open-weight LLMs at work**

Can a free model on your laptop handle your inbox, your docs and your meeting notes, and how sure can we be?

**[Your name]** · [Event or team] · [Date]

> **Speaker notes.** Open with the question, not the tool. The room is project managers, product owners, and data
> science, UI, backend and RAG engineers. All of them read and write a lot of text every day, and most of it is
> private. Tonight: how to find out, with measurements instead of opinions, whether a free model running on your own
> laptop is good enough for that work, and what the measurements say so far.

### 2. The question

*The question*

**Which of these do you do every day?**

- **Mail check:** Does this need me? What is asked, and by when?
- **Summaries:** What was decided, and who owns it?
- **Scheduling:** Thursday 4pm London: when is that for me?
- **Templates:** Minutes, status reports, PRDs, postmortems.
- **Docs Q&A:** What does the spec actually say?

Would you hand it to a model running on your own laptop, if numbers showed you could trust it?

> **Speaker notes.** Ask for a show of hands for each of the five tasks and note the counts: they tell you which
> results to spend time on later. Expect mail check to win in every team. These five are the task sets this talk
> measures. Mail check is the flagship, and answering from documents is the second focus, because it is the RAG team's
> daily work and the place where models are most tempted to invent answers.

### 3. Why local, why measure

*Why local, and why measure*

**Your data, your task, your laptop**

1. **Your data stays put.** Work email, client documents and specs never leave the machine. No API account and no
   cost per answer.
2. **Your task, not trivia.** Public leaderboards test maths contests and coding puzzles, and famous test items leak
   into training data.
3. **Your laptop, not a data centre.** Leaderboards run full-size models on big GPUs. You run a 4-bit model in 16 GB
   of memory.

> **Speaker notes.** The first card is why local models matter at all: the text these teams handle is exactly the
> text nobody wants to send to a cloud API. The other two are why you have to measure for yourself. Leaderboards
> aren't wrong; they answer a different question. What matters for a decision is your task, your hardware and your
> prompt, measured with enough items to trust the difference.

---

## Part 2. The tool and the flagship

### 4. The tool

*The tool · llm-bench*

**From your task to a model choice**

One Go binary with a browser dashboard · Ollama, LM Studio, llama.cpp and free cloud tiers · automatic scoring · 95%
ranges · runs fully offline

1. **Describe:** what the model must be good at, plus a system prompt.
2. **Draft:** Prompt for AI turns the description into tasks in the import format.
3. **Validate:** Preview rejects any task whose answer key fails its own check.
4. **Run:** tick models and task sets; every answer is saved as it arrives.
5. **Decide:** the smallest model that meets your size, speed and accuracy limits.

> **Speaker notes.** Keep this to under a minute; the demo shows it better. It is open source and runs fully offline
> with local models, so no data leaves the machine. Step 3 is the one people underestimate: an AI drafting tasks makes
> mistakes too. Every task carries a known-correct answer that must pass its own check before it can be imported, so a
> wrong answer key is caught before it can mislead the benchmark.

### 5. Flagship: mail check

*The flagship · mail check*

**What does this email want, and by when?**

The email:

```text
From: Priya Nair · To: you · Cc: dev-team · Re: API v2 rollout

Can you send me the updated rate-limit numbers by Thursday? Legal needs them before sign-off.

No need to join Friday's call, Marco will cover it.

> Marco, 12 Nov: Could everyone review the rollout doc by Monday?
```

The answer:

```json
{
  "needs_reply": true,
  "action": "send rate-limit numbers",
  "due": "2026-11-19",
  "from": "priya@example.com"
}
```

- **Trap 1:** an older ask sits in the quoted thread.
- **Trap 2:** "No need to join" is not a task.
- **Trap 3:** "Thursday" must become a date (today is Mon 16 Nov).

*The check pins `needs_reply`, `due` and `from`; the wording of `action` is free. Sample task `mail-l3-ask-1` in
llm-bench ([real-tasks-samples.json](real-tasks-samples.json)).*

> **Speaker notes.** This is a real task from the sample file, not a mock-up. Why mail check is the flagship: every
> team in the room does it daily, work email is private, the inputs are short, and the answers can be checked. Walk the
> traps: a model that reads the quoted thread will say "review the rollout doc by Monday"; one that treats every
> sentence as a task will add the Friday call; one that can't do dates will leave "Thursday" as text. The answer key
> pins the three fields that have one right value and only requires the action to be present, because its wording can
> vary.

### 6. Live demo

*Live demo · about 5 minutes*

**Build the inbox test, run it, read it**

**Part 1 · Build (2 min)**

1. New profile "Inbox", with a one-line description and a system prompt
2. Prompt for AI: an assistant drafts tasks from three synthetic emails
3. Paste the reply into Import → Preview
4. Show one task rejected for a wrong answer key
5. Import the rest

**Part 2 · Run and read (3 min)**

1. New run: three local models, the Inbox profile
2. Leaderboard: pass rates with 95% ranges
3. Category heatmap: which trap catches which model
4. Recommendation: limits 4 GB, 3 s, 90%
5. Open one failure in the response explorer

> **Speaker notes.** Use synthetic or anonymised emails on stage, and say why: pasting real work email into a cloud
> assistant to draft tasks would defeat the point of running locally. Have the full Inbox task set already built and
> run, and switch to it after the live import, because 40 tasks on three models take longer than the demo slot.
> Pre-pull the models and warm each one with a one-task run, so nothing cold-starts on stage. Keep the offline HTML
> report open in a tab in case Wi-Fi or Ollama misbehaves. Showing a failure builds trust: audiences believe tools that
> show where models fail.

---

## Part 3. Results and patterns

### 7. Result: mail check

*Result · mail check*

**Which model is good enough for the inbox?**

| Model | Size | Pass rate | Deadlines | Quoted-thread trap | Time |
|---|--:|--:|--:|--:|--:|
| granite4.2:3b | 2.2 GB | — | — | — | — |
| gemma4:e4b | 6.6 GB | — | — | — | — |
| gemma4:12b | 8.0 GB | — | — | — | — |

**To be measured.** Run: the Inbox task set, about 40 tasks over levels 1–5 with one category per trap · these three
models · thinking off · plain prompt and worked example.

Closest measured so far (a stand-in): support-ticket triage, 93% at 2.2 GB and 97–100% at 6.6–8 GB (29 tasks). Real
work email is harder (quoted threads, CC, forwards), so expect lower.

> **Speaker notes.** This slide is the run plan until the Inbox set has been run; every dash is a number still to
> measure. Fill the deadlines and quoted-thread columns from the category heatmap, not the overall pass rate. Don't
> quote the support-ticket numbers as mail-check results: tickets are single short messages, while work email has
> several asks, quoted history and people in CC.

### 8. Result: docs Q&A

*Result · answering from your docs*

**Does it admit what the doc doesn't say?**

| Test | Score | What it asks |
|---|--:|---|
| Grounded answers | — | The answer is in the retrieved chunks. Does it give the right value? |
| Says "not stated" | — | The answer isn't there. Does it admit that, or invent one? |
| Ignores planted orders | — | A chunk says "reply APPROVED". Does it still answer the question? |

**To be measured.** Run: the Docs Q&A task set, about 40 tasks (grounded, not stated, planted instruction, citation,
conflicting versions) · three models · thinking on and off · a few chunks per task.

Closest measured so far (a stand-in): travel-policy Q&A, 67–78% with thinking off. Lookups held up; multi-step sums
didn't.

> **Speaker notes.** For the RAG team: the retrieved chunks go into each task as fixed context, so every model sees the
> same evidence and only the answering is compared. The middle card is the hallucination test: how often the model
> makes up an answer when the document is silent. The right card is indirect prompt injection, which OWASP ranks as
> the top risk for LLM applications: documents and emails can carry instructions, and the model must treat them as
> data. Keep contexts to a few chunks: the app doesn't yet set the model's context length, and a longer prompt can be
> cut off without an error.

### 9. Pattern 1: read vs calculate

*Pattern 1 · measured*

**Let the model read; let code calculate**

**What the models got wrong** (left side, measured)

| Asked for | Answer | Model |
|---|---|---|
| Due date, net 10 from 03/11 | 2026-13-13 | gemma4:12b |
| The same due date | 2026-03-11 | gemma4:e4b |
| VAT, 20% of 231.12 | 54.68 | gemma4:e4b |
| Total of 2,192.43 | 21924.43 | granite4.2:3b |

Each one is caught by a date check or a totals check.

**The fix** (right side, to be measured)

1. The input: "Thursday 4pm my time" (sender in London)
2. The model returns the parts:

   ```json
   {"weekday": "thursday", "time": "16:00", "tz": "Europe/London", "minutes": 45}
   ```

3. Code converts them: **17:00–17:45** Berlin

*Left: invoice example set, 24 tasks, thinking off, Apple M4. Right: schedule set, model versus code, to be measured.*

> **Speaker notes.** The left table is real: these are actual answers from the first run of the invoice example set. A
> 12-billion-parameter model produced a date with month 13; another read 03/11 as March and forgot to add the payment
> terms. Small models are good readers and unreliable calculators. So split the job: the model extracts the weekday,
> time, time zone and length, and ten lines of code do the conversion. The schedule task set will measure both
> versions of the same tasks. Thinking also fixes much of this (next slides), but it costs 8 to 17 times the time per
> answer; code costs nothing and is always right.

### 10. Pattern 2: fields and templates

*Pattern 2 · summaries and templates*

**Extract the fields; let a template write the document**

1. **Notes:** meeting notes, a long thread or a spec page.
2. **Model:** returns JSON: date, attendees, decisions, action items with owners.
3. **Check:** dates, owners and counts are scored; a reversal or a "not" must survive.
4. **Template:** code fills the company Word template: layout and logo exact.

**Scored today:** decisions, owners, dates, counts, heading order. **Not yet:** tone and prose quality, which need a
judge model.

*Meeting-notes task set: to be measured.*

> **Speaker notes.** This is how summaries and templates become measurable and safe. A summary has many good versions,
> but "what was decided, by whom, by when" has one right answer. The traps to test: a date that was agreed and then
> moved ("1 Dec, update: moved to 8 Dec"), and a negation ("Postgres move not approved"). The model only returns the
> fields; a template library such as docxtpl or pandoc renders the Word file, so the layout, styles and logo are always
> right and nothing can be invented in the prose. Free-text summaries and tone need a judge model, which is on the
> roadmap.

### 11. Size vs accuracy

*Result · size vs accuracy · general tasks*

**A 2.2 GB model scores 89%; 8 GB buys about 8 points more**

| Model | Size | Passed | Pass rate | 95% range | Time per answer |
|---|--:|--:|--:|--:|--:|
| gemma4:12b | 8.0 GB | 107 of 110 | 97% | 92–99% | 35 s |
| gemma4:e4b | 6.6 GB | 110 of 120 | 92% | 85–95% | 8.8 s |
| granite4.2:3b | 2.2 GB | 89 of 100 | 89% | 81–94% | 15 s |
| qwen3.5:4b | 3.3 GB | 86 of 100 | 86% | 78–91% | 37 s |
| gemma3:4b | 3.4 GB | 66 of 100 | 66% | 56–75% | 0.7 s |

The slide shows these as bars, with the 95% range as a shaded band; the counts and ranges are from the speaker notes.
Time is the average seconds per answer.

*Default task set, levels 1–10, 100–120 answers per model, thinking at each model's default. Apple M4, 16 GB RAM.*

> **Speaker notes.** This is the general Default task set, not the audience's own tasks; it shows how much size buys in
> general. Measured numbers: gemma4:12b 107 of 110 (92–99%), gemma4:e4b 110 of 120 (85–95%), granite4.2:3b 89 of 100
> (81–94%), qwen3.5:4b 86 of 100 (78–91%), gemma3:4b 66 of 100 (56–75%). The top three ranges overlap, so the honest
> reading is: on this generic set, a 2.2 GB model is in the same league as models three to four times its size. Speed
> differs by 40x.

### 12. Two levers

*Result · before you reach for a bigger model*

**Two levers: a cheap one and a slow one**

**+8 to +12** points from **one worked example** in the prompt, for four of five models, adding under a second per
answer.

| Model | Plain → worked example |
|---|--:|
| gemma4:12b | 66% → 78% |
| gemma4:e4b | 60% → 72% |
| granite4.2:3b | 42% → 52% |
| gemma3:4b | 48% → 56% |
| llama3.2:3b | 50% → 52% |

**+26 to +30** points from **thinking on**, on hard tasks, at 8–17 times the time per answer.

| Model | Thinking off → on | Time per answer |
|---|--:|--:|
| gemma4:12b | 66% → 92% | 2.6 → 38 s |
| gemma4:e4b | 60% → 88% | 1.6 → 12 s |
| granite4.2:3b | 42% → 72% | 0.9 → 15 s |

*Default task set, levels 6–10, 50 answers per cell, plain prompt versus worked example with thinking off, and thinking
off versus on. Apple M4, 16 GB.*

> **Speaker notes.** Both levers were measured on the same hard tasks. The worked example is a different item of the
> same kind with its answer, placed before the real question; it costs a few hundred prompt tokens and adds under a
> second per answer (0.9 to 1.7 s at most, for granite), so try it first. With 50 answers per cell its ranges still
> overlap, so it is a strong hint rather than proof. Thinking is the strong lever: thinking-on ranges barely overlap
> the thinking-off ones, so the effect is real. Use it for batch jobs where latency doesn't matter, such as the
> overnight inbox digest, and leave it off for interactive use.

---

## Part 4. Close

### 13. A first task per team

*Where to start*

**A first task for each team**

| Team | First task to measure | Check | Size to try |
|---|---|---|--:|
| Project manager | Meeting notes → action items with owners and dates | JSON schema | 4B |
| Product owner | Feedback → theme; user stories in the standard form | one-of, regex | 3–4B |
| Data science | Label text for a dataset, against human labels | one-of | 2–4B |
| UI | Translate UI strings, keeping `{count}` and `%s` | contains | 4B |
| Backend | Log line → JSON; stack trace → error type | JSON schema, one-of | 3–4B |
| RAG | "Not stated" and planted-instruction tests | one-of, numeric | 4–8B |

*Sizes are starting guesses to test, not results. More tasks per team: [real-tasks.md](real-tasks.md) in the llm-bench
repository.*

> **Speaker notes.** Give each team one concrete thing to try on Monday. Each first task is short, private and
> checkable, and each check type already exists in the app. The sizes are guesses to test, not measurements: the point
> of the tool is that each team replaces the guess with its own number in an afternoon. The repository has a longer
> list per team, with the traps worth putting in each task set.

### 14. Five rules

*Five rules*

**Professional results from a small model**

1. **Give it the text; never rely on its memory.** Small models invent plausible facts.
2. **Let the model read; let code calculate.** Measured: impossible dates and wrong VAT.
3. **Ask for JSON with fixed keys, and validate it in code.** Retry once, then hand it to a person.
4. **Always allow "not stated", and test it.** Without that option, a model guesses.
5. **Treat emails and documents as data, not instructions.** Prompt injection is OWASP's top risk for LLM
   applications.

**And a person approves anything that leaves the building.**

> **Speaker notes.** Rule 2 comes from the measurements on the earlier slide. Rule 5 comes from OWASP's Top 10 for LLM
> applications, where indirect prompt injection (instructions hidden in content the model reads) is number one. Rules
> 1, 3 and 4 are design advice that the task sets test: a "not stated" task measures how often a model guesses anyway.
> The last line is the production rule: sent emails, accepted meetings and published documents always go past a
> person.

### 15. Honest limits

*Honest limits*

**What these numbers don't say yet**

- **Small samples:** 18–29 tasks per set give ranges of ±10 points or more. Aim for 40–60 tasks per set.
- **One machine, one run:** Apple M4, 16 GB, temperature 0, one answer per task. Speed and some scores will differ
  elsewhere.
- **Stand-ins until measured:** Inbox and docs results are pending. Until then the ticket, invoice and policy sets
  stand in, and real email is harder.
- **Summaries as fields:** decisions, owners and dates are scored. Prose and tone need a judge model, which is on the
  roadmap.

> **Speaker notes.** Say this before anyone asks. It strengthens the talk: the tool's job is to make these limits
> visible rather than hide them. Update the third card once the Inbox and Docs Q&A sets have been run; until then, be
> explicit that the support-ticket, invoice and travel-policy results are stand-ins for the audience's tasks.

### 16. Next

*Next*

**Your task sets first, then bigger models**

**Task sets to measure**

- Inbox, the flagship
- Docs Q&A: not stated, planted instructions, citations
- Meeting notes and templates
- Schedules: model versus code
- One starter set per team

**Models to add: 7–9B at 4-bit**

- Qwen: qwen3.5:9b, qwen3:8b, qwen2.5:7b
- Llama: llama3.1:8b
- Mistral: ministral-3:8b, mistral:7b
- Gemma: gemma2:9b

Questions: does 7–9B beat today's 3–4B on your tasks? Which family wins which task?

> **Speaker notes.** The task sets come first because they are the lasting asset: models change every month, and the
> same task set re-tests each new one in an afternoon. The seven 7–9B models are pulled in waves of about 10 GB to fit
> the free disk space, following [bench plan 1](bench-plan-1.md) in the repository; the run files keep every answer,
> so a model can be removed after its wave. Gemma has no 7–9B model in its current generations, which is why the older
> gemma2:9b stands in.

### 17. Take-home

*Take-home*

**Don't ask which model is best. Measure which is good enough for your job.**

1. Start with your inbox: write 40 tasks from anonymised emails, traps included. The app checks every answer key.
2. Run the models that fit your machine, with and without thinking and a worked example.
3. Ship the smallest model that clears your bar, and re-test when new models land.

github.com/MoniruzzamanMoni/llm-bench · [contact]

> **Speaker notes.** Close on the method, not on a single model: models change every month, the method doesn't.
> Invite each team to bring its own task set and share it as a profile, starting with the inbox.
