package bench

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// A profile is a separate task set (its own tasks, levels and categories) for
// one use case. The default profile is the tasks/ folder (or the built-in
// tasks); every other profile is a folder under the profiles directory with
// the same layout: level-NN.json files plus meta.json.

var profileIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// ErrProfileNotFound is returned for unknown profile names.
var ErrProfileNotFound = errors.New("profile not found")

// ProfileInfo summarises a profile for lists and the run form.
type ProfileInfo struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Description  string      `json:"description,omitempty"`
	SystemPrompt string      `json:"system_prompt,omitempty"`
	Default      bool        `json:"default"`
	Tasks        int         `json:"tasks"`
	Levels       map[int]int `json:"levels"` // level -> number of tasks
	Categories   []Category  `json:"categories"`
	LevelInfo    []LevelInfo `json:"level_info"`
	Dir          string      `json:"dir"`
	Writable     bool        `json:"writable"`
	OnDisk       bool        `json:"on_disk"`
	// App is the app the bench was made for; nil for benches made by hand.
	App *AppInfo `json:"app,omitempty"`
	// Version fingerprints the current tasks (see TaskSetHashes); runs that
	// recorded the same value used this version of the bench.
	Version string `json:"version,omitempty"`
}

// Profiles holds every task set.
type Profiles struct {
	mu       sync.RWMutex
	root     string // "" = only the default profile
	def      *Library
	libs     map[string]*Library
	Problems []string // profile folders that could not be loaded
}

// OpenProfiles opens the default profile (defaultDir, falling back to
// fallback) and every profile folder under root.
func OpenProfiles(defaultDir string, fallback fs.FS, root string) (*Profiles, error) {
	def, err := OpenLibrary(defaultDir, fallback)
	if err != nil {
		return nil, err
	}
	p := &Profiles{root: root, def: def, libs: map[string]*Library{}}
	if root == "" {
		return p, nil
	}
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		// dot folders (.trash, .tmp-*) and stray names are not profiles
		if !e.IsDir() || !profileIDPattern.MatchString(e.Name()) || e.Name() == DefaultProfile {
			continue
		}
		lib, err := openProfileLibrary(filepath.Join(root, e.Name()), e.Name())
		if err != nil {
			p.Problems = append(p.Problems, fmt.Sprintf("profile %q: %v", e.Name(), err))
			continue
		}
		p.libs[e.Name()] = lib
	}
	return p, nil
}

func openProfileLibrary(dir, id string) (*Library, error) {
	l := &Library{dir: dir, fallback: emptyFS(), id: NormProfile(id), bare: true}
	if err := l.reload(); err != nil {
		return nil, err
	}
	return l, nil
}

// Root returns the profiles directory.
func (p *Profiles) Root() string { return p.root }

// Default returns the default profile.
func (p *Profiles) Default() *Library { return p.def }

// Get returns a profile by API name ("" or "default" = the default profile).
func (p *Profiles) Get(name string) (*Library, error) {
	id := NormProfile(name)
	if id == "" {
		return p.def, nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if l, ok := p.libs[id]; ok {
		return l, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrProfileNotFound, name)
}

// List returns every profile, the default first, then by name.
func (p *Profiles) List() []ProfileInfo {
	p.mu.RLock()
	libs := []*Library{}
	for _, l := range p.libs {
		libs = append(libs, l)
	}
	p.mu.RUnlock()
	out := []ProfileInfo{p.def.summary(true)}
	var rest []ProfileInfo
	for _, l := range libs {
		rest = append(rest, l.summary(false))
	}
	sort.Slice(rest, func(i, j int) bool { return strings.ToLower(rest[i].Name) < strings.ToLower(rest[j].Name) })
	return append(out, rest...)
}

func (l *Library) summary(isDefault bool) ProfileInfo {
	tasks, meta := l.Snapshot()
	info := ProfileInfo{ID: ProfileName(l.id), Name: meta.Name, Description: meta.Description, SystemPrompt: meta.SystemPrompt, Default: isDefault,
		Tasks: len(tasks), Levels: map[int]int{}, Categories: meta.Categories, LevelInfo: meta.Levels,
		Dir: l.dir, Writable: l.Writable(), OnDisk: l.OnDisk(), App: cloneApp(meta.App)}
	if len(tasks) > 0 {
		info.Version = TaskSetHashes(l.ByIDList())[info.ID]
	}
	if info.Name == "" {
		info.Name = info.ID
		if isDefault {
			info.Name = "Default"
		}
	}
	for _, t := range tasks {
		info.Levels[t.Level]++
	}
	return info
}

// CreateProfile describes a new profile. From copies another profile;
// Bundle imports tasks (any shape Import accepts). Both may be empty.
type CreateProfile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	From         string `json:"from"`
	SystemPrompt string `json:"system_prompt"`
	// StandardCategories starts the profile with the ten built-in categories.
	StandardCategories bool `json:"standard_categories"`
	// SkipInvalid imports the bundle's valid tasks and leaves out the rest
	// (each one is listed in the report), instead of refusing the bundle.
	SkipInvalid bool `json:"skip_invalid"`
	// App is the app description (beyond name and description).
	App *AppInfo `json:"app"`
	// Via records how the tasks were made ("copy-prompt", "builder" …) in
	// the app's provenance; empty records nothing.
	Via string `json:"via"`
	// DryRun checks everything, returns the report and creates nothing.
	DryRun bool   `json:"dry_run"`
	Bundle []byte `json:"-"`
}

