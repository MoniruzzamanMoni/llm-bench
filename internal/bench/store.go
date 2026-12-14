package bench

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"llm-bench/internal/provider"
)

// Run statuses.
const (
	StatusRunning   = "running"
	StatusDone      = "done"
	StatusCancelled = "cancelled"
	StatusFailed    = "failed"
)

// TaskInfo is the part of a task stored with results, for the dashboard.
type TaskInfo struct {
	ID       string `json:"id"`
	Profile  string `json:"profile,omitempty"` // "" = default profile
	Level    int    `json:"level"`
	Category string `json:"category"`
	Prompt   string `json:"prompt"`
	// Check is how answers were scored when the run was made (absent in
	// older runs), so a run can be re-read without the current task set.
	Check *Check `json:"check,omitempty"`
}

// RunFile is one benchmark run as stored on disk.
type RunFile struct {
	Version  int        `json:"version"`
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Created  time.Time  `json:"created"`
	Finished *time.Time `json:"finished,omitempty"`
	Status   string     `json:"status"`
	Error    string     `json:"error,omitempty"`
	Provider string     `json:"provider"`
	// ProviderURL is the server address for OpenAI-compatible providers, kept
	// so a run can be resumed against the same server. Never holds a key.
	ProviderURL string     `json:"provider_url,omitempty"`
	Settings    Settings   `json:"settings"`
	Total       int        `json:"total"`
	Tasks       []TaskInfo `json:"tasks"`
	// AppVersion is the llm-bench build that made the run.
	AppVersion string `json:"app_version,omitempty"`
	// ModelInfo records the exact build of each model (local servers only).
	ModelInfo map[string]provider.ModelInfo `json:"model_info,omitempty"`
	// TaskSets fingerprints each profile's tasks (see TaskSetHashes). With
	// TaskSetsScope "bench" it covers the whole bench (Profiles.Fingerprints):
	// runs with the same fingerprint used the same version of the bench.
	// Older runs (no scope) hashed only the levels they ran, so they compare
	// only with runs of the same levels.
	TaskSets      map[string]string `json:"task_sets,omitempty"`
	TaskSetsScope string            `json:"task_sets_scope,omitempty"`
	// SystemPrompts holds the system prompt used per profile (by API name);
	// resuming sends the same one even if the profile changed since.
	SystemPrompts map[string]string `json:"system_prompts,omitempty"`
	Results       []Result          `json:"results"`
	Imported      string            `json:"imported,omitempty"` // source format when converted from another tool
}

// RunMeta is the summary shown in run lists.
type RunMeta struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Created  time.Time `json:"created"`
	Status   string    `json:"status"`
	Error    string    `json:"error,omitempty"`
	Provider string    `json:"provider"`
	Models   []string  `json:"models"`
	Levels   []int     `json:"levels"`
	Profiles []string  `json:"profiles"` // task sets used, by API name
	// Reproducibility record, see RunFile.
	AppVersion string                        `json:"app_version,omitempty"`
	ModelInfo  map[string]provider.ModelInfo `json:"model_info,omitempty"`
	TaskSets   map[string]string             `json:"task_sets,omitempty"`
	Done       int                           `json:"done"`
	Total      int                           `json:"total"`
	Passed     int                           `json:"passed"`
	Scored     int                           `json:"scored"`
	// Errors counts requests that ended in an error (rate limits, timeouts …).
	Errors int `json:"errors"`
	// CutOff counts wrong answers that hit the token cap: not scored.
	CutOff int `json:"cut_off,omitempty"`
	// Resumable is how many requests resuming would send: errors plus, for runs
	// made by this app, requests never sent because the run stopped early.
	Resumable int    `json:"resumable"`
	Imported  string `json:"imported,omitempty"`
}

