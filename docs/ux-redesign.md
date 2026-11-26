# Dashboard redesign: one task per screen

A plan for a new look and flow for the llm-bench dashboard:

- **Look:** calm and macOS-like, with clear type and glass only on the app's frame.
- **Focus:** one task on screen at a time.
- **Features:** every current feature stays.

It also turns the live demo on slide 6 of the talk ([talk-outline.md](talk-outline.md)) into a straight path through
the app.

**Status: built on the `feature/ux-redesign` branch, not merged.** All five phases are in, in one pass. Where the
build differs from this plan:

- **Screen changes:** a CSS fade and slide instead of the View Transitions API. It works in every browser and doesn't
  fight the chart animations.
- **Count-up:** only on the pick's pass rate, not on the tiles or the live lanes.
- **Quick Look:** opens on click; Space on a selected cell isn't wired.
- **Model builds in History:** shown as a tooltip on the models line, not a popover.
- **Not yet updated:** the README, the talk outline (slide 6 steps) and `examples/apps/README.md` still name the
  old tabs (Saved runs, Tasks → New profile…, Prompt for AI).

**Scope:** the dashboard in `web/` and the offline HTML report, which runs the same code. The three demo apps in
[examples/apps/](../examples/apps/README.md) stay terminal apps.

---

## 1. What the current UI gets wrong

These findings come from the current build at 1440 px wide, in the live app and in a report of the five runs in
`examples/results/`.

| # | Finding | Effect |
|---|---|---|
| 1 | The dashboard is one page of 12 panels plus the tiles, about 5,200 px tall, all with the same weight | No starting point; the task matrix is four screens down |
| 2 | The decision comes second: the Recommendation sits under an 18-row, 11-column leaderboard, and the tiles on top count answers | The page shows data before it says "use this model", the gap roadmap §1 names |
| 3 | On the example runs the Recommendation shows a red **None**. The closest model (86%, 8.1 s) meets the default limits; it fails only on "size unknown", because those runs were made before model records and Ollama wasn't there to supply sizes | A failure is the first answer. On stage this happens if the backup report is built from runs without model records |
| 4 | The filter bar is always open: 7 groups, about 30 chips, with selected chips as solid black pills | The heaviest thing on the page is the least-used control |
| 5 | Clicking a leaderboard row changes charts two screens further down. "Category × level" has its own, separate picker | Cause and effect are out of sight of each other; there are two ways to select |
| 6 | Every panel carries one to three sentences of help | Helpful once, noise after; unreadable on a projector |
| 7 | Flat type scale: body 14 px, headings 15 px, labels 12 px in capitals, tiles 26 px | Weak hierarchy; 12–13 px text can't be read from the back of a room |
| 8 | What the dashboard shows depends on ticks on another tab (Saved runs), and by default on the 12 newest runs | A hidden rule: people can't tell why a model is or isn't there |
| 9 | New run is one long form of 9 groups. Temperature, max tokens and timeout weigh as much as the model choice. The estimate and Start are at the bottom, and the Progress card takes half the width while empty until a run starts | The three choices that matter are buried among six that rarely change |
| 10 | A running benchmark is a scrolling text log | The liveliest moment of the demo looks like a terminal |
| 11 | When Ollama isn't running, the model list shows the raw error (`dial tcp [::1]:11434: connect: connection refused`) | Alarming, with no next step |
| 12 | Task sets (profiles), the talk's central idea, are a dropdown in a corner of the Tasks tab. The level and category editors sit under a 100-row table | The main concept is the hardest to find |
| 13 | Drafting and importing are two dialogs, and a rejected answer key is one line in a list. One rejected task blocks the whole import, so slide 6's "import the rest" means editing the pasted text by hand | The talk's trust moment has no weight, and it breaks the demo's flow |
| 14 | Dialogs are plain boxes over a flat dark backdrop | They work, but have none of the depth asked for |

**What stays:**

- The data palette: validated, and consistent in light and dark.
- The statistics: ranges, ties and the Pareto front.
- Sortable tables and tooltips.
- The offline report and the single binary.

---

## 2. Principles

