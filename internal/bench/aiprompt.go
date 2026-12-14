package bench

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// AIPromptOptions describe the tasks to ask an assistant for.
type AIPromptOptions struct {
	Count       int      `json:"count"`      // tasks to write (default 10)
	Levels      []int    `json:"levels"`     // target levels (default: 1)
	Categories  []string `json:"categories"` // target categories (default: all)
	NewCategory string   `json:"new_category"`
	Notes       string   `json:"notes"`     // extra instructions from the user
	IDPrefix    string   `json:"id_prefix"` // prefix for new IDs (default "ai")
}

// AIPrompt returns instructions an AI assistant can follow to write tasks in
// the import format, using real tasks from the library as examples. When the
// library has none (a new profile), examples come from fallback.
func (l *Library) AIPrompt(o AIPromptOptions, fallback []Task) string {
	tasks, meta := l.Snapshot()
	samples := tasks
	if len(samples) == 0 {
		samples = fallback
	}
	if o.Count <= 0 {
		o.Count = 10
	}
	if o.Count > 200 {
		o.Count = 200
	}
	if len(o.Levels) == 0 {
		o.Levels = []int{1}
	}
	if o.IDPrefix = strings.TrimSpace(o.IDPrefix); o.IDPrefix == "" {
		o.IDPrefix = "ai"
	}
	catText := map[string]Category{}
	for _, c := range meta.Categories {
		catText[c.ID] = c
	}
	want := o.Categories
	if len(want) == 0 {
		for _, c := range meta.Categories {
			want = append(want, c.ID)
		}
	}
	levelNames := map[int]string{}
	for _, x := range meta.Levels {
		levelNames[x.Level] = strings.TrimSpace(x.Name + " " + x.Description)
	}

	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	p("Write %d new benchmark tasks for llm-bench, a tool that tests language models with short prompts that are scored automatically.\n\n", o.Count)
	if meta.Name != "" || meta.Description != "" {
		p("## The use case\n\n")
		p("These tasks belong to the task set **%s**.", strings.TrimSpace(meta.Name))
		if meta.Description != "" {
			p(" Its purpose: %s", meta.Description)
		}
		p("\nEvery task must test a skill this use case needs, with realistic inputs from that domain.\n")
		if meta.SystemPrompt != "" {
			p("The models answer every task with this system prompt, so write prompts that fit it:\n\n> %s\n", strings.ReplaceAll(meta.SystemPrompt, "\n", "\n> "))
		}
		p("\n")
	}

	p("## What to write\n\n")
	hi := 0
	for _, t := range tasks {
		hi = max(hi, t.Level)
	}
	for _, lv := range o.Levels {
		hi = max(hi, lv)
	}
	p("- Levels: %s (the scale runs from 1 = trivial to %d = hardest; spread the tasks evenly over these levels).\n", joinInts(o.Levels), hi)
	for _, lv := range o.Levels {
		if n := levelNames[lv]; n != "" {
			p("  - Level %d: %s\n", lv, n)
		}
	}
	if len(want) == 0 {
		p("- Categories: this task set has none yet. Define 3-6 categories that cover the skills the use case needs, in the \"categories\" array of the output (short lowercase ids such as `extract_dates`), and spread the tasks evenly over them.\n")
	} else {
		p("- Categories (use these exact ids; spread the tasks evenly):\n")
	}
	for _, id := range want {
		c := catText[id]
		desc := strings.TrimSpace(strings.Trim(c.Label+" — "+c.Description, " —"))
		if desc != "" {
			p("  - `%s`: %s\n", id, desc)
		} else {
			p("  - `%s`\n", id)
		}
	}
	if nc := strings.TrimSpace(o.NewCategory); nc != "" {
		p("- Also create a NEW category for: %s. Choose a short lowercase id and add it to \"categories\" in the output.\n", nc)
	}
	if n := strings.TrimSpace(o.Notes); n != "" {
		p("- Extra instructions: %s\n", n)
	}
	word := "task"
	if len(want) > 0 {
		word = want[0]
	}
	p("- Task ids: start with `%s-`, then the level and a short word, e.g. `%s-l%d-%s-1`. They must not reuse any of these existing ids: %s.\n\n",
		o.IDPrefix, o.IDPrefix, o.Levels[0], word, existingIDSample(tasks))

	b.WriteString(taskRulesText())
	b.WriteString(checkTypesText())
	p("\n## Output format\n\n")
	p("Reply with ONE JSON object and nothing else (a ```json fenced block is fine). Shape:\n\n")
	ex := Bundle{Format: BundleFormat, Version: 1, Tasks: exampleTasks(samples, want)}
	if nc := strings.TrimSpace(o.NewCategory); nc != "" || len(want) == 0 {
		ex.Categories = []Category{{ID: "new_id", Label: "Short label", Description: "One sentence describing the category."}}
	}
	data, _ := json.MarshalIndent(ex, "", "  ")
	p("```json\n%s\n```\n\n", data)
	if len(tasks) == 0 {
		p("(The example tasks above come from a different task set and only show the format; write tasks for this use case.)\n\n")
	}
	p("Each task needs: `id`, `level` (a number), `category`, `prompt`, `check`, `gold`, and `example` (`prompt` + `answer`).\n")
	return b.String()
}

