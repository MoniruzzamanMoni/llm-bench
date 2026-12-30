package bench

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing/fstest"
)

// MetaFile holds category and level descriptions next to the level files.
const MetaFile = "meta.json"

// BundleFormat marks a task bundle made by Export.
const BundleFormat = "llm-bench-tasks"

// Category describes a task category. Its ID is stored in run results, so it
// never changes once created; the label and description can.
type Category struct {
	ID          string `json:"id"`
	Label       string `json:"label,omitempty"`
	Description string `json:"description,omitempty"`
}

// LevelInfo names and describes a difficulty level.
type LevelInfo struct {
	Level       int    `json:"level"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

// Meta is the content of meta.json.
type Meta struct {
	// Name and Description describe the task set (the profile): what it
	// tests and for which use case.
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	// SystemPrompt is sent as the system message with every task of the set,
	// the way the use case would run in production.
	SystemPrompt string      `json:"system_prompt,omitempty"`
	Categories   []Category  `json:"categories"`
	Levels       []LevelInfo `json:"levels"`
	// App describes the app the bench is for (see AppInfo).
	App *AppInfo `json:"app,omitempty"`
}

// ProfileRef names the task set a bundle came from.
type ProfileRef struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name,omitempty"`
	Description  string `json:"description,omitempty"`
	SystemPrompt string `json:"system_prompt,omitempty"`
}

// Bundle is the import/export format: tasks with their level set, plus the
// categories and levels they use.
type Bundle struct {
	Format     string      `json:"format,omitempty"`
	Version    int         `json:"version,omitempty"`
	Profile    *ProfileRef `json:"profile,omitempty"`
	Categories []Category  `json:"categories,omitempty"`
	Levels     []LevelInfo `json:"levels,omitempty"`
	Tasks      []Task      `json:"tasks"`
	// Tool is set by apps that hand their own test questions over.
	Tool *ToolInfo `json:"tool,omitempty"`
}

var defaultCategories = []Category{
	{"count", "Counting", "Count words, letters or items in a short text."},
	{"reverse", "String ops", "Reverse, shift or rearrange characters and words."},
	{"math", "Arithmetic", "Compute a number from an expression or word problem."},
	{"sort", "Sorting", "Order or rank a list of words or numbers."},
	{"logic", "Logic", "Draw a conclusion from stated facts."},
	{"json", "JSON output", "Reply with a JSON object holding given keys and values."},
	{"tool", "Tool use", "Pick the right tool name for a job from a fixed list."},
	{"extract", "Extraction", "Pull a fact or value out of a text."},
	{"format", "Formatting", "Follow an exact output format, such as a word count."},
	{"convert", "Conversion", "Convert units, bases or notations."},
}

var (
	taskIDPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	categoryIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	levelFilePattern  = regexp.MustCompile(`^level-(\d{2})\.json$`)
)

// ErrReadOnly is returned by writes when the library has no directory.
var ErrReadOnly = errors.New("the task library is read-only: start the app with -tasks <dir> to edit tasks")

// Library is the editable task set: level-NN.json files plus meta.json in one
// directory. When the directory does not exist yet, the library reads from a
// fallback (the built-in tasks) and the first change writes everything there.
type Library struct {
	mu       sync.RWMutex
	id       string // profile, stored form ("" = default); stamped on tasks handed out
	bare     bool   // no meta.json means no categories (profiles), not the built-in ones
	dir      string // "" = read-only
	fallback fs.FS
	tasks    []Task // Level set; kept in file order within each level
	meta     Meta
}

// OpenLibrary loads the task set from dir, or from fallback when dir is empty
// or missing. dir == "" makes the library read-only.
func OpenLibrary(dir string, fallback fs.FS) (*Library, error) {
	if fallback == nil {
		fallback = emptyFS()
	}
	l := &Library{dir: dir, fallback: fallback}
	if err := l.reload(); err != nil {
		return nil, err
	}
	return l, nil
}

// Dir returns the directory changes are written to ("" when read-only).
func (l *Library) Dir() string { return l.dir }

// Writable reports whether the library can be changed.
func (l *Library) Writable() bool { return l.dir != "" }

// OnDisk reports whether the library is read from its directory (false while
// it still shows the fallback set).
func (l *Library) OnDisk() bool {
	if l.dir == "" {
		return false
	}
	st, err := os.Stat(l.dir)
	return err == nil && st.IsDir()
}

