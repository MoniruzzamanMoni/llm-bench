# Dashboard redesign: one card per job

The dashboard becomes a stack of focused, interactive cards, styled after the reference card
([Screenshot 2026-11-26 at 5.37.59 PM.png](Screenshot%202026-11-26%20at%205.37.59%E2%80%AFPM.png)). Each card does one
job. The app follows three flows: create a bench, run a bench, read the results. Every current feature stays.

**Status: built on the `feature/ux-redesign` branch (2026-11-26), not merged.** All five phases are in, using the
proposed answers to §11. Where the build differs from this plan:

- **Overlays:** the task editor, Add tasks, Detail (task and model) and ⌘K open as cards on top of the stack, without
  routes of their own.
- **Popover menus:** View options, Columns and the compare "+ Add" stay small menus.
- **Bench card:** wide, because its task table needs the room.
- **Run setup:** More settings is a folded tile inside the card, not a card of its own.
- **Dock:** its centre button is "Create" on New bench, as well as "Start" on Run setup.
- **Not yet updated:** the README, the talk outline and `examples/apps/README.md` still name the old tabs.

After the first review (2026-11-27):

- **More room to scroll:** a slimmer header and a one-row dock (icon and label side by side, 54 px instead of 88 px),
  and a taller card. The scrolling body gained 70–117 px, depending on the screen.
- **Home:** the eyebrow is the app's name, "LLM Bench", with the Ollama status beside it. The week strip and its tiles
  are gone. In their place:
  - four numbers: benches (and tasks), runs (and the last one), models tested (and answers), and the pass rate;
  - "Best on <bench>": the top five models by pass rate on one bench, with passed and failed counts and a bar. The bench
    is the newest run's, with chips to switch. Models with under a quarter of the most-tested model's answers (and
    under 10) are left out, and the card says how many. "See the full ranking →" opens Result on every run of that bench;
  - a tile for the run in progress, or "Run the built-in Default bench" when there are no runs.
- **Benches:** titled "Manage your benches." **Create new bench** and **Import bench…** are buttons above the list,
  not tiles in it. Import reads an exported task file (or an AI reply), fills New bench with its name, description,
  system prompt and tasks, gives it an unused id, and waits for Create.
- **Run setup:** **Where** (This Mac or Cloud, the provider, its address and key) is an open tile at the top, above the
  levels. Each visit starts on This Mac; Cloud remembers its last provider.

After the second review (2026-11-27):

- **The stack:** every card in it takes the top card's size, and the cards behind are no longer scaled down.
  They line up with the top card and show only as a strip above it.