1. **One question per screen.** Each screen answers one question, with one main visual and one main action.
2. **The answer first, then the evidence.** Results open on "Use X"; the ranking and charts explain why.
3. **The app follows the talk's flow.** Describe → Draft → Validate → Run → Decide (slide 4) is the sidebar's order
   and the path from screen to screen. Each step ends with a button to the next one.
4. **Glass for the frame, solid for data.** The toolbar, sidebar, sheets, popovers and command palette are
   translucent. Charts, tables and heatmaps sit on opaque surfaces, so their colours keep their meaning. This is how
   macOS itself uses translucency.
5. **Help on request.** Help text moves behind an ⓘ on each screen. None of it is deleted.
6. **Nothing lost.** Every current control has a new place ([§7](#7-every-feature-and-its-new-place)), checked before
   each phase is merged.

---

## 3. The new structure

All wireframes are illustrative: the names and numbers in them are examples, not results.

### The app frame

```text
┌───────────────────┬──────────────────────────────────────────────────────────────────┐
│                   │ Which model should I use?   Inbox · 3 runs ▾   Filters 2  ⓘ  ◐  Stage │ toolbar
│ Task sets         ├──────────────────────────────────────────────────────────────────┤
│   Default     100 │ Comparing  ● gemma4:e4b  ● qwen3.5:4b  ● granite4.2:3b   + Add    │
│   Inbox        40 │                                                                  │
│   + New task set  │                                                                  │
│                   │                                                                  │
│ Runs              │                    one screen, one question                      │
│   New run         │                                                                  │
│   ● Running 34/160│                                                                  │
│   History         │                                                                  │
│                   │                                                                  │
│ Results           │                                                                  │
│ ▸ Pick            │                                                                  │
│   Ranking         │                                                                  │
│   Strengths       │                                                                  │
│   Breakdown       │                                                                  │
│   Speed           │                                                                  │
│   Levers          │                                                                  │
│   Answers         │                                                                  │
└───────────────────┴──────────────────────────────────────────────────────────────────┘
  sidebar
```

- **Sidebar:** a macOS-style source list with three groups in flow order. Below 1,100 px it shrinks to icons; on a
  phone it becomes a menu.
- **Toolbar:** the screen's question as its title, then:
  - the **scope**: task set and runs;
  - **Filters**, with a count of the active ones;
  - ⓘ help, the theme switch, and Stage mode.
- **Compare strip:** the compared configurations (up to 6) as coloured tokens, on every screen that uses them.
  "+ Add" opens a checklist. Clicking a row on Ranking still adds or removes one.

### Results: seven screens instead of twelve panels

| Screen | Its title | Main | Also on the screen | Today's panels |
|---|---|---|---|---|
| Pick | Which model should I use? | "Use X" card, with the three limits as sliders | Pareto front as a size × pass-rate chart ("Show as table" keeps today's table); the 5 tiles | Tiles, Recommendation |
| Ranking | How do they rank? | Leaderboard with 5 columns: configuration, pass rate with range, passed, avg time, errors. A Columns menu adds the other 6 | "Most reliably best" note | Leaderboard |
| Strengths | What is each one good at? | Category strength map | Radar of the compared configurations | Category strength map, Strengths by task type |
| Breakdown | Where does it break down? | Difficulty curve | Category × level and failure reasons for one configuration | Difficulty curve, Category × level, Failure reasons |
| Speed | What does accuracy cost in time? | Accuracy vs. time | Generation speed | Accuracy vs. time, Generation speed |
| Levers | Do thinking and examples help? | Both effect tables | Time multipliers | What thinking and examples change |
| Answers | What did they actually answer? | Task matrix | Responses explorer; a cell or row opens Quick Look | Task matrix, Responses |

On Breakdown, the configuration picker lists the compared configurations first and starts on the first one. That
leaves one way to select instead of two.

The Pick screen:

```text
 Which model should I use?

 ┌───────────────────────────────────────────────────────┐   Size ≤       ──●──────────  4 GB
 │ [Use]  granite4.2:3b · off · example                  │   Time ≤       ●────────────  3 s
 │                                                       │   Pass rate ≥  ─────────●───  90%
 │ 91%   range 84–95%  ·  1.2 s per answer  ·  2.2 GB     │   ○ Include cloud models
 └───────────────────────────────────────────────────────┘
   2 other configurations also meet the limits; none is clearly more accurate.

   The real trade-offs (Pareto front)                                    Show as table
   100% ┤                                     ○
        ┤                 ◉ chosen
    80% ┤      ○
        └────────────────────────────────────────────
          2 GB         4 GB         6 GB         8 GB

   Answers analysed 880 · Best accuracy 96% · Fast and nearly as good 8.1 s · Fastest 34 tok/s · Overall 70%
```

### Scope and filters

- **Scope** ("Inbox · 3 runs ▾") opens a popover with two choices:
  - the task set: each one, or "All, side by side";
  - the runs to include: the same ticks as History.

  The label always says what is shown, which makes the hidden "12 newest runs" rule visible.
- **Filters** opens a popover with scoring (strict or lenient), levels, thinking, prompt, categories and "Common tasks
  only". They follow today's rules. Active filters show as tokens in the toolbar ("L6–10 ×", "lenient ×"), like
  Finder's search tokens.
- The "task set was edited between runs" warning becomes a banner under the toolbar, with "Common tasks only" as its
  button.

### New run

One screen in four numbered sections, with a summary bar fixed at the bottom.

```text
 New run

 1  Where      [ This Mac | Cloud ]   Ollama ▾                     ● Connected · 12 models
 2  Models     Filter…                                                        + Add by ID
               ┌───────────────┐ ┌───────────────┐ ┌───────────────┐
               │ ✓ gemma4:e4b  │ │ ✓ qwen3.5:4b  │ │   granite4.2:3b│
               │   6.6 GB      │ │   3.3 GB      │ │   2.2 GB      │
               └───────────────┘ └───────────────┘ └───────────────┘
 3  Tasks      [✓ Inbox · 40 ]  [ Default · 100 ]      Levels  All · 1–5 · 6–10 · L1 … L10
 4  Settings   Thinking [✓ Off | On | Default ]        Prompt [✓ Plain | ✓ Worked example ]
               ▸ More: runs per task, temperature, max tokens, timeout, name,
                       seconds between requests, retries
┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄
 160 requests: 2 models × 1 thinking × 2 prompts × 40 tasks             [ Start run  ⌘↩ ]
```

- Thinking and prompt stay multi-select: several modes or prompts in one run, as today.
- Where shows the server address, API key and "Free models only" only for providers that use them. Pacing moves under
  More.
- The estimate, its warnings (rate limits, daily limits, thinking time) and form errors move to the summary bar.
- A missing server becomes a status with a next step: "Ollama isn't running. Start it with `ollama serve`, then Retry."
  The raw error goes under "Details".
- Coming from a task set ("Run these tasks →"), that set is ticked already.

### Live run

When a run starts, the screen becomes the live view.

```text
 Running "Inbox v1"                                         34 of 160     [ Stop, keep results ]
 ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
 gemma4:e4b · off · plain       ■■■■■■■□■■■■■■□■■■                          88%   2.1 s
 gemma4:e4b · off · example     ■■■■■■■■■■■■□■                              93%   2.3 s
 qwen3.5:4b · off · plain       ■■□                                         67%   1.4 s

 ▸ Log: the latest 200 answers
```

- One lane per configuration. Each answer lands as a cell in the task matrix's colours for pass, fail and error. The
  lane's pass rate and average time update as it fills.
- The server's live `progress` events already carry the model, thinking mode, prompt, task, result and time, so this
  needs no server change.
- Stop, Resume (after errors), the "busy free model" hint and the full log all stay.
- When the run ends, "See results →" opens Pick, scoped to this run.
- Away from this screen, the sidebar shows "● Running 34/160", which replaces the live pill.

### History (was Saved runs)

A list grouped by day, with each run's name, task set, models, pass rate, errors and status.

- Resume and Delete appear on hover.
- Model builds and the task-set fingerprint show in a popover.
- The ticked runs are the Results scope: the same ticks as the scope popover.
- The toolbar has Import JSON, Download HTML report and Open in results.

### Task sets

Each task set is a sidebar item. Its screen:

```text
 Inbox                                         [ Add tasks ]  [ Run these tasks → ]  Export  ⋯
 What does this email want, and by when?                                    System prompt ▸
 [ Tasks | Coverage | Levels and categories ]
 ┌──────────────────────────────────────────────────────────┬──────────────────────────────┐
 │ Search…   Level ▾   Category ▾   Check ▾                  │ inbox-l3-1                   │
 │ inbox-l3-1   L3  Quoted ask      Can you send me the …    │ Level 3 · Quoted ask         │
 │ inbox-l3-2   L3  CC              FYI, the release is …    │ Prompt …                     │
 │ inbox-l4-1   L4  Relative date   Reply by Thursday wi…    │ Check: JSON schema           │
 │ …                                                         │ Gold answer …    ✓ passes    │
 └──────────────────────────────────────────────────────────┴──────────────────────────────┘
                                                               inspector
```

- **Editing a task:** clicking a task opens it in an inspector on the right instead of a dialog, so the list stays in
  view. The fields are the same:
  - id, level, category, prompt and worked example;
  - the check (all 8 types) and the gold answer, with the live check;
  - Save and Save as copy.
- **Coverage** gets its own tab. Clicking a cell, row or column still filters the task list.
- **Levels and categories:** today's two editors, unchanged.
- **⋯ menu:** Rename (name, description, system prompt) and Delete, which moves the set to `profiles/.trash` as today.
- **New task set** opens a sheet with today's fields: name, id, description, system prompt, and "Start with". Its
  choices are empty, the 10 standard categories, a copy of another set, or a task file.

### Add tasks: draft, check and import in one sheet

Prompt for AI and Import become one sheet with four steps. "From a file", or dropping a `.json` on the window, starts
at step 3.

```text
 ┌ Add tasks to Inbox ────────────────────────────────────────────────────────────────┐
 │  ① Brief  ─  ② Copy prompt  ─  ③ Paste reply  ─  ④ Check and import               │
 │                                                                                    │
 │  ┃ ✕ #12  inbox-l4-3                                                               │
 │  ┃   The gold answer fails its own check: <the server's reason>                    │
 │  ┃ ✕ #27  inbox-l2-6                                                               │
 │  ┃   <the server's reason>                                                         │
 │                                                                                    │
 │  37 would be added · 1 would be updated                                            │
 │                                                                                    │
 │  ☑ Leave out the 2 rejected tasks             Merge ◉  Replace ○    [ Import 37 ]  │
 └────────────────────────────────────────────────────────────────────────────────────┘
```

- **Step ①** holds today's Prompt for AI options: levels, categories, how many, id prefix, a new category, notes.
- **Step ④** previews by itself. Rejected tasks come first, each in a red-edged card with its number, id and reason.
  The counts, new categories and levels, overwrites and warnings follow, as in today's report.
- **One server change:** today one rejected task blocks the whole import. "Leave out" needs the import endpoint to
  accept a `skip_invalid=1` flag, which imports the valid tasks and reports the skipped ones.
  - Step ④'s preview always sends the flag, so the rejected tasks and the counts for the rest appear together. Today,
    when any task is rejected, the server returns before it computes the counts.
  - Import stays an explicit click. While any task is rejected, it is enabled only with "Leave out" ticked.
  - Doing this in the browser would mean parsing chat replies with code fences, which the server already does.
  - It's the only Go change in this plan, and it makes slide 6's "import the rest" a single click.

---

## 4. Visual design

### Materials

The base colours are today's `--page` and `--surface`. That way, the palette's neutrals (`--seq-0`, `--grid`,
`--mid`) still match the surfaces they sit on.

| Material | Where | Light | Dark |
|---|---|---|---|
| Backdrop | Behind everything | `--page` with two or three very soft washes of the palette's blue, teal and orange, at about 8% | The same, at about 10% |
| Thin glass | Toolbar, summary bar, compare strip | `--surface` at 65%, `blur(20px) saturate(180%)` | `--surface` at 60%, same blur |
| Thick glass | Sidebar, popovers, sheets, inspector, Quick Look, command palette, toasts | `--surface` at 80%, `blur(30px) saturate(180%)` | `--surface` at 72%, same blur |
| Surface | Cards, tables, charts, heatmaps | `--surface`, opaque | `--surface`, opaque |
| Edges | Glass and cards | 1 px `rgba(0,0,0,.08)`, a 1 px light line along the top, shadow `0 8px 30px rgba(0,0,0,.10)` | 1 px `rgba(255,255,255,.08)`, no top line |

**Rules:**

- **Layers:** at most three glass layers on screen at once (sidebar, toolbar and one overlay). No blur on anything that
  scrolls with the content, and no animated blur radius.
- **Overlays:** sheets, Quick Look and the palette dim the page behind them and blur it slightly (`::backdrop`, 6 px).
- **Radii:** 14 px for sheets and cards, 8 px for controls, fully round for tokens.
- **Fallbacks:** glass becomes opaque `--surface` when the browser has no `backdrop-filter`, or when it reports
  `prefers-reduced-transparency: reduce`. Print has no glass and no backdrop.
- **Safari:** keep `-webkit-backdrop-filter` next to `backdrop-filter` for older versions.

### Type

System fonts only: `-apple-system, BlinkMacSystemFont, system-ui`.

- On a Mac this is SF Pro, whose optical sizes switch by themselves; on Windows it is Segoe UI.
- No web fonts: the report must work offline, and the app is one binary.

| Style | Size / line height | Weight | For |
|---|---|---|---|
| Large title | 34 / 40 | 700 | The screen's question |
| Hero number | 56 / 60 | 600 | The pick's pass rate, live pass rates |
| Title | 22 / 28 | 600 | Card titles, the pick's model name |
| Headline | 17 / 22 | 600 | Section heads, model names in rows |
| Body | 15 / 22 | 400 | Text, tables |
| Control | 14 / 20 | 500 | Buttons, segments, tokens |
| Footnote | 13 / 18 | 400 | Secondary text, help |
| Caption | 12 / 16 | 500 | Chart axes, tags |

**Rules:**

- **Case:** sentence case everywhere; no labels in capitals.
- **Numbers:** tabular figures for every number.
- **Mono:** SF Mono only for task ids, prompts, answers and JSON.
- **Titles:** −0.02 em letter spacing.
- **Units:** sizes in `rem`, so Stage mode can scale the whole page from one value.
- **Charts:** Chart.js gets its font size in `chartDefaults()`; it goes from 12 to 13 px, and to 16 px in Stage mode.

### Colour

- **Data palette:** stays exactly as it is in `app.css`, and so do the variable names Chart.js reads.
- **Accent:** `--accent` stays the palette's blue. It's close to the macOS system blue, and keeping one blue avoids
  confusing the frame with data series 1.
- **Selected states:** a tint (accent at 12%) or a raised segment, instead of solid black pills.
- **"Nothing fits":** amber on Pick, not red. It's an answer, not an error.

### Controls

All built in plain CSS and JS:

- segmented control (single and multi-select)
- switch
- slider with a value label
- popover button with a count
- removable token
- search field
- sheet with steps
- inspector
- toast

### Motion

| What | How | Time |
|---|---|---|
| Changing screens | View Transitions API: a fade plus an 8 px slide; a plain swap where unsupported | 220 ms |
| Sheets and popovers | Grow from their button: scale 0.98 → 1 with a fade | 200 ms |
| Numbers | Count to the new value: the pick, the tiles, live pass rates | 400 ms |
| A new pick | The "Use X" card morphs into the new model | 300 ms |
| Live cells | Each new cell fades in | 120 ms |

One easing curve, `cubic-bezier(.2, .8, .2, 1)`. All motion turns off under `prefers-reduced-motion`.

---

## 5. The moments that land on stage

Ordered by effect on the talk per unit of effort.

1. **The pick, live.**
   - Pick says "Use granite4.2:3b" in large type, with pass rate, range, time per answer and size.
   - The three limits are sliders. Drag one and the pick changes at once: the card morphs and the chosen point moves
     on the Pareto chart. On stage, drag to 4 GB, 3 s and 90% instead of typing into three small fields.
   - When nothing fits, the card is amber and names the closest model and the limit it misses ("over your 3 s by
     5.1 s").
   - The "clearly more accurate within your limits" line stays under the pick.
2. **The live run.** Lanes fill with coloured cells and pass rates tick up, instead of a text log.
3. **The rejected task.** In Add tasks, the rejected answer key is the first thing on screen, in a red-edged card with
   "Leave out" next to it. This shows slide 4's point that an AI drafting tasks makes mistakes too.
4. **Quick Look on a failure.**
   - Click a red cell in the task matrix, or select it and press Space.
   - A glass panel shows the prompt and every configuration's answer, result and reason, as the task detail does
     today.
   - ↑ and ↓ move to the neighbouring task.
5. **Stage mode.** A toolbar button, or `S` when no field has focus.
   - The whole page is 25% larger, and chart text is 16 px.
   - The sidebar and help text are hidden, and tables show their 5 default columns.
   - Glass is less transparent, for projectors that wash out light colours.
   - ← and → step through slide 6's order: Ranking → Strengths → Pick → Answers. The order is one list in `app.js`.
   - It works in the offline report too, which is the stage backup.
6. **⌘K.** A Spotlight-style glass field for two things:
   - jumping to a screen, task set, model or task id;
   - running an action: New run, Add tasks, Stage mode or theme.

   It helps on stage when a target is small.
7. **An app window.** `open -na "Google Chrome" --args --app=http://127.0.0.1:7860` opens the dashboard without tabs
   or an address bar, so it looks like a Mac app. It needs no code; it goes in the stage checklist.

---

## 6. Slide 6, click by click

| Slide 6 step | Today | New |
|---|---|---|
| New profile "Inbox" | Tasks tab → New profile… (top right) | Sidebar: + New task set → sheet |
| Prompt for AI | Tasks → Prompt for AI… | Inbox → Add tasks → ① Brief → ② Copy prompt |
| Paste into Import → Preview | "Paste reply & import" opens a second dialog, which previews | ③ Paste reply; ④ checks by itself |
| Show one task rejected | A line under "Problems" | The red card at the top of ④ |
| Import the rest | Delete the task from the pasted text, preview again, Import | Leave out the rejected tasks → Import |
| New run: three local models, Inbox | New run tab: tick the profile and the models in a long form | Run these tasks → tick 3 model cards → ⌘↩ |
| Leaderboard | Dashboard, below the filters and tiles | Scope: the finished backup run → Stage mode → Ranking |
| Category heatmap | Scroll three screens | → Strengths |
| Recommendation: 4 GB, 3 s, 90% | Type into three small fields | → Pick, drag three sliders |
| Open one failure | Scroll to Responses, search | → Answers, click a red cell |

---

## 7. Every feature and its new place

This list is the acceptance check. Before a phase is merged, every row is tried in the live app and in an exported
report.

**Whole app**

| Feature | Today | New |
|---|---|---|
| Theme: system, light or dark | ☾ button | Toolbar ◐, with the same three-way logic |
| Running-run indicator | Live pill | Sidebar "● Running n/N" |
| A URL per view | `#dashboard`, `#run`, `#runs`, `#tasks` | `#results/pick` and so on; the old hashes still work |
| Report mode | Run and Tasks hidden; a note at the top | Sidebar shows Results and History only; the note goes in ⓘ and History |
| Print | The dashboard panels | Every Results screen in order, without glass |
| Empty state | One line of text | A welcome screen with the three steps and the next action |

**Results**

| Feature | Today | New |
|---|---|---|
| Task-set filter, including "All, side by side" | Profile chips | Scope popover |
| Strict or lenient scoring, with "older runs counted strictly" | Chips | Filters popover |
| Levels, thinking, prompt and category filters | Chips | Filters popover, plus tokens in the toolbar |
| Common tasks only | Chip | Filters popover, and the edited-task-set banner |
| Edited-task-set warning | Yellow note | Banner under the toolbar |
| 5 summary tiles | Top of the dashboard | Pick, under the chart |
| Leaderboard: 11 sortable columns, range bands, "top" and "≈ top" tags, model builds, the "most reliably best" note, the Wilson explanation | Leaderboard panel | Ranking; extra columns from the Columns menu; the explanation in ⓘ |
| Compare up to 6 | Row clicks, chips | Row clicks, compare strip with + Add |
| Recommendation: the limits (size, time, pass rate), include cloud, the pick, the more-accurate alternative, the closest model when none fits, the Pareto table, the unknown-size note | Recommendation panel | Pick: sliders and a switch; the Pareto chart with "Show as table" |
| Radar | Panel | Strengths |
| Difficulty curve | Panel | Breakdown |
| Accuracy vs. time | Panel | Speed |
| Generation speed, with the * note on measured speed | Panel | Speed |
| Category strength map, with tooltips | Panel | Strengths |
| Category × level and its configuration picker | Panel | Breakdown |
| Failure reasons | Panel | Breakdown |
| Effects of thinking and the worked example, with time multipliers | Panel | Levers |
| Task matrix, and its detail on click | Panel | Answers; the detail opens in Quick Look |
| Responses: search, result filter, configuration filter, "more" | Panel | Answers, under the matrix |

**New run and progress**

| Feature | Today | New |
|---|---|---|
| Provider menu with ✓ for keys that are set, and the provider note | Select | Where: This Mac or Cloud, then a menu |
| Server address, API key (for this run only, never saved), Free models only | Fields | Where, shown for the providers that use them |
| Seconds between requests, retries, the pacing note | Fields | More |
| Models: filter, count, sizes, add by ID | Checkbox list | Model cards, filter, + Add by ID |
| Task profiles, several at once, with task counts | Checkbox list | Tasks section, as cards |
| Levels and the presets All, 1–5, 6–10, Just 1 | Chips | The same, in Tasks |
| Thinking: off, on, model default (several at once) | Checkboxes | Multi-select segments |
| Prompt: plain, with worked example (both at once) | Checkboxes | Multi-select segments |
| Runs per task, temperature, max tokens, timeout, name | Fields | More |
| Estimate, its warnings, form errors | Below the form | Summary bar |
| Start run | Button | Summary bar, ⌘↩ |
| Progress: bar, counts, busy hint, Stop, Resume, Open in dashboard, feed | Progress card | Live run view; the feed under Log |

**History**

| Feature | Today | New |
|---|---|---|
| Tick one or all runs | Checkboxes | Checkboxes, the same set as the scope popover |
| Name, "imported" tag, created, provider, profile, models with build details, levels, progress, pass rate, errors, status with its error | Table columns | List rows; the details in a popover |
| Resume (n) and Delete (with confirmation) | Row buttons | Hover actions |
| Import JSON (several files), Download HTML report, Open in dashboard | Card header | Toolbar |

**Task sets**

| Feature | Today | New |
|---|---|---|
| Choose a profile | Dropdown | Sidebar |
| New profile: name, id, description, system prompt, start with | Dialog | Sheet |
| Rename: name, description, system prompt | Dialog | ⋯ → sheet |
| Delete a profile (moved to `.trash`) | Button | ⋯ → Delete |
| Description and system prompt shown | Note | Header; system prompt behind a disclosure |
| New task and the task editor: 8 check types, live check, Save, Save as copy | Dialog | + New task; the inspector |
| Prompt for AI: levels, categories, count, id prefix, new category, notes, copy | Dialog | Add tasks ① and ② |
| Import: paste or file, merge or replace, default level, preview, report | Dialog | Add tasks ③ and ④, plus drag and drop |
| Export JSON | Button | Header |
| Status messages | Note | Toast |
| Coverage, filtering on click | Panel | Coverage tab |
| Task table: search, level, category and check filters, Clear, "used in runs" | Panel | Tasks tab |
| Levels editor: name, description, add, remove when empty | Panel | Levels and categories tab |
| Categories editor: label, description, add, reorder, delete | Panel | Levels and categories tab |

---

## 8. Build constraints

| Constraint | Why | What the plan does |
|---|---|---|
| One CSS file and one JS file, with the same tags | `internal/report/report.go` inlines them by replacing `<link rel="stylesheet" href="app.css">` and `<script src="app.js"></script>`; `report_test.go` and `server_test.go` check this | Keep both files and both tags. No new asset files unless `report.go` learns about them |
| No CDN, web fonts or framework | One binary, an offline report, and the talk's privacy message | Plain JS and CSS; Chart.js stays |
| Element ids | `app.js` (2,270 lines) finds about 90 elements by id | Keep the ids: move elements, don't rename them |
| Charts in hidden screens draw at 0 × 0 | Chart.js measures its container when it draws | Draw a screen when it is shown. This is also faster: today every filter change redraws all 12 panels |
| Chart colours come from CSS variables | `chartDefaults()` and the render functions read `--series-*`, `--seq-*`, `--ink`, `--grid` | Keep those names; add the new tokens next to them |
| `backdrop-filter` is heavy on the GPU | Heatmaps with hundreds of cells and live charts under glass drop frames | Glass on the frame only, three layers at most, no animated blur |
| Theme logic | System, light or dark, through `data-theme` and `data-theme-resolved` | Keep it; define the glass tokens in both themes |
| Test hook | `window.__bench` | Keep it |
| Server and API | The data is all in `/api/info`, `/api/runs`, the live events and the library API | No changes except `skip_invalid` on import ([§3](#add-tasks-draft-check-and-import-in-one-sheet)) |

---

## 9. Phases

Each phase leaves the app working and passing the [§7](#7-every-feature-and-its-new-place) checklist.

| # | Phase | What | Risk | Size | Done when |
|---|---|---|---|---|---|
| 1 | Reskin | Tokens, type scale, materials, controls, dialogs as glass sheets, help behind ⓘ. The layout stays | Low: no logic changes | M | Every screen looks new in light, dark and the report |
| 2 | Frame and screens | Sidebar, toolbar, routes (old hashes kept), 7 Results screens drawn when shown, scope and filter popovers, compare strip | Medium: moving the DOM, chart sizes | L | Each screen draws on its own; a filter change reaches every screen; print shows them all |
| 3 | Run and History | The four-section run screen, connection status, live run view, History list | Medium: the run form has the most wiring (provider presets, keys, estimate) | M | A local run and a cloud run start, stop and resume as before |
| 4 | Task sets | Task sets in the sidebar, tabs, inspector, Add tasks sheet, drag and drop, `skip_invalid` | Medium | M | A rejected answer key can be left out and the rest imported; the editor saves |
| 5 | Stage | Pick with sliders and the Pareto chart, Quick Look, Stage mode, ⌘K, motion | Low to medium: it only adds | M | Slide 6 runs end to end in Stage mode, live and from the report |

If time before the talk is short:

- **1, 2 and 5** carry most of the stage effect.
- **4** makes the build half of slide 6 a straight line.
- **3** can follow.

**Checks for every phase:**

- **Checklist:** every row of [§7](#7-every-feature-and-its-new-place), in the live app and in a report from
  `llm-bench report`.
- **Tests:** `go test ./...`. The server and report tests check the asset tags.
- **Screenshots:** at 1440 × 900 and 1920 × 1080 in light and dark, and at 390 px wide.
- **Console:** no errors in the live app or the report.
- **Projector:** 1920 × 1080 mirrored to a projector or TV, in Stage mode, read from the back of a room.
- **Keyboard only:** every action reachable, focus visible, Esc closes overlays.
- **Fallbacks:** reduced motion, no `backdrop-filter`, and print preview.

---

## 10. Open questions

1. **Sidebar or top tabs?** The plan uses a sidebar, because it carries the flow and the task sets. Top tabs would
   leave more width for the task matrix.
2. **Body text at 15 px or 13 px?** The plan uses 15 px, which reads better on projectors and in tables. 13 px is the
   macOS default.
3. **Colour washes in the backdrop, or plain?** Without them, the glass has nothing to show through it and looks flat
   grey.
4. **Stage order:** slide 6's order (the plan), or Pick first?
5. **The `skip_invalid` server change:** is it acceptable? The alternative is to keep the import all-or-nothing and
   list the tasks to delete from the pasted text.