func (l *Library) source() fs.FS {
	if l.OnDisk() {
		return os.DirFS(l.dir)
	}
	return l.fallback
}

func (l *Library) reload() error {
	src := l.source()
	files, err := fs.Glob(src, "level-*.json")
	if err != nil {
		return err
	}
	var levels []int
	for _, f := range files {
		if m := levelFilePattern.FindStringSubmatch(f); m != nil {
			n, _ := strconv.Atoi(m[1])
			if n >= 1 && n <= MaxLevel {
				levels = append(levels, n)
			}
		}
	}
	sort.Ints(levels)
	var tasks []Task
	if len(levels) > 0 {
		tasks, err = LoadLevels(src, levels)
		if err != nil && !errors.Is(err, ErrNoTasks) {
			return err
		}
	}
	meta := Meta{}
	if data, err := fs.ReadFile(src, MetaFile); err == nil {
		if err := json.Unmarshal(data, &meta); err != nil {
			return fmt.Errorf("parse %s: %w", MetaFile, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	} else if !l.bare {
		meta.Categories = append([]Category(nil), defaultCategories...)
	}
	l.tasks, l.meta = tasks, normalizeMeta(meta, tasks)
	return nil
}

// Profile returns the profile's stored name ("" = default).
func (l *Library) Profile() string { return l.id }

// Info returns the task set's name and description.
func (l *Library) Info() (name, description string) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.meta.Name, l.meta.Description
}

// SystemPrompt returns the task set's system prompt.
func (l *Library) SystemPrompt() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.meta.SystemPrompt
}

// SetSystemPrompt changes the system prompt sent with every task.
func (l *Library) SetSystemPrompt(prompt string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return ErrReadOnly
	}
	meta := cloneMeta(l.meta)
	meta.SystemPrompt = strings.TrimSpace(prompt)
	return l.commit(l.tasks, meta)
}

// stamp marks a task handed out for a run with its profile and system
// prompt. Called with mu held.
func (l *Library) stamp(t Task) Task {
	t.Profile, t.System = l.id, l.meta.SystemPrompt
	if l.meta.App != nil && l.meta.App.Tool != nil {
		t.ReplySchema = l.meta.App.Tool.ReplySchema
	}
	return t
}

// SetInfo changes the task set's name and description. It also creates the
// folder of a new, empty profile.
func (l *Library) SetInfo(name, description string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return ErrReadOnly
	}
	meta := cloneMeta(l.meta)
	meta.Name, meta.Description = strings.TrimSpace(name), strings.TrimSpace(description)
	return l.commit(l.tasks, meta)
}

// normalizeMeta adds categories used by tasks but not described, and sorts
// and de-duplicates levels.
func normalizeMeta(m Meta, tasks []Task) Meta {
	have := map[string]bool{}
	cats := []Category{}
	for _, c := range m.Categories {
		if c.ID == "" || have[c.ID] {
			continue
		}
		have[c.ID] = true
		cats = append(cats, c)
	}
	for _, t := range tasks {
		if !have[t.Category] {
			have[t.Category] = true
			cats = append(cats, Category{ID: t.Category})
		}
	}
	lv := map[int]LevelInfo{}
	for _, x := range m.Levels {
		if x.Level >= 1 && x.Level <= MaxLevel {
			lv[x.Level] = x
		}
	}
	levels := []LevelInfo{}
	for _, x := range lv {
		levels = append(levels, x)
	}
	sort.Slice(levels, func(i, j int) bool { return levels[i].Level < levels[j].Level })
	return Meta{Name: m.Name, Description: m.Description, SystemPrompt: m.SystemPrompt, Categories: cats, Levels: levels, App: m.App}
}

// Snapshot returns copies of the tasks and meta.
func (l *Library) Snapshot() ([]Task, Meta) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return cloneTasks(l.tasks), cloneMeta(l.meta)
}

// ByID maps task IDs to tasks (with Profile set).
func (l *Library) ByID() map[string]Task {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make(map[string]Task, len(l.tasks))
	for _, t := range cloneTasks(l.tasks) {
		out[t.ID] = l.stamp(t)
	}
	return out
}