// exampleTasks picks up to two real tasks of different check types.
func exampleTasks(tasks []Task, cats []string) []Task {
	want := map[string]bool{}
	for _, c := range cats {
		want[c] = true
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].Level > tasks[j].Level })
	var out []Task
	types := map[string]bool{}
	for pass := 0; pass < 2 && len(out) < 2; pass++ {
		for _, t := range tasks {
			if len(out) == 2 {
				break
			}
			if types[t.Check.Type] || t.Example == nil || (pass == 0 && !want[t.Category]) {
				continue
			}
			types[t.Check.Type] = true
			out = append(out, t)
		}
	}
	return out
}

func existingIDSample(tasks []Task) string {
	var ids []string
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	sort.Strings(ids)
	if len(ids) > 40 {
		return strings.Join(ids[:40], ", ") + fmt.Sprintf(" … (%d in total; with the prefix above there is no clash)", len(ids))
	}
	if len(ids) == 0 {
		return "(none yet)"
	}
	return strings.Join(ids, ", ")
}

func joinInts(a []int) string {
	s := make([]string, len(a))
	for i, n := range a {
		s[i] = fmt.Sprint(n)
	}
	return strings.Join(s, ", ")
}

// taskRulesText is the rules every written task must follow, shared by both prompts.
func taskRulesText() string {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	p("## Rules\n\n")
	p("1. Every task must have exactly one correct answer that a program can check. Avoid opinion, open-ended or ambiguous prompts.\n")
	p("2. End each prompt with a reply instruction such as \"Reply with only the number.\" so the answer is short and checkable.\n")
	p("3. `gold` is a correct answer. It MUST pass the task's own check; tasks whose gold fails are rejected on import. Work the answer out step by step before writing it, and double-check counts and arithmetic.\n")
	p("4. `example` is a worked example on a DIFFERENT item of the same kind (different numbers or words) with its correct answer. Its answer must NOT also pass the real task's check.\n")
	p("5. Make difficulty rise with the level: more steps, larger numbers, longer inputs, more distractors. Avoid well-known puzzles (e.g. letters in \"strawberry\") that models may have memorised.\n")
	p("6. Use plain ASCII quotes inside prompts and escape them properly in JSON.\n\n")
	return b.String()
}