// Meta summarises a run.
func (f *RunFile) Meta() RunMeta {
	m := RunMeta{ID: f.ID, Name: f.Name, Created: f.Created, Status: f.Status, Error: f.Error,
		Provider: f.Provider, Models: f.Settings.Models, Levels: f.Settings.Levels, Profiles: f.ProfileNames(),
		Done: len(f.Results), Total: f.Total, Imported: f.Imported,
		AppVersion: f.AppVersion, ModelInfo: f.ModelInfo, TaskSets: f.TaskSets}
	for _, r := range f.Results {
		if r.Skipped {
			continue
		}
		if r.Error != "" {
			m.Errors++
			continue
		}
		if r.CutOff() {
			m.CutOff++
			continue
		}
		m.Scored++
		if r.Pass {
			m.Passed++
		}
	}
	m.Resumable = m.Errors
	if f.Imported == "" && f.Total > len(f.Results) {
		m.Resumable += f.Total - len(f.Results)
	}
	return m
}

// ProfileNames lists the run's task sets by API name ("default" for runs
// made before profiles existed).
func (f *RunFile) ProfileNames() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if n := ProfileName(p); !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, p := range f.Settings.Profiles {
		add(p)
	}
	for _, t := range f.Tasks {
		add(t.Profile)
	}
	if len(out) == 0 {
		add("")
	}
	return out
}

// SystemPromptsOf collects the system prompts of tasks by profile name.
func SystemPromptsOf(tasks []Task) map[string]string {
	var out map[string]string
	for _, t := range tasks {
		if t.System != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[ProfileName(t.Profile)] = t.System
		}
	}
	return out
}

// TaskInfos converts tasks for storage.
func TaskInfos(tasks []Task) []TaskInfo {
	out := make([]TaskInfo, len(tasks))
	for i, t := range tasks {
		c := t.Check
		out[i] = TaskInfo{ID: t.ID, Profile: NormProfile(t.Profile), Level: t.Level, Category: t.Category, Prompt: t.Prompt, Check: &c}
	}
	return out
}

var idPattern = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9a-f]{4}$`)

// NewID returns a sortable, filename-safe run ID.
func NewID(t time.Time) string {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return t.Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
}

// ErrNotFound is returned for unknown run IDs.
var ErrNotFound = errors.New("run not found")

// Store keeps runs as JSON files in a directory.
type Store struct {
	dir string
	mu  sync.Mutex
}

// NewStore creates dir if needed.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

// Dir returns the results directory.
func (s *Store) Dir() string { return s.dir }

func (s *Store) path(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", ErrNotFound
	}
	return filepath.Join(s.dir, id+".json"), nil
}

// Save writes a run atomically.
func (s *Store) Save(f *RunFile) error {
	p, err := s.path(f.ID)
	if err != nil {
		return fmt.Errorf("invalid run id %q", f.ID)
	}
	data, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Load reads one run.
func (s *Store) Load(id string) (*RunFile, error) {
	p, err := s.path(id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var f RunFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(p), err)
	}
	return &f, nil
}

// List returns all runs, newest first. Unreadable files are skipped.
func (s *Store) List() ([]RunMeta, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	out := []RunMeta{}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !idPattern.MatchString(id) {
			continue
		}
		f, err := s.Load(id)
		if err != nil {
			continue
		}
		out = append(out, f.Meta())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

// TaskUsage counts, per TaskKey(profile, id), the saved runs that include the task.
func (s *Store) TaskUsage() (map[string]int, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !idPattern.MatchString(id) {
			continue
		}
		f, err := s.Load(id)
		if err != nil {
			continue
		}
		seen := map[string]bool{}
		for _, t := range f.Tasks {
			seen[TaskKey(t.Profile, t.ID)] = true
		}
		for _, r := range f.Results {
			seen[TaskKey(r.Profile, r.TaskID)] = true
		}
		for tid := range seen {
			out[tid]++
		}
	}
	return out, nil
}

// Delete removes a run.
func (s *Store) Delete(id string) error {
	p, err := s.path(id)
	if err != nil {
		return err
	}
	err = os.Remove(p)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	return err
}
