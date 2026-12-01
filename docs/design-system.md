# Design reference: a layered glass dashboard

This analyses the reference screenshot
([Screenshot 2026-11-26 at 5.12.16 PM.png](Screenshot%202026-11-26%20at%205.12.16%E2%80%AFPM.png)), a fintech dashboard
concept, and maps its design system onto llm-bench.

- **What we borrow:** the system: layout, layers, colour logic, type scale, shapes and chart style.
- **What we don't:** its brand, name, logo, cartoon avatars or content.

The colours below were sampled from the screenshot's pixels. Sizes were measured on the 818 × 572 screenshot, then
scaled about 1.75× to fill a 1440 × 900 screen.

**Status:** analysis only. Nothing in `web/` follows it yet.

---

## 1. Why it works, in five points

1. **One fixed canvas.** The whole app is one floating window over a soft gradient. Nothing scrolls except inside a
   list.
2. **Depth from layers, not lines.** There are almost no borders. Seven layers of slightly different whites, blur and
   soft shadow separate everything.
3. **One hero breaks the grid.** The saturated Balance card is the only solid colour block. It overlaps the boundary
   between the navigation and the content, and it casts a coloured glow.
4. **Two colours, plus lavender neutrals.** Indigo carries everything important; blush is the second series. Every grey
   is tinted lavender, and text is deep navy, never black.
5. **Quiet data.** Charts have thin strokes, no gridlines and tiny axis labels. Each card has one big number.

---

## 2. Layout

```text
 gradient backdrop (lavender → blush)
 ┌ ghost plate ─────────────────────────────────────────────────────────────┐
┌┴─────────────────────────────────────────────────────────────────────────┴┐  window: fixed, rounded, frosted
│ NAV 21%        │ ┌ CENTRE SHEET 53% ──────────────────────┐ │ RIGHT 26%     │
│ ■ logo  name   │ │ ( search…            )        🔔  ⋮    │ │        ⚙  (✕) │
│                │ │ Dashboard                              │ │     ( ◉ )     │
│ ▌● Dashboard   │ │┏━━━━━━━━━━━━━━┓  ┌──────────────────┐  │ │  Profile name │
│  ○ Wallet      ┏┫ HERO CARD     ┃  │ line chart  A⇄B  │  │ │ ▢   ▢   ▢   ▢ │  quick actions
│  ○ Transaction ┃┃ big number    ┃  │      ╱╲__╱       │  │ │               │
│  ○ Profile     ┗┫ micro labels  ┃  └──────────────────┘  │ │ Recent        │
│  ○ Payment     │┗━━━━━━━━━━━━━━┛                        │ │ TODAY         │
│                │ │ ┌──────────────────┐ ┌─────────────┐  │ │ ◉ name   +250 │
│ ┌────────────┐ │ │ │ paired bars  ⋯   │ │ ring gauge ⋯│  │ │ ◉ name   −250 │
│ │ illustration│ │ │ │ ▌▌ ▌▌ ▌▌ ▌▌ ▌▌   │ │   ( 1,700 ) │  │ │ YESTERDAY     │
│ │ Promo title │ │ │ │ • series • series│ │   [+50 %]   │  │ │ ◉ name   +250 │
│ │ [ Button ]  │ │ │ └──────────────────┘ └─────────────┘  │ │               │
│ └────────────┘ │ └─────────────────────────────────────────┘ │               │
└──────────────────────────────────────────────────────────────────────────────┘
  the hero card overlaps the nav column by about 18 px (reference scale)
```

| Part | Reference (818 px wide) | At 1440 × 900 |
|---|---|---|
| Space around the window | about 30 px at the sides, 60 px top, 45 px bottom | 40 px all round; the window is 100 vh − 80 px |
| Navigation column | 21% | 280 px |
| Centre sheet | 53%, its own rounded inset panel | flexible |
| Right panel | 26% | 340 px |
| Centre grid | 2 rows × 2 cards. Row 1: hero (≈ 40%) + line chart. Row 2: bars (≈ 55%) + gauge | same proportions, 24 px gaps |
| Card gap | ≈ 18 px | 24 px |
| Card padding | ≈ 12 px | 20–24 px |
| Nav item height | ≈ 30 px | 44 px |