// Create makes a new profile. It is built in a temporary folder and moved
// into place only when everything succeeded, so a failed import leaves
// nothing behind. The report is set when a bundle was imported.
func (p *Profiles) Create(c CreateProfile) (*Library, *ImportReport, error) {
	if p.root == "" {
		return nil, nil, errors.New("profiles are disabled: start the app with -profiles <folder>")
	}
	c.ID = strings.TrimSpace(c.ID)
	if !profileIDPattern.MatchString(c.ID) || c.ID == DefaultProfile {
		return nil, nil, fmt.Errorf("profile id %q: use 1-40 lowercase letters, digits, '_' or '-' (and not %q)", c.ID, DefaultProfile)
	}
	final := filepath.Join(p.root, c.ID)
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, taken := p.libs[c.ID]; taken {
		return nil, nil, fmt.Errorf("a profile named %q already exists", c.ID)
	}
	if _, err := os.Stat(final); err == nil {
		return nil, nil, fmt.Errorf("folder %s already exists", final)
	}
	if err := os.MkdirAll(p.root, 0o755); err != nil {
		return nil, nil, err
	}
	tmp := filepath.Join(p.root, ".tmp-"+c.ID+"-"+randHex())
	// every way out removes the half-built folder; after the rename below it is gone already
	defer func() { _ = os.RemoveAll(tmp) }()
	lib, err := openProfileLibrary(tmp, c.ID)
	if err != nil {
		return nil, nil, err
	}
	if c.StandardCategories {
		lib.meta.Categories = append([]Category(nil), defaultCategories...)
	}
	if from := strings.TrimSpace(c.From); from != "" {
		src, err := p.getLocked(from)
		if err != nil {
			return nil, nil, err
		}
		// the tasks load and run in their own bench, so they are copied as they are,
		// without an import's stricter rules (a gold answer, for one)
		b := src.Export(nil, nil)
		if err := lib.adopt(b.Tasks, b.Categories, b.Levels); err != nil {
			return nil, nil, fmt.Errorf("copying %q: %w", from, err)
		}
	}
	var rep *ImportReport
	if len(strings.TrimSpace(string(c.Bundle))) > 0 {
		b, err := ParseBundle(c.Bundle)
		if err != nil {
			return nil, nil, err
		}
		if b.Profile != nil { // a shared profile file names itself
			if c.Name == "" {
				c.Name = b.Profile.Name
			}
			if c.Description == "" {
				c.Description = b.Profile.Description
			}
			if c.SystemPrompt == "" {
				c.SystemPrompt = b.Profile.SystemPrompt
			}
		}
		if len(b.Tasks) > 0 {
			r, err := lib.Import(c.Bundle, ImportOptions{SkipInvalid: c.SkipInvalid})
			rep = &r
			if err != nil {
				return nil, rep, err
			}
		} else if err := lib.mergeMeta(b.Categories, b.Levels); err != nil {
			return nil, nil, err
		}
	}
	if strings.TrimSpace(c.Name) == "" {
		c.Name = c.ID
	}
	if err := lib.SetInfo(c.Name, c.Description); err != nil {
		return nil, rep, err
	}
	if c.SystemPrompt != "" {
		if err := lib.SetSystemPrompt(c.SystemPrompt); err != nil {
			return nil, rep, err
		}
	}
	if c.App != nil || c.Via != "" {
		app := cloneApp(c.App)
		if app == nil {
			app = &AppInfo{}
		}
		if c.Via != "" {
			n := 0
			if rep != nil {
				n = len(rep.Added)
			}
			var builder *ModelRef
			if app.Generation != nil && c.Via == "builder" {
				builder = app.Generation.Builder
			}
			app.Source = append(app.Source, Provenance{Via: c.Via, Builder: builder, Tasks: n, At: time.Now().UTC()})
		}
		if err := lib.SetApp(app); err != nil {
			return nil, rep, err
		}
	}
	if c.DryRun {
		return lib, rep, nil
	}
	if err := os.Rename(tmp, final); err != nil {
		return nil, rep, err
	}
	lib, err = openProfileLibrary(final, c.ID)
	if err != nil {
		return nil, rep, err
	}
	p.libs[c.ID] = lib
	return lib, rep, nil
}