// Find returns one task (with Profile set).
func (l *Library) Find(id string) (Task, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, t := range l.tasks {
		if t.ID == id {
			return l.stamp(cloneTasks([]Task{t})[0]), true
		}
	}
	return Task{}, false
}

// Counts returns the number of tasks per level.
func (l *Library) Counts() map[int]int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := map[int]int{}
	for _, t := range l.tasks {
		out[t.Level]++
	}
	return out
}

// Load returns the tasks of the given levels, like LoadLevels.
func (l *Library) Load(levels []int) ([]Task, error) {
	want := map[int]bool{}
	for _, lv := range levels {
		want[lv] = true
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	var out []Task
	for _, lv := range sortedKeys(want) {
		for _, t := range l.tasks {
			if t.Level == lv {
				out = append(out, t)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w in level(s) %v", ErrNoTasks, levels)
	}
	out = cloneTasks(out)
	for i := range out {
		out[i] = l.stamp(out[i])
	}
	return out, nil
}

// Issue is a problem with one task. Index is its position in an import (-1
// for single-task edits).
type Issue struct {
	Index   int    `json:"index"`
	ID      string `json:"id,omitempty"`
	Message string `json:"message"`
}

// ValidationError lists every problem found before anything was changed.
type ValidationError struct{ Issues []Issue }

func (e *ValidationError) Error() string {
	if len(e.Issues) == 1 {
		return e.Issues[0].Message
	}
	return fmt.Sprintf("%d problems, first: %s", len(e.Issues), e.Issues[0].Message)
}

// checkTask validates a task against the known categories. It returns an
// error for anything that makes the task unusable and warnings for quality
// problems that still let it run.
func checkTask(t Task, cats map[string]bool) (warnings []string, err error) {
	if !taskIDPattern.MatchString(t.ID) {
		return nil, fmt.Errorf("task id %q: use 1-64 letters, digits, '.', '_' or '-'", t.ID)
	}
	if t.Level < 1 || t.Level > MaxLevel {
		return nil, fmt.Errorf("task %q: level must be 1-%d (got %d)", t.ID, MaxLevel, t.Level)
	}
	if strings.TrimSpace(t.Prompt) == "" {
		return nil, fmt.Errorf("task %q: prompt is required", t.ID)
	}
	if t.Category == "" {
		return nil, fmt.Errorf("task %q: category is required", t.ID)
	}
	if !cats[t.Category] {
		return nil, fmt.Errorf("task %q: unknown category %q (add it first, or include it in the import's categories)", t.ID, t.Category)
	}
	if err := t.validateBasic(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(t.Gold) == "" {
		return nil, fmt.Errorf("task %q: gold (a known-correct answer) is required so the check can be verified", t.ID)
	}
	if ok, why := t.Check.Evaluate(t.Gold); !ok {
		return nil, fmt.Errorf("task %q: the gold answer %q fails the task's own check (%s)", t.ID, t.Gold, why)
	}
	if t.Example == nil {
		warnings = append(warnings, fmt.Sprintf("task %q has no worked example; runs with the \"example\" prompt will skip it", t.ID))
	} else if ok, _ := t.Check.Evaluate(t.Example.Answer); ok {
		warnings = append(warnings, fmt.Sprintf("task %q: the example's answer also passes the real check, so the example gives the answer away", t.ID))
	}
	return warnings, nil
}

func (l *Library) categorySet(m Meta) map[string]bool {
	out := map[string]bool{}
	for _, c := range m.Categories {
		out[c.ID] = true
	}
	return out
}

func cleanTask(t Task) Task {
	t.ID = strings.TrimSpace(t.ID)
	t.Category = strings.TrimSpace(t.Category)
	t.Prompt = strings.TrimSpace(t.Prompt)
	t.Gold = strings.TrimSpace(t.Gold)
	if t.Example != nil && strings.TrimSpace(t.Example.Prompt) == "" && strings.TrimSpace(t.Example.Answer) == "" {
		t.Example = nil
	}
	if t.Example != nil {
		e := *t.Example
		e.Prompt, e.Answer = strings.TrimSpace(e.Prompt), strings.TrimSpace(e.Answer)
		t.Example = &e
	}
	if len(t.Check.Values) == 0 {
		t.Check.Values = nil
	}
	return t
}

// PutTask creates or replaces a task. oldID names the task being edited
// ("" for a new task); a different t.ID renames it.
func (l *Library) PutTask(oldID string, t Task) (warnings []string, err error) {
	t = cleanTask(t)
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return nil, ErrReadOnly
	}
	warnings, err = checkTask(t, l.categorySet(l.meta))
	if err != nil {
		return nil, err
	}
	tasks := cloneTasks(l.tasks)
	pos := -1
	for i, x := range tasks {
		if oldID != "" && x.ID == oldID {
			pos = i
		} else if x.ID == t.ID {
			if oldID == "" {
				return nil, fmt.Errorf("a task with id %q already exists", t.ID)
			}
			return nil, fmt.Errorf("cannot rename to %q: that id is already used", t.ID)
		}
	}
	if oldID != "" && pos < 0 {
		return nil, fmt.Errorf("task %q not found", oldID)
	}
	if pos >= 0 && tasks[pos].Level == t.Level {
		tasks[pos] = t
	} else {
		if pos >= 0 {
			tasks = append(tasks[:pos], tasks[pos+1:]...)
		}
		tasks = append(tasks, t) // new level: goes to the end of that level
	}
	return warnings, l.commit(tasks, l.meta)
}

// DeleteTask removes a task.
func (l *Library) DeleteTask(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return ErrReadOnly
	}
	tasks := cloneTasks(l.tasks)
	for i, t := range tasks {
		if t.ID == id {
			return l.commit(append(tasks[:i], tasks[i+1:]...), l.meta)
		}
	}
	return fmt.Errorf("task %q not found", id)
}

// PutCategory adds a category or updates its label and description.
func (l *Library) PutCategory(c Category) error {
	c.ID = strings.TrimSpace(c.ID)
	c.Label, c.Description = strings.TrimSpace(c.Label), strings.TrimSpace(c.Description)
	if !categoryIDPattern.MatchString(c.ID) {
		return fmt.Errorf("category id %q: use 1-32 lowercase letters, digits, '_' or '-', starting with a letter", c.ID)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return ErrReadOnly
	}
	meta := cloneMeta(l.meta)
	for i := range meta.Categories {
		if meta.Categories[i].ID == c.ID {
			meta.Categories[i] = c
			return l.commit(l.tasks, meta)
		}
	}
	meta.Categories = append(meta.Categories, c)
	return l.commit(l.tasks, meta)
}

// DeleteCategory removes a category that no task uses.
func (l *Library) DeleteCategory(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return ErrReadOnly
	}
	n := 0
	for _, t := range l.tasks {
		if t.Category == id {
			n++
		}
	}
	if n > 0 {
		return fmt.Errorf("category %q is used by %d task(s); move or delete them first", id, n)
	}
	meta := cloneMeta(l.meta)
	for i, c := range meta.Categories {
		if c.ID == id {
			meta.Categories = append(meta.Categories[:i], meta.Categories[i+1:]...)
			return l.commit(l.tasks, meta)
		}
	}
	return fmt.Errorf("category %q not found", id)
}

// MoveCategory sets the display order of categories. ids must list every
// category exactly once.
func (l *Library) MoveCategory(ids []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return ErrReadOnly
	}
	byID := map[string]Category{}
	for _, c := range l.meta.Categories {
		byID[c.ID] = c
	}
	if len(ids) != len(byID) {
		return fmt.Errorf("order must list all %d categories", len(byID))
	}
	meta := cloneMeta(l.meta)
	meta.Categories = meta.Categories[:0]
	for _, id := range ids {
		c, ok := byID[id]
		if !ok {
			return fmt.Errorf("unknown category %q", id)
		}
		delete(byID, id)
		meta.Categories = append(meta.Categories, c)
	}
	return l.commit(l.tasks, meta)
}