// checkTypesText describes every check type, shared by both prompts so they can't drift apart.
func checkTypesText() string {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	p("## Check types (field `check`)\n\n")
	p("- `{\"type\": \"equals\", \"expected\": \"44\"}`: the reply must equal `expected`, ignoring case, surrounding spaces, quotes and a trailing period. Best for numbers, single words and short exact strings.\n")
	p("- `{\"type\": \"regex\", \"pattern\": \"^\\\\s*apple\\\\s*,\\\\s*banana\\\\s*$\"}`: the reply must match a Go (RE2) regular expression. Use it when several spellings are fine; anchor with ^ and $. Remember to double the backslashes in JSON.\n")
	p("- `{\"type\": \"words\", \"words\": 7, \"any_word\": [\"rain\", \"rainy\"]}`: the reply has exactly `words` whitespace-separated words; optional `any_word` requires at least one of those words (case-insensitive).\n")
	p("- `{\"type\": \"json_keys\", \"keys\": [\"x\", \"y\"], \"values\": {\"x\": \"3\", \"y\": \"-4\"}}`: the reply is a JSON object with all `keys`; optional `values` also fixes their values (compared as text, case-insensitive). Code fences around the JSON are allowed.\n")
	p("- `{\"type\": \"numeric\", \"expected\": \"1250.50\", \"tolerance\": 0.01}`: the reply holds exactly one number, within `tolerance` of `expected`. Thousands separators, currency signs and units are ignored. Best for amounts, counts and measurements.\n")
	p("- `{\"type\": \"one_of\", \"one_of\": [\"billing\", \"payments\"]}`: the reply equals one of the listed answers (compared like equals). Use it when there are synonyms.\n")
	p("- `{\"type\": \"contains\", \"contains\": [\"refund\", \"4417\"]}`: the reply contains every listed string (case-insensitive). Use it for free-text replies that must mention key facts.\n")
	p("- `{\"type\": \"json_schema\", \"schema\": {\"type\": \"object\", \"required\": [\"total\"], \"properties\": {\"total\": {\"type\": \"number\"}}}}`: the reply is JSON matching the schema. Only these keywords are allowed: %s. Any other keyword makes the task invalid.\n", strings.Join(SupportedSchemaKeywords(), ", "))
	p("  To check a field inside a nested object, use json_schema, never a regex over the whole reply: a regex also matches that field name anywhere else (a list of several tasks, a repeated key). Fix a value with `const` (`null` included) or `enum` for several accepted values, and free wording with `pattern` (RE2, `(?i)` for any case). Example, the due date inside `action`: `{\"type\": \"json_schema\", \"schema\": {\"type\": \"object\", \"required\": [\"action\"], \"properties\": {\"action\": {\"type\": \"object\", \"required\": [\"due\"], \"properties\": {\"due\": {\"const\": \"2026-12-15\"}}}}}}`.\n")
	return b.String()
}

// BenchPrompt returns a template an AI assistant can follow to write a whole
// bench (its profile, categories, levels and tasks) in the import format. The
// user fills in the bracketed part first. The embedded example is itself a
// valid bundle, built from real tasks (fallback), so its format can't be wrong.
func BenchPrompt(fallback []Task) string { return BenchPromptFor(fallback, nil) }

// AppPrompt is an app's description, used to fill in the bench prompt.
type AppPrompt struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	SystemPrompt string `json:"system_prompt"`
	Samples      string `json:"samples"`
	ReplyFormat  string `json:"reply_format"`
	Levels       int    `json:"levels"`
	Categories   int    `json:"categories"` // 0 = the model chooses how many (about 4)
	PerCell      int    `json:"per_cell"`
}