**Fixed height:** the window is the viewport. The content is sized to fit at 900 px tall. Only the right panel's
list scrolls, inside itself.

---

## 3. Layers

The design's "layered" look comes from seven depth levels. Each is a little lighter, a little more opaque, or casts a
little more shadow than the one below it.

| Level | What | Sampled colour | Material | Shadow |
|---|---|---|---|---|
| L0 | Backdrop | lavender `#BAB8E9` top centre, haze `#D5D5EC` top left, blush `#F1E2E9` right, `#DFDFE8` bottom | soft radial gradients | — |
| L1 | Ghost plates | `#EBE2ED`, translucent | 1–2 copies of the window behind it, offset a few px up and right, slightly smaller | none |
| L2 | Window | `#F0EFF5` (nav), `#F3EFF4` (right panel) | frosted glass, about 70% white over the backdrop | very wide, faint, lavender |
| L3 | Centre sheet | slightly lighter than the window | inset rounded panel | faint |
| L4 | Cards | `#EFEFF8`, `#F0F1F6` (barely different from the sheet) | near-opaque white | soft: about `0 12px 30px` lavender at 8% |
| L5 | Hero card | indigo `#5A57DE`, deep edge `#473CCF` | solid | coloured glow: `0 18px 40px` indigo at about 35% |
| L6 | Floating accents | notification dot, chart peak glow, badge pill | solid | small glow |

**What to copy:** cards are separated from the sheet by shadow and a whisper of tone, not by contrast or borders.
That is the "minimal" feel.

---

## 4. Colour