func (p *Profiles) getLocked(name string) (*Library, error) {
	id := NormProfile(name)
	if id == "" {
		return p.def, nil
	}
	if l, ok := p.libs[id]; ok {
		return l, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrProfileNotFound, name)
}

// Delete moves a profile's folder to <root>/.trash, so it can be recovered
// by moving it back. The default profile cannot be deleted.
func (p *Profiles) Delete(name string) (string, error) {
	id := NormProfile(name)
	if id == "" {
		return "", errors.New("the default profile cannot be deleted")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	l, ok := p.libs[id]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrProfileNotFound, name)
	}
	trash := filepath.Join(p.root, ".trash")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(trash, id+"-"+time.Now().Format("20060102-150405"))
	if err := os.Rename(l.dir, dest); err != nil {
		return "", err
	}
	delete(p.libs, id)
	return dest, nil
}

// Load returns the tasks of the given levels from each profile (nil = the
// default), with Profile set. Profiles without those levels add nothing.
func (p *Profiles) Load(names []string, levels []int) ([]Task, error) {
	if len(names) == 0 {
		names = []string{DefaultProfile}
	}
	var out []Task
	seen := map[string]bool{}
	for _, n := range names {
		id := NormProfile(n)
		if seen[id] {
			continue
		}
		seen[id] = true
		lib, err := p.Get(n)
		if err != nil {
			return nil, err
		}
		tasks, err := lib.Load(levels)
		if errors.Is(err, ErrNoTasks) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, tasks...)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w in level(s) %v of the chosen profile(s)", ErrNoTasks, levels)
	}
	return out, nil
}

// ProfilesOf lists the profiles of tasks by API name, in first-seen order;
// nil when only the default profile is used (so such runs look as before).
func ProfilesOf(tasks []Task) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range tasks {
		if n := ProfileName(t.Profile); !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) == 1 && out[0] == DefaultProfile {
		return nil
	}
	return out
}

// Fingerprints hashes the whole current task set of every profile the given
// tasks come from (see TaskSetHashes). It hashes every level, not only the
// ones a run uses, so two runs of different levels of an unchanged bench
// record the same fingerprint, and a changed one means the bench was edited.
func (p *Profiles) Fingerprints(tasks []Task) map[string]string {
	var all []Task
	seen := map[string]bool{}
	for _, t := range tasks {
		n := ProfileName(t.Profile)
		if seen[n] {
			continue
		}
		seen[n] = true
		lib, err := p.Get(n)
		if err != nil { // not a loaded profile: fall back to the tasks given
			for _, u := range tasks {
				if ProfileName(u.Profile) == n {
					all = append(all, u)
				}
			}
			continue
		}
		all = append(all, lib.ByIDList()...)
	}
	return TaskSetHashes(all)
}

// Find returns a task of a profile, with Profile set.
func (p *Profiles) Find(profile, id string) (Task, bool) {
	lib, err := p.Get(profile)
	if err != nil {
		return Task{}, false
	}
	return lib.Find(id)
}

// AllCategories lists every profile's categories, the default's first; when
// two profiles share an id, the first label wins.
func (p *Profiles) AllCategories() []Category {
	var out []Category
	seen := map[string]bool{}
	for _, info := range p.List() {
		for _, c := range info.Categories {
			if !seen[c.ID] {
				seen[c.ID] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// mergeMeta adds categories and levels without tasks (for copying or
// importing a profile that has none yet).
func (l *Library) mergeMeta(cats []Category, levels []LevelInfo) error {
	return l.adopt(nil, cats, levels)
}

// adopt replaces the tasks with a copy of tasks (nil keeps the current ones)
// and adds the categories and levels. The tasks are not checked the way an
// import checks them: it is for copying a bench whose tasks already load.
func (l *Library) adopt(tasks []Task, cats []Category, levels []LevelInfo) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if tasks == nil {
		tasks = l.tasks
	} else {
		tasks = cloneTasks(tasks)
	}
	meta := cloneMeta(l.meta)
	have := l.categorySet(meta)
	for _, c := range cats {
		if !categoryIDPattern.MatchString(c.ID) {
			return fmt.Errorf("bad category id %q", c.ID)
		}
		if !have[c.ID] {
			have[c.ID] = true
			meta.Categories = append(meta.Categories, c)
		}
	}
	for _, x := range levels {
		if x.Level >= 1 && x.Level <= MaxLevel {
			meta.Levels = upsertLevel(meta.Levels, x)
		}
	}
	return l.commit(tasks, meta)
}

func randHex() string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Names maps profile API names to display names.
func (p *Profiles) Names() map[string]string {
	out := map[string]string{}
	for _, info := range p.List() {
		out[info.ID] = info.Name
	}
	return out
}