// PutLevel sets a level's name and description (and so adds it to the list
// even before it has tasks).
func (l *Library) PutLevel(x LevelInfo) error {
	if x.Level < 1 || x.Level > MaxLevel {
		return fmt.Errorf("level must be 1-%d", MaxLevel)
	}
	x.Name, x.Description = strings.TrimSpace(x.Name), strings.TrimSpace(x.Description)
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return ErrReadOnly
	}
	meta := cloneMeta(l.meta)
	meta.Levels = upsertLevel(meta.Levels, x)
	return l.commit(l.tasks, meta)
}

// DeleteLevel removes a level that has no tasks.
func (l *Library) DeleteLevel(n int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return ErrReadOnly
	}
	for _, t := range l.tasks {
		if t.Level == n {
			return fmt.Errorf("level %d still has tasks; move or delete them first", n)
		}
	}
	meta := cloneMeta(l.meta)
	for i, x := range meta.Levels {
		if x.Level == n {
			meta.Levels = append(meta.Levels[:i], meta.Levels[i+1:]...)
			return l.commit(l.tasks, meta)
		}
	}
	return fmt.Errorf("level %d not found", n)
}

func upsertLevel(levels []LevelInfo, x LevelInfo) []LevelInfo {
	for i := range levels {
		if levels[i].Level == x.Level {
			levels[i] = x
			return levels
		}
	}
	levels = append(levels, x)
	sort.Slice(levels, func(i, j int) bool { return levels[i].Level < levels[j].Level })
	return levels
}