| Role | Sampled | Used for |
|---|---|---|
| Primary (indigo) | `#5A57DE` | hero card, active nav icon and indicator bar, primary button, chart series 1, positive values, badge pill, quick-action icons |
| Primary deep | `#473CCF` | hero gradient edge, pressed states |
| Second series (blush) | `#E4C0CC` | chart series 2 only (expense bars, gauge remainder, the line's fade) |
| Negative (warm orange) | antialiased in the screenshot, about `#E0906A` | negative amounts only |
| Ink | `#121028` | titles, names, values |
| Ink 2 | `#3D3956` | secondary text |
| Muted | `#A5A4B3` | nav labels, subtitles |
| Faint | `#B2B2BF` | axis labels |
| Window / panel | `#F0EFF5` / `#F3EFF4` | L2 surfaces |
| Card | `#EFEFF8` | L4 surfaces |

**Rules the design follows:**

- One saturated colour on screen at a time: the hero card. Everything else is pastel.
- Indigo means "the thing that matters": active, primary, series 1, good.
- Warm colour appears only for the second series and for bad numbers.
- No pure grey and no pure black anywhere.

**Contrast:** measured against the surfaces. These matter on a projector.

| Pair | Ratio | Verdict |
|---|---|---|
| Ink on window | 16.2:1 | fine |
| White on indigo | 5.5:1 | fine |
| Indigo on window | 4.8:1 | fine for text |
| Muted `#A5A4B3` on window | 2.1:1 | fails: raise to `#67657E` (4.9:1) for anything people must read |
| Axis labels on card | 1.8:1 | fails: use the raised muted colour |
| Orange `#E0906A` on panel | 2.2:1 | fails for text: use `#A94A26` (5.0:1) for negative numbers |
| Blush `#E4C0CC` bars on card | 1.4:1 | too faint for a data series: use `#B06F86` (3.4:1) or darker |

The reference reads as calm partly because its secondary text is too faint. Keep the calm and fix the contrast.

---

## 5. Typography

The reference uses a geometric sans (Poppins / Manrope style): round letters, bold titles, small grey labels.

| Style | Reference | At 1440 × 900 | Weight |
|---|---|---|---|
| Page title ("Dashboard") | ≈ 18 px | 32 px | 700 |
| Hero number | ≈ 12 px | 22–28 px | 700, on indigo |
| Card value (gauge centre) | ≈ 12 px | 22 px | 700 |
| Profile name | ≈ 10 px | 17 px | 700 |
| Card title | ≈ 9 px | 16 px | 600 |
| Nav label, list name | ≈ 9 px | 15 px | 500 (active 600) |
| Subtitle, legend | ≈ 7 px | 12–13 px | 400, muted |
| Micro label in the hero card ("CARD HOLDER") | ≈ 6 px | 11 px | 500, capitals, letter-spaced, 70% white |

**For llm-bench:** web fonts are out, because the app is one binary and the report must work offline. Two system
options:

- `ui-rounded`, which is SF Pro Rounded in Safari: the closest match, and catchy. Chrome falls back to the next font.
- `-apple-system` (SF Pro) as the fallback everywhere.

Numbers use tabular figures.

---

## 6. Shape, spacing, shadow

| Token | Reference | At 1440 × 900 |
|---|---|---|
| Window radius | ≈ 20 px | 36 px |
| Centre sheet radius | ≈ 16 px | 28 px |
| Card and hero radius | ≈ 12 px | 20 px |
| Quick-action tile | ≈ 8 px | 14 px |
| Button | ≈ 8 px | 12 px |
| Search field | pill | pill |
| Icon button | circle (close) or bare icon | 36 px circle |
| Spacing grid | — | 8 px; gaps 24, padding 20–24 |

There are two shadow families, and nothing else casts a shadow:

- **Lavender ambient:** wide and faint, on the window and cards.
- **Coloured glow:** under the indigo hero and the primary button only.

---

## 7. Components

| Component | Anatomy | States |
|---|---|---|
| Logo tile | rounded square with a glyph, plus the wordmark | — |
| Nav item | icon + label, 44 px | default: muted icon and text. Active: indigo icon, ink text, 3 px indigo bar at the window's left edge |
| Search | pill, search icon, placeholder | focus ring in indigo |
| Icon buttons | bell with an unread dot, kebab, gear, close in a circle | hover: lavender tint |
| Hero card | micro label, big number, a second figure, a row of label/value pairs | the one saturated block; overlaps the grid |
| Card | title + kebab menu, one chart or one number | hover: lift (shadow grows) |
| Line chart | one smooth stroke, indigo fading to blush, a glowing peak dot, a two-way toggle (USD ⇄ IDR) | — |
| Paired bars | thin rounded bars, two series side by side, legend dots below | — |
| Ring gauge | indigo arc + blush remainder, value in the centre, a badge pill under it | — |
| Promo card | illustration, title, one-line subtitle, primary button | sits at the bottom of the nav |
| Profile block | large avatar, name, row of 4 quick-action tiles (icon in a soft square, label below) | — |
| List | group headers (TODAY, YESTERDAY) in muted capitals; rows of avatar, name, subtitle, signed value | value colour: indigo if good, orange if bad |

---

## 8. Charts: what transfers and what doesn't

The reference is a **two-series** system: indigo against blush. That fits these llm-bench comparisons well:

- thinking off against on;
- plain prompt against worked example;
- one focus model against the rest.

llm-bench also compares **up to six configurations** at once: the radar, the difficulty curve, the scatter. Two colours
can't carry that.

**Recommendation:**

- The fixed-height home uses the two-colour system only (focus model in indigo, the rest blush or grey).
- The deeper views keep the validated categorical palette, retuned to sit on lavender surfaces.

Style rules to adopt everywhere:

- 2 px strokes;
- no gridlines, or one faint baseline;
- rounded bar ends;
- axis labels at the raised muted colour;
- one highlighted point with a glow;
- legends as dots under the chart.

---

## 9. Applied to llm-bench

A fixed-height **Overview** that maps each part of the reference to an llm-bench job:

```text
┌───────────────────────────────────────────────────────────────────────────────────────┐
│ ■ llm-bench    │ ( ⌘K  Search models, tasks, screens )   🔔 ⋮ │                 ◐  ⚙   │
│                │ Overview                                     │   ( gr )  granite4.2:3b│
│ ▌● Overview    │┏━━━━━━━━━━━━━━━━━━━━┓ ┌───────────────────┐ │   3.2B · Q4_K_M · 2 GB │
│  ○ Task sets   ┃ USE                 ┃ │ Pass rate by level │ │ ▢ New   ▢ Add   ▢ Comp ▢ Rep│
│  ○ New run     ┃ granite4.2:3b       ┃ │ Default ⇄ Inbox    │ │  run    tasks   are   ort│
│  ○ History     ┃ 91%   1.2 s   2.2 GB┃ │   ╲__╱‾‾╲          │ │                         │
│  ○ Results ▸   ┃ TASK SET  Inbox     ┃ └───────────────────┘ │ Recent runs             │
│                ┗━━━━━━━━━━━━━━━━━━━━┛                        │ TODAY                    │
│ ┌────────────┐ │ ┌─────────────────────┐ ┌────────────────┐  │ (ol) Inbox v1      86 % │
│ │ Present    │ │ │ Thinking off vs on ⋯│ │ Overall      ⋯ │  │ (gq) groq · L1–3   97 % │
│ │ Stage mode │ │ │ ▌▌ ▌▌ ▌▌ ▌▌         │ │   ( 70 % )     │  │ YESTERDAY               │
│ │ [ Start S ]│ │ │ • off  • on         │ │ [+8 pts ex.]   │  │ (ol) Nov 21        73 % │
│ └────────────┘ │ └─────────────────────┘ └────────────────┘  │                         │
└───────────────────────────────────────────────────────────────────────────────────────┘
```

| Reference | llm-bench |
|---|---|
| Nav: Dashboard, Wallet, Transaction, Profile, Payment | Overview, Task sets, New run, History, Results ▸ |
| Promo card (Annual Report, Download) | **Present** card: Stage mode, or Download report |
| Search, bell, kebab | ⌘K search; bell = finished runs; kebab = theme, help, print |
| Hero Balance card | **Pick**: "Use granite4.2:3b", pass rate, time, size; micro labels TASK SET, RUNS, LIMITS |
| Exchange rates line + USD ⇄ IDR | **Difficulty curve** for the focus model, with a task-set toggle |
| History paired bars | **Thinking off vs on** (or plain vs example) per model |
| Efficiency ring + badge | **Overall pass rate** ring, with a badge such as "+8 pts with worked example" |
| Profile + 4 quick actions (Top up, Pay, Send, Request) | **Focus model** (a monogram tile instead of an avatar) and its build; actions: **New run**, **Add tasks**, **Compare**, **Report** |
| Recent transactions, Today / Yesterday | **Recent runs**: provider monogram, name, task set, pass rate (indigo if it meets your limit, orange if not) |

**How the other features stay one click away and still feel layered:**

- **Results ▸** and every card's kebab open the deeper views as **layers**: Ranking, Strengths, Breakdown, Speed,
  Levers, Answers, the live run, the task editor and Add tasks.
- A layer is a glass sheet that slides over the centre and right columns. The Overview stays visible and blurred
  behind it, and Esc returns to it.
- The page never scrolls; a layer scrolls inside itself if it must.
- Stage mode and ⌘K keep working, and ←/→ step through the layers.

**Below 1100 px** the right panel becomes a drawer. **Below 760 px** the columns stack and the page may scroll, since
a fixed canvas can't fit a phone.

---

## 10. How this differs from the current branch

| | `feature/ux-redesign` today | This reference |
|---|---|---|
| Frame | full-window app, sidebar, scrolling screens | one floating window over a gradient, fixed height |
| Navigation | 7 results screens in the sidebar | one Overview, with the other views as layers over it |
| Palette | warm neutrals, blue accent `#2A78D6` | lavender neutrals, indigo `#5A57DE`, blush second series |
| Signature element | the "Use X" card | the same card, saturated, breaking the grid, with a glow |
| Glass | on the frame only | the window itself, plus ghost plates behind it |
| Kept as is | data, every feature, Pick logic, Stage mode, ⌘K, Quick Look, the Add tasks flow | same |

---

## 11. Open questions

1. **Palette:** move the frame to indigo and blush, and retune the categorical chart palette to sit on lavender? The
   alternative is to keep the current data colours.
2. **Font:** `ui-rounded` (SF Pro Rounded in Safari, catchy) or plain SF Pro everywhere?
3. **Monograms:** model monograms instead of avatars, coloured by provider or family?
4. **"With new model":** read here as "New run is a first-class quick action". Say if you meant something else.