- **Home:** "LLM Bench" is in the accent colour (`--sel`, terracotta).
- **Run setup:** the order is levels, Where, then models.
- **Custom view and Choose models:** the count and Next / Show result sit in a bar pinned above the dock.
- **Benches:**
  - **Copy prompt template** copies a prompt (`GET /api/bench-prompt`) that has an AI assistant write a whole bench
    (profile, categories, levels, tasks) in the format Import bench reads. When the clipboard isn't available
    (on a LAN address, say), the template opens in a dialog instead.
  - Import bench also reads an AI reply saved as text: the first fenced json block.
  - When some tasks fail their own check, New bench offers "Create without the N rejected tasks"
    (`skip_invalid` on `POST /api/profiles`).
  - The empty `json-output` bench was moved to `profiles/.trash`, and `examples/profiles/git-helper.json` (the
    gitask app's bench) was imported as `git-helper`.
- **Evaluate by AI** (a check scored by a judge model) is planned in [ai-check.md](ai-check.md), not built.

After the third review (2026-12-13, branch `feature/ux-polish`):

- **Colour schemes:** More → Colour scheme offers LLM Bench's own (the default) and the 15 MoniForge schemes from
  moniforge.com and tools.moniforge.com, each in light and dark. Only the frame colours change; the layout and the data
  colours (series, heat-map ramps) stay as they are. `scripts/make-schemes.py` generates the blocks in `app.css`.
- **Result title:** Pick keeps the verdict ("Use gemma4:e4b."); every other tab shows the question it answers.
- **Pick:** until the user moves a limit, the pass-rate and time limits start from the data (about 10 points under the
  best pass rate, and the typical time of the models that reach it), so the first visit names a model. A local model
  with an unknown size is no longer ruled out; it shows "size unknown" and stays off the trade-off chart.
- **Home:** "Best on" says the scores combine every setting of a model, and its bars use the ranking's blue.
- **Run setup:** numbered steps in the order the choices depend on each other: 1 Bench, 2 Levels, 3 Where, 4 Models.
  Range presets the bench can't use (6–10 on a 3-level bench) are hidden.
- **Polish:** the strength map hides categories no shown run has; runs and configurations show a pass-rate ring instead
  of initials; a run's time sits under its pass rate; the dock's centre button says "Run".
- **Phone:** the dock has small labels; on Result, Stage steps aside and the tabs and comparison chips scroll on one line.

[design-system.md](design-system.md), the analysis of an earlier reference, is superseded by §1.

**Words:**

- A **bench** is what the code calls a task set or profile: its levels, categories and tasks.
- A **run** is one benchmark run.
- A **result** is one or more runs viewed together.

---

## 1. The reference card

### What makes it work

1. **One card, one job.**
   - An eyebrow line, a calm title, one strip, two or three tiles and a dock.
   - Nothing else is on screen.
2. **Layers by tone, not lines.**
   - The page is sage. The card is warm ivory, and the tiles are inset a shade darker.
   - There are no borders and no dividers. One soft shadow lifts the card.
3. **Quiet type.**
   - Medium weights, not bold.
   - Capitals only for the small eyebrow and the strip labels.
4. **One warm accent.** Terracotta marks the one selected thing (today, in the reference). Dark forest marks the one
   main action (the "+").
5. **A dock inside the card.** A white pill with four tabs and a dark centre action.

### Anatomy, used on every card

```text
╭────────────────────────────────────────────────────────────────╮
│ EYEBROW · MUTED CAPITALS                         [top-right]   │  context slot: status, menu or Stage
│ Title, medium weight.                                          │
│ ╭────────────────────────────────────────────────────────────╮ │
│ │ STRIP: a row of choices, the current one in terracotta     │ │  levels, days, tabs, progress
│ ╰────────────────────────────────────────────────────────────╯ │
│ ╭────────────────────────────────────────────────────────────╮ │
│ │ (icon)  Tile title                                    ···  │ │  one thing per tile; ··· = its actions
│ │         subtitle · detail                                  │ │
│ ╰────────────────────────────────────────────────────────────╯ │
│ ╭────────────────────────────────────────────────────────────╮ │
│ │ ( Home )  Benches   (    +    )   Results    More          │ │  dock: white pill, dark centre action
│ ╰────────────────────────────────────────────────────────────╯ │
╰────────────────────────────────────────────────────────────────╯
```

### Tokens

The colours below are sampled from the reference. Where the reference fails contrast, the token is the corrected
value, and the sample stays only for decoration.

| Token | Reference | Use | Notes |
|---|---|---|---|
| `--page` | `#E9EBE5` → `#E2E4DE` | page background, a gentle vertical gradient | |
| `--card` | `#FAF9F4` | card surface | |
| `--tile` | `#EEEFE8` | inset strip and list tiles | |
| `--tile-icon` | `#E0E3D6` | icon circles | |
| `--ink` | `#2B382E` | titles, values | 11.7:1 on the card |
| `--muted` | `#7D7F77`–`#85877F` | eyebrow, subtitles | 3.1:1 on tiles. **Use `#6B6D66`** (4.5:1) |
| `--dock` | `#FFFFFF` | dock pill | |
| `--dock-on` | `#EEF0EA` | active dock tab | |
| `--dock-label` | `#9A9A9A` | dock labels | 2.8:1. **Use `#767676`** (4.5:1) |
| `--primary` | `#36463B` | the centre action, primary buttons | white on it: 10:1 |
| `--accent` | `#AF8166` | selected marker as decoration | white text on it: 3.4:1, fails |
| `--accent-strong` | — | **selected fill with white text** (strip circle, chips) | `#8E6450`: white 5.1:1; as text on the card 4.9:1 |

**Shape and space**, measured on the reference card (753 × 745 px):

| | Value |
|---|---|
| Card radius | 48 px (40 px on compact cards) |
| Card padding | 48 px (32 px below 760 px) |
| Tile radius | 24 px |
| Tile padding | 24 px |
| Gap between tiles | 24 px |
| Icon circle | 60 px |
| Dock | 92 px tall, a full-round pill with 10 px padding; inner tabs 72 px tall, 28 px radius |
| Card shadow | `0 30px 60px rgba(43, 56, 46, 0.10), 0 2px 6px rgba(43, 56, 46, 0.05)` |

**Type** (system fonts only, so the app works offline; SF Pro on a Mac):

| Style | Size | Weight |
|---|---|---|
| Eyebrow | 13 px, capitals, 0.04 em letter spacing | 500, muted |
| Title | 30 px, −0.01 em | 500 |
| Tile title | 20 px | 500 |
| Tile subtitle | 15 px | 400, muted |
| Strip label | 12 px capitals / 18 px number | 500 |
| Dock label | 11 px | 500 |
| Data (tables, charts) | 13–14 px, tabular figures | 400–500 |

**Dark mode** isn't shown in the reference. Proposed tokens, to be checked with the palette validator before shipping:

- page `#131713`, card `#1B201C`, tile `#242A25`, icon circle `#2D352F`;
- ink `#E7EBE3`, muted `#A2A79E`;
- primary: a light sage `#DCE5DA` with ink text;
- selected fill: `#C08A6C` with dark ink text.

### What changes from earlier versions

- **No glass.**
  - The reference is matte, so the frame drops the blur.
  - The layered look comes from the card stack instead ([§2](#2-how-the-app-works)).
  - This is a decision for you ([§11](#11-open-questions)).
- **Data colours stay as they are.**
  - The validated categorical palette and the blue heatmap ramp sit inside ivory tiles.
  - Moving the ramp to forest green means re-validating it, not eyeballing it.

---

## 2. How the app works

**A stack of cards.**

- Going forward pushes a card; going back pops one.
- The card underneath stays visible: offset 14 px up, scaled to 96%, faded to 60%. Up to two parent cards peek out.
  This is the "layered" look.
- **Back:** the eyebrow doubles as a back link ("‹ Benches"), and Esc goes back.
- **Done:** buttons jump to a named card, not just one step back. Create bench ends on **Benches**; a run ends on
  **Result**.
- **Motion:**
  - a pushed card rises 24 px and fades in, over 240 ms;
  - a popped card sinks;
  - none of it plays under reduced motion.

**The dock** sits at the bottom of every regular card:

| Tab | Opens |
|---|---|
| Home | Home card |
| Benches | Benches card |
| **＋ (dark centre)** | **Run setup**. While a run is going, it shows a progress ring and opens **Running** |
| Results | Runs card |
| More | More card: theme, Stage mode, help, ⌘K, import a run file |

**Card sizes:**

| Size | Width | Used by |
|---|---|---|
| Compact | 560 px | confirmations, Add a level |
| Regular | 760 px (the reference) | Home, Benches, New bench, Level n, Bench, Run setup, Running, Runs, Custom view, Choose models, More |
| Wide | min(1240 px, 100 vw − 64 px) | **Result** and **Detail**, because a leaderboard, task matrix or heatmap can't fit in 760 px |

**Fixed height:**

- A card is at most the screen height minus 64 px.
- The header and the dock stay pinned, and only the body between them scrolls.
- The page itself never scrolls.
- Below 760 px wide, a card fills the screen like a phone app.

**Routes:**

| Card | Route |
|---|---|
| Home | `#home` |
| Benches | `#benches` |
| New bench | `#benches/new` |
| Bench | `#bench/<id>` |
| Level n | `#bench/<id>/level/<n>` |
| Run setup | `#run` |
| Running | `#running/<run id>` |
| Runs | `#results` |
| Custom view | `#results/custom` |
| Choose models | `#results/models` |
| Result | `#result/<run ids>/<tab>` |
| Detail | `#detail/<kind>/<id>` |

A refresh lands on the same card. The old links (`#dashboard`, `#run`, `#runs`, `#tasks`) still work.

---

## 3. The flows

```text
Home ─┬─ Benches ─┬─ New bench ── Level 1 ── Level 2 … Level N ── Done ─┐
      │           │                  │ Add a task · Import · Draft with AI
      │           ├─ Bench ── Level n · Add tasks · Levels & categories   │
      │           └──────────────────────────────── ◄─────────────────────┘  (Done returns to Benches)
      ├─ ＋ Run setup ── Running ── Result
      └─ Results (Runs) ─┬─ Result (one run)
                         └─ Custom view ── Choose models ── Result
Result ── tabs: Pick · Ranking · Graphs · Answers ── Detail (one task or one model)
```

### 3.1 Create a bench

| Card | Job | Shows | Actions | API | Next · Back |
|---|---|---|---|---|---|
| **Benches** | List benches; start a new one | "BENCHES · 3", "Your benches."; a **Create new bench** tile first, then one tile per bench: name, "40 tasks · 5 levels · 7 categories" | Tap a bench → Bench. Its ··· menu: Run, Add tasks, Export, Rename, Delete | `GET /api/profiles` | Back → Home |
| **New bench** | Name it and give it a shape | Name, description (the AI's brief), number of levels (1–20, default 5), number of categories (default 3) with one name field per category. Under "More": the id (from the name), system prompt, and a start option: empty, standard categories, copy of a bench, or import a file | **Create** | one `POST /api/profiles` with a bundle `{categories, levels, tasks: []}`. It's atomic: the server builds the bench in a temporary folder and moves it into place only when every part succeeded | Next → Level 1 · Back → Benches |
| **Level n** | Fill one level | "INBOX · LEVEL 2 OF 5", the level's name; **level strip** L1…L5 with task counts, the current level in terracotta; one tile per category with its task count, expanding to its tasks | **Add a task** → Task editor. **Import for this level** → Add tasks at ③. **Draft with AI** → Add tasks at ①. **Next level →**. **Done** | `GET /api/library`, `POST /api/library/tasks`, import with `level=n&skip_invalid=1`, `POST /api/library/ai-prompt` | Done → **Benches** (as asked) · Back → previous level or Bench |
| **Bench** | Look after one bench | Level strip with counts; coverage (category × level) in a tile; description and system prompt | Edit level n → Level n. **Add tasks** (whole bench) → Add tasks. **Run this bench** → Run setup, with the bench ticked. Levels & categories. Export. Rename. Delete | library and profile APIs | Back → Benches |
| Task editor | Edit one task | Today's editor: id, level, category, prompt, all 8 check types, gold answer with live check, try an answer, worked example, used-in-runs warning | Save, Save as new, Duplicate, Delete | `POST` / `PUT` / `DELETE /api/library/tasks` | Back → Level n |
| Add tasks | Draft, check, import | ① brief → ② copy prompt → ③ paste reply → ④ check, with rejected tasks first in red cards and "Leave out" (from the branch) | Import | `ai-prompt`, `import` with `skip_invalid` | Done → the card that opened it |
| Levels & categories | Rename, describe, reorder, add, delete | today's two editors | — | `PUT` / `DELETE` levels and categories | Back → Bench |

**Edge cases:**

- **No `-profiles` folder:** Create is disabled, and the tile says why.
- **The built-in Default bench:** read-only until its first edit, as today. The tile says so.

### 3.2 Run a bench

| Card | Job | Shows | Actions | API | Next · Back |
|---|---|---|---|---|---|
| **Run setup** | Choose what to run | "RUN · INBOX", "Pick models and settings."; top right: the provider and its status ("Ollama ●"); **level strip** (multi-select, with presets All / 1–5 / 6–10); tiles: bench, models (cards to tick, with size and a filter), thinking (Off / On / Default, several allowed), prompt (Plain / Worked example, both allowed), "More settings" | **Start** (the dock's centre pill becomes Start, ⌘↩), with the request count and estimate beside it | `GET /api/models`, `POST /api/runs` | Next → Running · Back → wherever it was opened from |
| Provider | Where models run | This Mac / Cloud; provider; server address; API key (this run only, never saved); free models only; a status with Retry in place of raw errors | — | `GET /api/info`, `GET /api/models` | Back → Run setup |
| More settings | Rarely changed options | runs per task, temperature, max tokens, timeout, run name, seconds between requests, retries | — | — | Back → Run setup |
| **Running** | Watch one run | "RUNNING · INBOX V1", "34 of 160 answers."; strip: the progress bar; one tile per configuration with its live cells, pass rate and average time (the branch's lanes); a log tile | Stop (keeps results). Resume, when requests failed | `GET /api/events`, cancel, resume | Done → **Result** (button and toast) · Back → Home; the run continues, and the dock's ＋ shows its progress |

### 3.3 Results

| Card | Job | Shows | Actions | API | Next · Back |
|---|---|---|---|---|---|
| **Runs** | Choose what to look at | "RESULTS", "Your runs."; a **Custom view** tile first; runs grouped TODAY / YESTERDAY: name, bench, models, levels, pass rate, status | Tap a run → Result. ··· on a run: Resume, Delete, Download report. Top-right ···: Import run file, report of the ticked runs | `GET /api/runs`, `DELETE`, resume, `/api/report`, `/api/import` | Back → Home |
| **Custom view** | Combine runs | runs to tick (multi-select), filtered by bench; the bench to show (or "All, side by side") | **Next** | — | Next → Choose models · Back → Runs |
| **Choose models** | Choose the configurations | one tile per configuration (model · thinking · prompt) with its pass rate. Tick to include; star to compare (up to 6, coloured) | **Show result** | client-side (new: excluding a configuration is a filter the app doesn't have today) | Next → Result · Back → Custom view |
| **Result** (wide) | Answer "which model?" for one selection | eyebrow "RESULT · INBOX · 3 RUNS"; the title is the answer: **"Use granite4.2:3b."**; the strip is the **tabs**; the compare chips; top right: View options and Stage | tabs below | — | Back → whatever opened it |
| View options | Filter the result | strict / lenient; levels; categories; thinking; prompt; common tasks only | — | — | Back → Result |
| **Detail** (wide) | One task, or one model | **task:** the prompt, the check, every configuration's answer, result and time; ↑/↓ to the next task (the branch's Quick Look). **Model:** category × level, failure reasons, its answers | — | — | Back → Result |

**Result tabs:**

| Tab | Contents |
|---|---|
| **Pick** | the "Use X" card, the size / time / pass-rate sliders, the Pareto chart with "Show as table", the 5 summary numbers |
| **Ranking** | the leaderboard: 5 columns plus a Columns menu, ranges, top and ≈ top tags, sorting; tap a row to compare |
| **Graphs** | a second, smaller switch: Strengths (heatmap and radar) · Difficulty (curve) · Speed (accuracy vs time, tokens per second) · Levers (thinking and example effects) |
| **Answers** | the **individual performance list**: one tile per configuration (pass rate, time, errors) → Detail (model). Then the task matrix and the searchable responses → Detail (task) |

### Home and More

| Card | Job | Shows | Actions |
|---|---|---|---|
| **Home** | Where am I, and what's next | the date; "Your benches, in focus."; top right: provider status; **this week's strip** with a dot under each day that has runs (tap a day to list them); at most three tiles: the latest pick ("Use granite4.2:3b · Inbox · 91%"), the run in progress or the last run, and the benches count | each tile opens its card. Empty state: "Create your first bench" and "Run the built-in Default bench" |
| More | Settings and app-wide actions | theme, Stage mode, show help, ⌘K, import a run file, app version, offline note | — |

---

## 4. Wireframes

```text
HOME                                                       BENCHES
╭──────────────────────────────────────────────╮           ╭──────────────────────────────────────────────╮
│ THURSDAY, 26 NOVEMBER              ● Ollama  │           │ ‹ HOME · BENCHES · 3                     ··· │
│ Your benches, in focus.                      │           │ Your benches.                                │
│ ╭──────────────────────────────────────────╮ │           │ ╭──────────────────────────────────────────╮ │
│ │ MON  TUE  WED  THU  FRI  SAT  SUN        │ │           │ │ ( ＋ )  Create new bench                 │ │
│ │  23   24   25  (26)  27   28   29        │ │           │ │        name it, set levels and categories│ │
│ │       •    •    •                        │ │           │ ╰──────────────────────────────────────────╯ │
│ ╰──────────────────────────────────────────╯ │           │ ╭──────────────────────────────────────────╮ │
│ ╭──────────────────────────────────────────╮ │           │ │ ( ≡ )  Inbox                         ··· │ │
│ │ ( ★ )  Use granite4.2:3b             ··· │ │           │ │        40 tasks · 5 levels · 7 categories│ │
│ │        Inbox · 91% · 1.2 s · 2.2 GB      │ │           │ ╰──────────────────────────────────────────╯ │
│ ╰──────────────────────────────────────────╯ │           │ ╭──────────────────────────────────────────╮ │
│ ╭──────────────────────────────────────────╮ │           │ │ ( ≡ )  Default                       ··· │ │
│ │ ( ▶ )  Inbox v1 is running           ··· │ │           │ │        100 tasks · 10 levels · built-in  │ │
│ │        34 of 160 answers · 3 models      │ │           │ ╰──────────────────────────────────────────╯ │
│ ╰──────────────────────────────────────────╯ │           │ ╭──────────────────────────────────────────╮ │
│ │(Home) Benches  (  ＋  )  Results   More  │ │           │ │ Home (Benches) (  ＋  )  Results   More │ │
╰──────────────────────────────────────────────╯           ╰──────────────────────────────────────────────╯

NEW BENCH                                                  LEVEL n
╭──────────────────────────────────────────────╮           ╭──────────────────────────────────────────────╮
│ ‹ BENCHES · NEW BENCH                        │           │ ‹ INBOX · LEVEL 2 OF 5                   ··· │
│ Give it a name and a shape.                  │           │ Level 2: quoted asks.                        │
│ ╭──────────────────────────────────────────╮ │           │ ╭──────────────────────────────────────────╮ │
│ │ Name         [ Inbox                   ] │ │           │ │  L1   (L2)   L3    L4    L5              │ │
│ │ What should models be good at?           │ │           │ │   8     6     0     0     0   tasks      │ │
│ │ [ Read a work email and say what it… ]   │ │           │ ╰──────────────────────────────────────────╯ │
│ ╰──────────────────────────────────────────╯ │           │ ╭──────────────────────────────────────────╮ │
│ ╭──────────────────────────────────────────╮ │           │ │ ( ◇ )  Quoted ask · 3 tasks          ··· │ │
│ │ Levels         ( − )  5  ( ＋ )          │ │           │ │ ( ◇ )  Relative date · 2 tasks       ··· │ │
│ │ Categories     ( − )  3  ( ＋ )          │ │           │ │ ( ◇ )  CC · 1 task                   ··· │ │
│ │  [ Quoted ask ] [ Relative date ] [ CC ] │ │           │ ╰──────────────────────────────────────────╯ │
│ ╰──────────────────────────────────────────╯ │           │  ＋ Add a task   ⇪ Import for L2   ✦ Draft   │
│ ▸ More: id, system prompt, start from…       │           │                     [ Next level → ] [Done]  │
│                              [ Create → ]    │           │ │ Home (Benches) (  ＋  )  Results   More │ │
╰──────────────────────────────────────────────╯           ╰──────────────────────────────────────────────╯

RUN SETUP                                                  RUNNING
╭──────────────────────────────────────────────╮           ╭──────────────────────────────────────────────╮
│ ‹ HOME · RUN · INBOX               Ollama ●  │           │ ‹ HOME · RUNNING · INBOX V1                  │
│ Pick models and settings.                    │           │ 34 of 160 answers.                           │
│ ╭──────────────────────────────────────────╮ │           │ ╭──────────────────────────────────────────╮ │
│ │ (L1)  (L2)  (L3)  (L4)  (L5)   All 1–5   │ │           │ │ ████████████░░░░░░░░░░░░░░░░░░░  21%     │ │
│ ╰──────────────────────────────────────────╯ │           │ ╰──────────────────────────────────────────╯ │
│ ╭──────────────────────────────────────────╮ │           │ ╭──────────────────────────────────────────╮ │
│ │ ( ◉ ) Models · 3 ticked               ›  │ │           │ │ ( ◔ ) gemma4:e4b · off · plain    88%    │ │
│ │       gemma4:e4b, qwen3.5:4b, granite…   │ │           │ │       ■■■■■■■□■■■■■■□■■           2.1 s  │ │
│ ╰──────────────────────────────────────────╯ │           │ │ ( ◔ ) qwen3.5:4b · off · plain    67%    │ │
│ │ Thinking [✓Off| On |Default]             │ │           │ │       ■■□■■                       1.4 s  │ │
│ │ Prompt   [✓Plain|✓Worked example]        │ │           │ ╰──────────────────────────────────────────╯ │
│ │ ( ⋯ ) More settings                   ›  │ │           │  [ Stop, keep results ]                      │
│ 160 requests · 3 models × 2 prompts × 40     │           │                                              │
│ │ Home  Benches  ( ▶ Start ⌘↩ ) Results    │ │           │ │ Home  Benches  ( ◔ 34/160 ) Results More │ │
╰──────────────────────────────────────────────╯           ╰──────────────────────────────────────────────╯

RESULT (wide)
╭────────────────────────────────────────────────────────────────────────────────────────────────╮
│ ‹ RUNS · RESULT · INBOX · 3 RUNS                                         View options   Stage  │
│ Use granite4.2:3b.                                                                             │
│ ╭────────────────────────────────────────────────────────────────────────────────────────────╮ │
│ │  (Pick)     Ranking     Graphs     Answers                                                 │ │
│ ╰────────────────────────────────────────────────────────────────────────────────────────────╯ │
│  ● gemma4:e4b  ● qwen3.5:4b  ● granite4.2:3b   + Compare                                       │
│ ╭───────────────────────────────────────────────────────────╮ ╭──────────────────────────────╮ │
│ │ USE  granite4.2:3b · thinking off · worked example        │ │ Your limits                  │ │
│ │ 91%   1.2 s per answer   2.2 GB   120 answers             │ │ Size ≤ ──●──────── 4 GB      │ │
│ ╰───────────────────────────────────────────────────────────╯ │ Time ≤ ●────────── 3 s       │ │
│ ╭───────────────────────────────────────────────────────────╮ │ Pass ≥ ───────●─── 90%       │ │
│ │ The real trade-offs (Pareto chart)          Show as table │ ╰──────────────────────────────╯ │
│ ╰───────────────────────────────────────────────────────────╯                                  │
│ │ Home   Benches   (  ＋  )   Results   More                                                 │ │
╰────────────────────────────────────────────────────────────────────────────────────────────────╯
```

---

## 5. Tensions, resolved

| Tension | Resolution |
|---|---|
| Wide data in a 760 px card | Result and Detail use the wide card. Tables and the task matrix scroll sideways inside their tile; the leaderboard shows 5 columns by default |
| Level by level against the talk's 2-minute demo | Both paths. Level n is for careful building. The whole-bench **Add tasks** (on Bench and in Benches' ··· menu) drafts and imports every level at once; slide 6 uses it |
| "Number of categories" needs names | The count makes that many name fields; ids are slugged from the names. One atomic create call ([§3.1](#31-create-a-bench)) |
| Fixed height against long lists | The card body scrolls; the header and dock stay pinned; the page never scrolls |
| Matte reference against the earlier "glass" request | Depth comes from the stack (parent cards peek behind) and from tone steps. Glass is dropped unless you want a frosted dock ([§11](#11-open-questions)) |
| Static report (no server) | Its card set is Home (report summary) → Runs → Result → Detail. No Benches, no ＋; the dock shows Home · Results · More |

---

## 6. Every feature and its card

This is the acceptance check. Before a phase is merged, every row is tried in the app and in an exported report.

| Feature | Card |
|---|---|
| Create, rename, describe, delete a bench; system prompt; start from empty, standard categories, a copy, or a file | New bench, Bench |
| Levels and categories: names, descriptions, add, reorder, delete | New bench (initial), Levels & categories |
| Coverage (category × level), filtering on click | Bench |
| Task editor: 8 check types, gold check, try an answer, worked example, duplicate, save as new, used-in-runs warning | Task editor |
| Draft with AI, paste, preview, rejected tasks, leave out, merge or replace, default level | Add tasks |
| Export a bench | Bench, Benches ··· |
| Provider, address, key, free models only, pacing, retries | Provider, More settings |
| Models, levels and presets, thinking modes, prompt variants, runs per task, temperature, max tokens, timeout, name | Run setup, More settings |
| Estimate and its warnings | Run setup |
| Live progress, stop, resume, busy-model hint, log | Running |
| Run list, resume, delete, import run file, HTML report | Runs |
| Choose runs, bench or "All, side by side" | Custom view |
| Compare up to 6 | Choose models, Result's chips |
| Strict / lenient, levels, categories, thinking, prompt, common tasks only; edited-bench warning | View options, Result banner |
| Pick: limits, include cloud, the alternative, closest model when none fits, Pareto chart and table, unknown sizes | Result → Pick |
| Leaderboard: 11 columns, sorting, ranges, ties, model builds | Result → Ranking |
| Radar, heatmap, difficulty curve, category × level, failure reasons, accuracy vs time, speed, effects | Result → Graphs, Detail (model) |
| Task matrix, responses search, every answer to a task | Result → Answers, Detail (task) |
| Theme, help text, Stage mode, ⌘K, print every result tab | More, Result |

---

## 7. The talk's slide 6, card by card

| Step | Cards |
|---|---|
| New bench "Inbox" | Dock: Benches → Create new bench → name, 5 levels, 7 categories → Create |
| Draft with AI | Level 1 ··· → (or Bench) Add tasks → ① brief → ② copy prompt |
| Paste and preview | ③ paste → ④ check: the rejected task in a red card |
| Import the rest | Leave out → Import → Done → Benches |
| Run three models | Inbox ··· → Run → tick 3 models → Start → Running |
| Leaderboard | Switch to the finished backup run: Results → the run → Result → Ranking (Stage mode on) |
| Category heatmap | → Graphs → Strengths |
| Recommendation, 4 GB / 3 s / 90% | → Pick, drag three sliders |
| One failure | → Answers → a red cell → Detail |

In Stage mode, ← and → step through the Result tabs.

---

## 8. Build constraints (unchanged)

- **Files:** one `app.css` and one `app.js`, with the same tags. The report inlines them, and its tests check this.
- **Dependencies:** no CDN, web fonts or framework. Plain JS and Chart.js; system fonts.
- **Element ids:** keep the ids the render functions use. A card hosts them instead of a screen.
- **Charts:** drawn when their card or tab is shown, never into a hidden one.
- **Theme:** the system / light / dark logic stays; dark tokens per §1.
- **Server:** no Go changes. `skip_invalid` is already on the branch; bench creation uses the existing bundle path.

---

## 9. What carries over from the branch

| Kept | Replaced |
|---|---|
| Pick (the hero, sliders, the Pareto chart and its limit box), the leaderboard's columns menu, the compare chips and menu, Quick Look (becomes Detail), the live lanes (become Running), the Add tasks stepper with rejected-task cards, `skip_invalid`, Stage mode, ⌘K, toasts, every render function and its ids | the sidebar, the toolbar and the seven screens become the card stack and the dock. The scope and filter popovers become Custom view, Choose models and View options. The warm-grey and blue frame becomes sage, ivory, forest and terracotta |

---

## 10. Phases

| # | Phase | What | Done when |
|---|---|---|---|
| 1 | Card shell | tokens (light and dark), the card component (header, strip, tiles, dock), the stack with routes and back, Home, More | Home works in the app and the report; Esc and back pop correctly |
| 2 | Results path | Runs, Custom view, Choose models, Result with its four tabs (reusing the branch's renderers), View options, Detail | every results feature in §6 is reachable |
| 3 | Bench path | Benches, New bench (atomic create), Level n, Bench, Task editor, Add tasks, Levels & categories | create → fill level by level → Done lands on Benches |
| 4 | Run path | Run setup, Provider, More settings, Running, the dock's progress ring | a run starts, shows live tiles, and ends on Result |
| 5 | Polish | Stage mode over Result tabs, ⌘K to any card, motion, the report card set, print | slide 6 runs end to end, live and from the report |

**For the talk:** 1 → 2 → 3 (Add tasks) → 4.

**Every phase is checked** with the §6 rows, `go test ./...`, light and dark screenshots at 1440 × 900 and phone
width, keyboard only, and reduced motion.

---

## 11. Open questions

1. **The dock's ＋:** "Run a bench" (proposed), or a small chooser: New bench / New run?
2. **Glass:** drop it, as the reference does (proposed), or keep a frosted dock as a light touch?
3. **Result width:** the wide card (1240 px) for Result and Detail, or fit everything in 760 px and scroll more?
4. **Home's strip:** this week's runs (proposed), or a strip of benches?
5. **Choose models** can exclude configurations from a result. That's a new client-side filter. Is that what you want,
   or only choosing the up-to-6 to compare?