// Export returns the tasks of the given levels and categories (nil = all)
// with the metadata they use.
func (l *Library) Export(levels []int, categories []string) Bundle {
	l.mu.RLock()
	defer l.mu.RUnlock()
	inLv := setOf(levels)
	inCat := map[string]bool{}
	for _, c := range categories {
		inCat[c] = true
	}
	b := Bundle{Format: BundleFormat, Version: 1, Tasks: []Task{},
		Profile: &ProfileRef{ID: ProfileName(l.id), Name: l.meta.Name, Description: l.meta.Description, SystemPrompt: l.meta.SystemPrompt}}
	usedCat, usedLv := map[string]bool{}, map[int]bool{}
	for _, lv := range l.levelsWithTasks() {
		for _, t := range l.tasks {
			if t.Level != lv || (len(inLv) > 0 && !inLv[t.Level]) || (len(inCat) > 0 && !inCat[t.Category]) {
				continue
			}
			b.Tasks = append(b.Tasks, t)
			usedCat[t.Category], usedLv[t.Level] = true, true
		}
	}
	all := len(inLv) == 0 && len(inCat) == 0
	for _, c := range l.meta.Categories {
		if all || usedCat[c.ID] {
			b.Categories = append(b.Categories, c)
		}
	}
	for _, x := range l.meta.Levels {
		if all || usedLv[x.Level] {
			b.Levels = append(b.Levels, x)
		}
	}
	b.Tasks = cloneTasks(b.Tasks)
	return b
}

func (l *Library) levelsWithTasks() []int {
	seen := map[int]bool{}
	for _, t := range l.tasks {
		seen[t.Level] = true
	}
	return sortedKeys(seen)
}

// ImportOptions control Import.
type ImportOptions struct {
	// Replace deletes every task not in the import. Default: merge (add new
	// IDs, overwrite existing ones).
	Replace bool
	// DryRun reports what would change without writing.
	DryRun bool
	// Level is used for tasks without a level (e.g. a plain level-NN.json).
	Level int
	// SkipInvalid imports the valid tasks and lists the invalid ones in the
	// report's Errors, instead of refusing the whole import. Merge mode only:
	// in replace mode a skipped task would silently drop out of the library.
	// An import with no valid task is still refused.
	SkipInvalid bool
}

// ImportReport says what an import changed (or would change).
type ImportReport struct {
	Applied    bool     `json:"applied"`
	DryRun     bool     `json:"dry_run"`
	Mode       string   `json:"mode"`
	Received   int      `json:"received"`
	Added      []string `json:"added"`
	Updated    []string `json:"updated"`
	Unchanged  int      `json:"unchanged"`
	Removed    []string `json:"removed"`
	Categories []string `json:"new_categories"`
	Levels     []int    `json:"new_levels"`
	Warnings   []string `json:"warnings"`
	Errors     []Issue  `json:"errors"`
	// Skipped counts the tasks left out by SkipInvalid.
	Skipped int `json:"skipped"`
	// SystemPrompt is set when the bundle's profile.system_prompt replaces the
	// task set's system prompt (a refine reply that clarifies the rules).
	SystemPrompt bool `json:"system_prompt_changed,omitempty"`
}

