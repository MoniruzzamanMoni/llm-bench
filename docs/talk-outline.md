# Talk outline and what it needs from the app

The deck *Open-weight LLMs at work* (17 slides, speaker notes on every slide; full text in
[presentation.md](presentation.md)) is the outline for the talk
to tech teams: PMs, POs, and data science, UI, backend and RAG teams. The flagship is mail check, and document Q&A is
the second focus; [real-tasks.md](real-tasks.md) §2 explains why.

This file maps each slide to what the app must show, so the app work follows from the talk.

The three live demo apps (`gitask`, `ask` and `redact`) are planned in [example-projects.md](example-projects.md) and
built in [examples/apps/](../examples/apps/README.md). The slides don't cover them yet.

A dashboard redesign that turns slide 6 into a straight path through the app, with a Stage mode for the projector, is
planned in [ux-redesign.md](ux-redesign.md).

**Status**

| Mark | Meaning |
|---|---|
| ✅ | Works today |
| 📋 | Needs a task set and a run (content, not code) |
| 🔧 | Would be better with an app change (none is required; see the end) |

---

## Slide by slide

| # | Slide | Message | What the app shows | Status |
|---|---|---|---|---|
| 1 | Cover | Can a free model on your laptop handle your inbox, docs and notes? | — | ✅ |
| 2 | The question | Five daily tasks: mail, summaries, scheduling, templates, docs Q&A. Show of hands | — | ✅ |
| 3 | Why local, why measure | Your data, your task, your laptop | — | ✅ |
| 4 | The tool | Describe → draft → validate → run → decide | Tasks tab, Prompt for AI, Import preview, Run form, Recommendation | ✅ |
| 5 | Flagship: mail check | One email, three traps, the JSON answer and what is checked | Sample task `mail-l3-ask-1` ([real-tasks-samples.json](real-tasks-samples.json)) | ✅ sample exists |
| 6 | Live demo | Build the Inbox test, run it, read it | New profile, Prompt for AI, Import → Preview with a rejected answer key, run, leaderboard with ranges, category heatmap, recommendation, response explorer; offline report as backup | ✅ app · 📋 Inbox set and a finished backup run |
| 7 | Result: mail check | Which model is good enough for the inbox? | Leaderboard, plus the category heatmap for the "deadlines" and "quoted-thread trap" columns | 📋 Inbox set and run · 🔧 per-field accuracy (optional) |
| 8 | Result: docs Q&A | Does it admit what the document doesn't say? | Pass rate per category: grounded, not stated, planted instruction | 📋 Docs Q&A set and run · 🔧 context length (only if contexts are long) |
| 9 | Pattern 1: read vs calculate | Let the model read; let code calculate | Left: measured invoice failures (in `results/`). Right: schedule set with "model calculates" and "model extracts" categories | ✅ left · 📋 right |
| 10 | Pattern 2: fields and templates | Extract the fields; a template writes the document | `json_schema` and heading-order checks (both exist) | 📋 Meeting-notes set |
| 11 | Size vs accuracy | 2.2 GB scores 89%, 8 GB about 8 points more (general tasks) | Measured, Default set | ✅ |
| 12 | Two levers | Worked example: +8 to +12, adding under a second per answer; thinking: +26 to +30 at 8–17× the time | Measured, Default set; the app's effects panel | ✅ |
| 13 | A first task per team | One task, check and size to try per team | — (sizes are guesses, labelled so) | ✅ |
| 14 | Five rules | Text in, JSON out, code calculates, allow "not stated", treat documents as data | — | ✅ |
| 15 | Honest limits | Small samples, one machine, stand-ins until measured, summaries as fields | — | ✅ · update after the runs |
| 16 | Next | Task sets first, then the 7–9B models | [bench-plan-1.md](bench-plan-1.md) | 📋 optional for the talk |
| 17 | Take-home | Measure which model is good enough for your job; start with your inbox | — | ✅ |

**In short:** no slide is blocked by code. Four task sets and their runs block slides 6–10.

---

## Content work, in order

| # | Task set | Fills | Size | Run |
|---|---|---|---|---|
| 1 | **Inbox**: one category per trap (quoted ask, CC, "no need to", relative date, two asks, forwarded mail, automated alert) | Slides 6, 7 | ~40 tasks, levels 1–5 | 3 local models · thinking off · plain and worked example |
| 2 | **Docs Q&A**: grounded, not stated, planted instruction, citation, conflicting versions, answer position | Slide 8 | ~40 tasks, a few chunks each | 3 models · thinking on and off |
| 3 | **Schedule**: the same tasks in two categories, "model calculates" and "model extracts" | Slide 9 | ~30 tasks | 3 models · thinking off |
| 4 | **Meeting notes**: decisions, owners, dates, a reversal, a negation; template fields; heading order | Slide 10 | ~30–40 tasks | 3 models · thinking off |
| 5 | 7–9B models ([bench-plan-1.md](bench-plan-1.md)) | Slide 16 | — | After 1–4 |

Use synthetic or anonymised emails and documents. Never paste real work email into a cloud assistant to draft tasks.

---

## App changes the talk suggests

None is required for the talk. Ranked by how much each one strengthens it:

| Rank | Change | Why, for which slide | Today's workaround | Effort |
|---|---|---|---|---|
| 1 | **Recommendation per task set** when the profile filter is "All, side by side": one row per task set with the smallest model that meets the limits | A "which model for which job" summary for the Q&A or a closing slide. Today the card says "Pick one profile" | Click each profile and note the pick | S |
| 2 | **Context-length setting** (Ollama `num_ctx`) on the run, recorded in the run file, plus a warning when an answer's prompt tokens reach it (prompt tokens are already recorded) | Slide 8: a long document cut off without any error would undermine the docs Q&A result | Keep each task to a few chunks | S–M |
| 3 | **Accuracy per JSON field** (needs_reply, due, from …) next to the pass/fail result | Slide 7: "deadlines are the weak field" as a column, without splitting tasks | One category per trap; or one field per task | M |
| 4 | **`not_contains` and `all_of` checks** | Only if a slide on reply drafts is added ("doesn't promise a refund"), or "no placeholders left" for templates | Leave reply drafts out of the talk | S–M |
| 5 | **`set_equals`, `uniqueItems`, and `const` comparing numbers by value** | Cleaner meeting-notes and template tasks (attendee lists, line items) | Check counts and owners from an `enum` | S |
| 6 | **Draft tasks with a local model** (Prompt for AI answered inside the app) | Fits the privacy message: task drafting never leaves the machine | Synthetic emails with a cloud assistant | M |
| 7 | **LLM-as-judge** (roadmap) | Slide 15 names it as the way to score prose summaries and tone | Score summaries as fields | M |

Outside the app, slide 10 could use a ten-line example script that renders the JSON fields into a Word template
(`docxtpl`). It's optional; the slide describes it without a screenshot.

---

## Before the talk

- Fill the placeholders on the cover and the take-home slide: name, event, date, contact.
- Replace every "—" on slides 7 and 8 and the "to be measured" notes on slides 9 and 10 with run results. Update the
  stand-ins card on slide 15.
- Pre-pull and warm the three models; keep a finished Inbox run and the offline HTML report open as a backup.