// BenchPromptFor is BenchPrompt with the "My bench" part filled in from an
// app's description; nil leaves the brackets for the user to fill in.
func BenchPromptFor(fallback []Task, app *AppPrompt) string {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	p("Write a complete benchmark (a \"bench\") for llm-bench, a tool that tests language models with short prompts that are scored automatically. Your reply is imported as a new bench.\n\n")
	if app == nil {
		p("## My bench (fill in the brackets before sending)\n\n")
		p("- Name: [e.g. Git helper]\n")
		p("- What the models should be good at: [the use case: who asks, what the inputs look like, what a correct reply is]\n")
		p("- System prompt the models get with every task: [the instructions your app sends, or \"none\"]\n")
		p("- Levels: [5], from 1 = easiest to the hardest\n")
		p("- Categories: [4]: [name them, or write \"you choose\"]\n")
		p("- Tasks: [2] for every level in every category\n\n")
	} else {
		g := &GenerationSettings{Levels: app.Levels, Categories: app.Categories, PerCell: app.PerCell}
		levels, cats, per := g.Size()
		catText := fmt.Sprintf("%d, chosen by you to cover the main kinds of request the app gets", cats)
		if app.Categories == 0 {
			catText = "3 to 6, chosen by you to cover the main kinds of request the app gets"
		}
		p("## The app this bench is for\n\n")
		p("The bench tests which language model is good enough to power this app. Every task must be a request the app would really receive, written the way its users write.\n\n")
		p("- Name: %s\n", oneLine(app.Name))
		p("- What it should do: %s\n", strings.TrimSpace(app.Description))
		if sp := strings.TrimSpace(app.SystemPrompt); sp != "" {
			p("- System prompt the models get with every task:\n\n```\n%s\n```\n", sp)
		} else {
			p("- System prompt: none given. Write a short one for `profile.system_prompt` that states the reply format, the way this app would.\n")
		}
		if rf := strings.TrimSpace(app.ReplyFormat); rf != "" {
			p("- What a correct reply looks like: %s\n", rf)
		}
		if sm := strings.TrimSpace(app.Samples); sm != "" {
			p("- Real inputs the app receives (model your prompts on these, don't copy them):\n\n```\n%s\n```\n", sm)
		}
		p("- Levels: %d, from 1 = easiest to %d = hardest\n", levels, levels)
		p("- Categories: %s\n", catText)
		p("- Tasks: %d for every level in every category\n", per)
		if app.ID != "" {
			p("- Use `%s` as `profile.id`.\n", app.ID)
		}
		p("\n")
	}
	p("## What to write\n\n")
	p("- `profile`: `id` (1-40 lowercase letters, digits, - or _), `name`, `description` (one or two sentences on the use case) and `system_prompt` (empty if none).\n")
	p("- `categories`: one per category, with `id` (a short lowercase id that starts with a letter, using letters, digits and _), `label` and a one-sentence `description`.\n")
	p("- `levels`: one per level, numbered from 1 (at most %d), with a `name` of two or three words and a `description` of what makes that level harder.\n", MaxLevel)
	p("- `tasks`: the number asked for, in every level and every category. Ids are `<category>-l<level>-<n>`, e.g. `extract-l2-1`; every id must be unique.\n")
	p("- Every task's `category` must be one of the category ids, and its `level` one of the levels.\n\n")
	b.WriteString(taskRulesText())
	b.WriteString(checkTypesText())
	p("\n## Output format\n\n")
	p("Reply with ONE JSON object and nothing else (a ```json fenced block is fine). Shape:\n\n")
	ex := Bundle{Format: BundleFormat, Version: 1,
		Profile: &ProfileRef{ID: "my-bench", Name: "My bench", Description: "One or two sentences on what the models should be good at.", SystemPrompt: ""},
		Tasks:   exampleTasks(fallback, nil)}
	label := map[string]Category{}
	for _, c := range defaultCategories {
		label[c.ID] = c
	}
	seenCat, seenLevel := map[string]bool{}, map[int]bool{}
	for _, t := range ex.Tasks {
		if !seenCat[t.Category] {
			seenCat[t.Category] = true
			c := label[t.Category]
			if c.ID == "" {
				c = Category{ID: t.Category, Label: t.Category}
			}
			ex.Categories = append(ex.Categories, c)
		}
		if !seenLevel[t.Level] {
			seenLevel[t.Level] = true
			ex.Levels = append(ex.Levels, LevelInfo{Level: t.Level, Name: fmt.Sprintf("Level %d name", t.Level), Description: "What makes this level harder."})
		}
	}
	sort.Slice(ex.Levels, func(i, j int) bool { return ex.Levels[i].Level < ex.Levels[j].Level })
	data, _ := json.MarshalIndent(ex, "", "  ")
	p("```json\n%s\n```\n\n", data)
	p("(The example's categories, levels and tasks only show the format; write your own for the bench described above.)\n\n")
	p("Each task needs: `id`, `level` (a number), `category`, `prompt`, `check`, `gold`, and `example` (`prompt` + `answer`).\n")
	return b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