// ParseBundle reads any accepted import shape: a Bundle object, a bare array
// of tasks, or either of those wrapped in a Markdown code fence (as chat
// assistants often reply).
func ParseBundle(data []byte) (Bundle, error) {
	s := strings.TrimSpace(strings.TrimPrefix(string(data), "\uFEFF"))
	if !strings.HasPrefix(s, "{") && !strings.HasPrefix(s, "[") {
		// a chat reply: take the first fenced block
		if i := strings.Index(s, "```"); i >= 0 {
			s = s[i+3:]
			if nl := strings.Index(s, "\n"); nl >= 0 {
				s = s[nl+1:] // drop the language tag
			}
			if j := strings.Index(s, "```"); j >= 0 {
				s = s[:j]
			}
			s = strings.TrimSpace(s)
		}
	}
	var b Bundle
	switch {
	case strings.HasPrefix(s, "["):
		if err := json.Unmarshal([]byte(s), &b.Tasks); err != nil {
			return b, fmt.Errorf("not a JSON array of tasks: %w", err)
		}
	case strings.HasPrefix(s, "{"):
		dec := json.NewDecoder(strings.NewReader(s))
		if err := dec.Decode(&b); err != nil {
			return b, fmt.Errorf("not a task bundle: %w", err)
		}
		if b.Tasks == nil {
			return b, errors.New(`the JSON object has no "tasks" array`)
		}
	default:
		return b, errors.New("expected JSON: a {\"tasks\": [...]} bundle or a [...] array of tasks")
	}
	if b.Format != "" && b.Format != BundleFormat {
		return b, fmt.Errorf("unknown format %q (want %q)", b.Format, BundleFormat)
	}
	return b, nil
}

// Import adds tasks from data. Nothing changes when any task is invalid: the
// report lists every problem instead (unless opt.SkipInvalid).
func (l *Library) Import(data []byte, opt ImportOptions) (ImportReport, error) {
	rep := ImportReport{DryRun: opt.DryRun, Mode: "merge", Added: []string{}, Updated: []string{}, Removed: []string{},
		Categories: []string{}, Levels: []int{}, Warnings: []string{}, Errors: []Issue{}}
	if opt.Replace {
		rep.Mode = "replace"
	}
	b, err := ParseBundle(data)
	if err != nil {
		return rep, err
	}
	rep.Received = len(b.Tasks)
	if len(b.Tasks) == 0 && opt.Replace {
		return rep, errors.New("refusing to replace the library with an empty task list")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() && !opt.DryRun {
		return rep, ErrReadOnly
	}

	meta := cloneMeta(l.meta)
	known := l.categorySet(meta)
	for i, c := range b.Categories {
		c.ID = strings.TrimSpace(c.ID)
		if !categoryIDPattern.MatchString(c.ID) {
			rep.Errors = append(rep.Errors, Issue{Index: -1, Message: fmt.Sprintf("categories[%d]: bad id %q (lowercase letters, digits, '_' or '-')", i, c.ID)})
			continue
		}
		if !known[c.ID] {
			known[c.ID] = true
			meta.Categories = append(meta.Categories, c)
			rep.Categories = append(rep.Categories, c.ID)
			continue
		}
		for j := range meta.Categories { // update texts the import provides
			if meta.Categories[j].ID == c.ID {
				if c.Label != "" {
					meta.Categories[j].Label = c.Label
				}
				if c.Description != "" {
					meta.Categories[j].Description = c.Description
				}
			}
		}
	}
	for _, x := range b.Levels {
		if x.Level < 1 || x.Level > MaxLevel {
			rep.Errors = append(rep.Errors, Issue{Index: -1, Message: fmt.Sprintf("levels: level %d is out of range 1-%d", x.Level, MaxLevel)})
			continue
		}
		meta.Levels = upsertLevel(meta.Levels, x)
	}
	if b.Profile != nil {
		if sp := strings.TrimSpace(b.Profile.SystemPrompt); sp != "" && sp != strings.TrimSpace(meta.SystemPrompt) {
			meta.SystemPrompt = sp
			rep.SystemPrompt = true
		}
	}

	byID := map[string]int{}
	for i, t := range l.tasks {
		byID[t.ID] = i
	}
	hadLevel := map[int]bool{}
	for _, t := range l.tasks {
		hadLevel[t.Level] = true
	}
	seen := map[string]int{}
	var incoming []Task
	for i, t := range b.Tasks {
		t = cleanTask(t)
		if t.Level == 0 {
			t.Level = opt.Level
		}
		if t.Level == 0 {
			rep.Errors = append(rep.Errors, Issue{Index: i, ID: t.ID, Message: fmt.Sprintf("task %q: no level (set \"level\": 1-%d on the task)", t.ID, MaxLevel)})
			continue
		}
		if prev, dup := seen[t.ID]; dup {
			rep.Errors = append(rep.Errors, Issue{Index: i, ID: t.ID, Message: fmt.Sprintf("task id %q appears twice in the import (#%d and #%d)", t.ID, prev+1, i+1)})
			continue
		}
		seen[t.ID] = i
		w, err := checkTask(t, known)
		if err != nil {
			rep.Errors = append(rep.Errors, Issue{Index: i, ID: t.ID, Message: err.Error()})
			continue
		}
		rep.Warnings = append(rep.Warnings, w...)
		incoming = append(incoming, t)
	}
	if len(rep.Errors) > 0 {
		if !opt.SkipInvalid || opt.Replace || len(incoming) == 0 {
			return rep, &ValidationError{Issues: rep.Errors}
		}
		for _, e := range rep.Errors {
			if e.Index >= 0 {
				rep.Skipped++
			}
		}
	}

	var tasks []Task
	if opt.Replace {
		for _, t := range l.tasks {
			if _, keep := seen[t.ID]; !keep {
				rep.Removed = append(rep.Removed, t.ID)
			}
		}
	} else {
		tasks = cloneTasks(l.tasks)
	}
	newLevels := map[int]bool{}
	for _, t := range incoming {
		i, exists := byID[t.ID]
		switch {
		case !exists:
			rep.Added = append(rep.Added, t.ID)
		case sameTask(l.tasks[i], t):
			rep.Unchanged++
		default:
			rep.Updated = append(rep.Updated, t.ID)
		}
		if !hadLevel[t.Level] {
			newLevels[t.Level] = true
		}
		if opt.Replace {
			tasks = append(tasks, t)
			continue
		}
		if exists {
			pos := indexOf(tasks, t.ID)
			if tasks[pos].Level == t.Level {
				tasks[pos] = t
				continue
			}
			tasks = append(tasks[:pos], tasks[pos+1:]...)
		}
		tasks = append(tasks, t)
	}
	rep.Levels = sortedKeys(newLevels)
	if opt.DryRun {
		return rep, nil
	}
	if err := l.commit(tasks, meta); err != nil {
		return rep, err
	}
	rep.Applied = true
	return rep, nil
}

// commit writes the new state to disk, then adopts it. Called with mu held.
func (l *Library) commit(tasks []Task, meta Meta) error {
	if !l.Writable() {
		return ErrReadOnly
	}
	meta = normalizeMeta(meta, tasks)
	files := map[string][]byte{}
	byLevel := map[int][]Task{}
	for _, t := range tasks {
		byLevel[t.Level] = append(byLevel[t.Level], t)
	}
	for lv, ts := range byLevel {
		data, err := encodeLevel(ts)
		if err != nil {
			return err
		}
		files[LevelFile(lv)] = data
	}
	metaData, err := encodeMeta(meta)
	if err != nil {
		return err
	}
	files[MetaFile] = metaData

	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return err
	}
	for name, data := range files {
		p := filepath.Join(l.dir, name)
		if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, data) {
			continue
		}
		tmp := p + ".tmp"
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, p); err != nil {
			return err
		}
	}
	// remove level files that no longer have tasks
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		m := levelFilePattern.FindStringSubmatch(e.Name())
		if m == nil || files[e.Name()] != nil {
			continue
		}
		// only levels 1-MaxLevel are loaded; any other level file was never read, so it isn't ours to remove
		if n, _ := strconv.Atoi(m[1]); n >= 1 && n <= MaxLevel {
			if err := os.Remove(filepath.Join(l.dir, e.Name())); err != nil {
				return err
			}
		}
	}
	l.tasks, l.meta = cloneTasks(tasks), meta
	return nil
}

// encodeLevel writes tasks one per line, in the style of the built-in files.
func encodeLevel(tasks []Task) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("[\n")
	for i, t := range tasks {
		t.Level = 0 // the file name holds the level
		line, err := compactJSON(t)
		if err != nil {
			return nil, err
		}
		b.WriteString("  ")
		b.Write(line)
		if i < len(tasks)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("]\n")
	return b.Bytes(), nil
}

func encodeMeta(m Meta) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("{\n")
	for _, f := range [][2]string{{"name", m.Name}, {"description", m.Description}, {"system_prompt", m.SystemPrompt}} {
		if f[1] != "" {
			v, err := compactJSON(f[1])
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&b, "  %q: %s,\n", f[0], v)
		}
	}
	b.WriteString("  \"categories\": [\n")
	for i, c := range m.Categories {
		line, err := compactJSON(c)
		if err != nil {
			return nil, err
		}
		b.WriteString("    ")
		b.Write(line)
		if i < len(m.Categories)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("  ],\n  \"levels\": [")
	for i, x := range m.Levels {
		line, err := compactJSON(x)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			b.WriteByte('\n')
		}
		b.WriteString("    ")
		b.Write(line)
		if i < len(m.Levels)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	if len(m.Levels) > 0 {
		b.WriteString("  ")
	}
	b.WriteString("]")
	if m.App != nil {
		app, err := json.MarshalIndent(m.App, "  ", "  ")
		if err != nil {
			return nil, err
		}
		b.WriteString(",\n  \"app\": ")
		b.Write(app)
	}
	b.WriteString("\n}\n")
	return b.Bytes(), nil
}

// compactJSON marshals v on one line with a space after ':' and ',' (outside
// strings) and without HTML escaping, matching the hand-written task files.
func compactJSON(v any) ([]byte, error) {
	var raw bytes.Buffer
	enc := json.NewEncoder(&raw)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	src := bytes.TrimSpace(raw.Bytes())
	out := make([]byte, 0, len(src)+len(src)/8)
	inStr, esc := false, false
	for _, c := range src {
		out = append(out, c)
		switch {
		case esc:
			esc = false
		case inStr && c == '\\':
			esc = true
		case c == '"':
			inStr = !inStr
		case !inStr && (c == ':' || c == ','):
			out = append(out, ' ')
		}
	}
	return out, nil
}

func sameTask(a, b Task) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func indexOf(tasks []Task, id string) int {
	for i, t := range tasks {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func cloneTasks(in []Task) []Task {
	out := make([]Task, len(in))
	for i, t := range in {
		if t.Example != nil {
			e := *t.Example
			t.Example = &e
		}
		t.Check.Keys = append([]string(nil), t.Check.Keys...)
		t.Check.AnyWord = append([]string(nil), t.Check.AnyWord...)
		t.Check.Contains = nilIfEmpty(append([]string(nil), t.Check.Contains...))
		t.Check.Excludes = nilIfEmpty(append([]string(nil), t.Check.Excludes...))
		t.Check.OneOf = nilIfEmpty(append([]string(nil), t.Check.OneOf...))
		if len(t.Check.Schema) > 0 {
			t.Check.Schema = append(json.RawMessage(nil), t.Check.Schema...)
		}
		if t.Check.Values != nil {
			v := make(map[string]string, len(t.Check.Values))
			for k, x := range t.Check.Values {
				v[k] = x
			}
			t.Check.Values = v
		}
		if len(t.Check.Keys) == 0 {
			t.Check.Keys = nil
		}
		if len(t.Check.AnyWord) == 0 {
			t.Check.AnyWord = nil
		}
		out[i] = t
	}
	return out
}

func cloneMeta(m Meta) Meta {
	return Meta{Name: m.Name, Description: m.Description, SystemPrompt: m.SystemPrompt,
		Categories: append([]Category{}, m.Categories...), Levels: append([]LevelInfo{}, m.Levels...), App: cloneApp(m.App)}
}

func setOf(levels []int) map[int]bool {
	out := map[int]bool{}
	for _, l := range levels {
		out[l] = true
	}
	return out
}

func sortedKeys(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// emptyFS is the source of a task set that does not exist on disk yet.
func emptyFS() fs.FS { return fstest.MapFS{} }

// ByIDList returns every task (with Profile set).
func (l *Library) ByIDList() []Task {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := cloneTasks(l.tasks)
	for i := range out {
		out[i] = l.stamp(out[i])
	}
	return out
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}
