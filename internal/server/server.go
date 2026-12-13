// Package server serves the benchmark dashboard and its JSON API.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"llm-bench/internal/bench"
	"llm-bench/internal/provider"
	"llm-bench/internal/report"
)

// Config wires the server's dependencies.
type Config struct {
	Store *bench.Store
	// Tasks is the task set to read when TasksDir does not exist yet.
	Tasks fs.FS
	// TasksDir is where the default profile is edited ("" = read-only). If it
	// does not exist, the first change creates it from Tasks.
	TasksDir string
	// ProfilesDir holds the other profiles, one folder each ("" = none).
	ProfilesDir   string
	Web           fs.FS
	OllamaURL     string
	OpenRouterKey string
	// NewProvider builds providers; nil uses the real ones. Tests replace it.
	NewProvider func(name string, o ProviderOptions) (provider.Provider, error)
	Log         *slog.Logger
}

// Server is the HTTP application.
type Server struct {
	cfg      Config
	manager  *Manager
	profiles *bench.Profiles
	mux      *http.ServeMux
}

// New loads the task levels and builds the routes.
func New(cfg Config) (*Server, error) {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	profiles, err := bench.OpenProfiles(cfg.TasksDir, cfg.Tasks, cfg.ProfilesDir)
	if err != nil {
		return nil, err
	}
	for _, p := range profiles.Problems {
		cfg.Log.Warn("skipping profile", "problem", p)
	}
	s := &Server{cfg: cfg, manager: NewManager(cfg.Store, cfg.Log), profiles: profiles, mux: http.NewServeMux()}
	if s.cfg.NewProvider == nil {
		s.cfg.NewProvider = s.realProvider
	}
	s.routes()
	return s, nil
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

// Shutdown stops an active run and saves it.
func (s *Server) Shutdown() { s.manager.Shutdown() }

// ProviderOptions are per-run provider settings sent by the dashboard.
type ProviderOptions struct {
	APIKey string `json:"api_key"` // used for this run only, never stored
	// BaseURL overrides an OpenAI-compatible preset's server address.
	BaseURL string `json:"base_url"`
	// IntervalSeconds spaces OpenRouter requests (default 3.2 = under 20/min).
	IntervalSeconds float64 `json:"interval_seconds"`
	// Retries on rate limits and server errors (default 3; 0 = none).
	Retries *int `json:"retries"`
}

func (o ProviderOptions) validate() error {
	if o.IntervalSeconds != 0 && (o.IntervalSeconds < 0.5 || o.IntervalSeconds > 300) {
		return errors.New("seconds between requests must be between 0.5 and 300")
	}
	if o.Retries != nil && (*o.Retries < 0 || *o.Retries > 10) {
		return errors.New("retries must be between 0 and 10")
	}
	return nil
}

func (s *Server) realProvider(name string, o ProviderOptions) (provider.Provider, error) {
	switch name {
	case "ollama":
		return provider.NewOllama(s.cfg.OllamaURL), nil
	case "openrouter":
		opt := provider.OpenRouterOptions{APIKey: o.APIKey, BaseURL: os.Getenv("OPENROUTER_BASE_URL"),
			MinInterval: time.Duration(o.IntervalSeconds * float64(time.Second))}
		if opt.APIKey == "" {
			opt.APIKey = s.cfg.OpenRouterKey
		}
		if o.Retries != nil {
			opt.MaxRetries = *o.Retries
			if opt.MaxRetries == 0 {
				opt.MaxRetries = -1 // explicit "no retries"
			}
		}
		return provider.NewOpenRouter(opt), nil
	case "anthropic":
		key := o.APIKey
		if key == "" {
			key = os.Getenv("ANTHROPIC_API_KEY")
		}
		opt := provider.AnthropicOptions{APIKey: key, BaseURL: os.Getenv("ANTHROPIC_BASE_URL"),
			MinInterval: time.Duration(o.IntervalSeconds * float64(time.Second))}
		if o.Retries != nil {
			opt.MaxRetries = *o.Retries
			if opt.MaxRetries == 0 {
				opt.MaxRetries = -1
			}
		}
		return provider.NewAnthropic(opt), nil
	case "claude-code":
		return provider.NewClaudeCode("")
	}
	preset, ok := provider.LookupPreset(name)
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", name)
	}
	key := o.APIKey
	if key == "" && preset.KeyEnv != "" {
		key = os.Getenv(preset.KeyEnv)
	}
	opt := provider.OpenAIOptions{Preset: preset, BaseURL: o.BaseURL, APIKey: key,
		MinInterval: time.Duration(o.IntervalSeconds * float64(time.Second))}
	if o.Retries != nil {
		opt.MaxRetries = *o.Retries
		if opt.MaxRetries == 0 {
			opt.MaxRetries = -1
		}
	}
	return provider.NewOpenAI(opt)
}

// providerInfo describes a provider choice for the run form.
type providerInfo struct {
	provider.Preset
	KeySet bool `json:"key_set"` // its key variable is set in the server's environment
	// OptIn providers are listed only after the user turns them on in More
	// (the local Claude Code login).
	OptIn bool `json:"opt_in,omitempty"`
	// Available is false when the provider cannot work on this machine.
	Available *bool `json:"available,omitempty"`
	// BuilderOnly providers write and judge benches but are not benchmarked.
	BuilderOnly bool `json:"builder_only,omitempty"`
}

func (s *Server) providerList() []providerInfo {
	out := []providerInfo{
		{Preset: provider.Preset{Name: "ollama", Label: "Ollama (local)", BaseURL: s.cfg.OllamaURL, Local: true, Thinking: "think"}},
		{Preset: provider.Preset{Name: "openrouter", Label: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", KeyEnv: "OPENROUTER_API_KEY",
			NeedsKey: true, Thinking: "reasoning", Interval: 3.2, KeysURL: "https://openrouter.ai/settings/keys",
			Note: "Free models (\":free\"): 20 requests a minute, 50 a day (1,000 after a one-time $10 purchase)."},
			KeySet: s.cfg.OpenRouterKey != ""},
		{Preset: provider.Preset{Name: "anthropic", Label: "Claude API (Anthropic)", BaseURL: "https://api.anthropic.com", KeyEnv: "ANTHROPIC_API_KEY",
			NeedsKey: true, Thinking: provider.ThinkNone, KeysURL: "https://platform.claude.com/settings/keys",
			Note: "Pay per use, billed separately from a Claude Pro or Max plan."},
			KeySet: os.Getenv("ANTHROPIC_API_KEY") != ""},
	}
	for _, p := range provider.Presets {
		if v := os.Getenv(p.EnvBaseURL()); v != "" {
			p.BaseURL = v
		}
		out = append(out, providerInfo{Preset: p, KeySet: p.KeyEnv != "" && os.Getenv(p.KeyEnv) != ""})
	}
	cc := provider.FindClaudeCode() != ""
	out = append(out, providerInfo{Preset: provider.Preset{Name: "claude-code", Label: "Claude (your local Claude Code login)",
		Thinking: provider.ThinkNone, Local: true,
		Note: "Runs your own installed claude command; uses your plan's limits. For writing and checking benches only."},
		OptIn: true, Available: &cc, BuilderOnly: true})
	return out
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.cfg.Web))
	s.mux.HandleFunc("GET /api/info", s.info)
	s.mux.HandleFunc("GET /api/models", s.models)
	s.mux.HandleFunc("GET /api/runs", s.listRuns)
	s.mux.HandleFunc("POST /api/runs", s.startRun)
	s.mux.HandleFunc("GET /api/runs/{id}", s.getRun)
	s.mux.HandleFunc("DELETE /api/runs/{id}", s.deleteRun)
	s.mux.HandleFunc("POST /api/runs/{id}/cancel", s.cancelRun)
	s.mux.HandleFunc("POST /api/runs/{id}/resume", s.resumeRun)
	s.mux.HandleFunc("GET /api/events", s.events)
	s.mux.HandleFunc("POST /api/import", s.importRun)
	s.mux.HandleFunc("GET /api/report", s.report)
	s.appRoutes()
	s.libraryRoutes()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) info(w http.ResponseWriter, _ *http.Request) {
	def := s.profiles.Default()
	_, meta := def.Snapshot()
	all := s.profiles.AllCategories()
	cats := make([]string, len(all))
	for i, c := range all {
		cats[i] = c.ID
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ollama_url":         s.cfg.OllamaURL,
		"openrouter_key_set": s.cfg.OpenRouterKey != "",
		"providers":          s.providerList(),
		"levels":             def.Counts(), // default profile; per profile below
		"categories":         cats,
		"category_info":      all,
		"level_info":         meta.Levels,
		"tasks_writable":     def.Writable(),
		"profiles":           s.profiles.List(),
		"profiles_enabled":   s.profiles.Root() != "",
		"results_dir":        s.cfg.Store.Dir(),
		"active":             s.manager.Active(),
	})
}

func (s *Server) models(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("provider")
	key := r.Header.Get("X-Api-Key")
	if key == "" {
		key = r.Header.Get("X-OpenRouter-Key")
	}
	p, err := s.cfg.NewProvider(name, ProviderOptions{APIKey: key, BaseURL: r.Header.Get("X-Base-Url")})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	list, err := p.Models(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if r.URL.Query().Get("free") == "1" {
		kept := list[:0:0]
		for _, m := range list {
			if m.Free {
				kept = append(kept, m)
			}
		}
		list = kept
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	writeJSON(w, http.StatusOK, map[string]any{"models": list})
}

func (s *Server) listRuns(w http.ResponseWriter, _ *http.Request) {
	list, err := s.cfg.Store.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if a := s.manager.Active(); a != nil {
		for i := range list {
			if list[i].ID == a.ID {
				list[i] = a.Meta()
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": list})
}

type startRequest struct {
	Provider string         `json:"provider"`
	Name     string         `json:"name"`
	Settings bench.Settings `json:"settings"`
	ProviderOptions
}

func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	var req startRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if err := req.Settings.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Provider == "claude-code" {
		writeError(w, http.StatusBadRequest, "Claude Code is for writing and checking benches, not a model to benchmark: it adds its own instructions to every call. Use the Claude API to test Claude models.")
		return
	}
	p, ok := s.provider(w, req.Provider, req.ProviderOptions)
	if !ok {
		return
	}
	tasks, err := s.profiles.Load(req.Settings.Profiles, req.Settings.Levels)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Settings.Levels = bench.LevelsOf(tasks)
	req.Settings.Profiles = bench.ProfilesOf(tasks)
	f, err := s.manager.Start(p, strings.TrimSpace(req.Name), req.Settings, tasks, s.profiles.Fingerprints(tasks))
	if errors.Is(err, ErrBusy) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, f.Meta())
}

// provider builds a provider for a run, writing the error response on failure.
func (s *Server) provider(w http.ResponseWriter, name string, o ProviderOptions) (provider.Provider, bool) {
	if err := o.validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return nil, false
	}
	p, err := s.cfg.NewProvider(name, o)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return nil, false
	}
	if k, ok := p.(interface {
		HasKey() bool
		KeyHint() string
	}); ok && !k.HasKey() {
		writeError(w, http.StatusBadRequest, k.KeyHint())
		return nil, false
	}
	return p, true
}

// resumeRun re-sends a saved run's failed and unsent requests.
func (s *Server) resumeRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if a := s.manager.Active(); a != nil {
		writeError(w, http.StatusConflict, ErrBusy.Error())
		return
	}
	var opts ProviderOptions
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&opts); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	f, err := s.cfg.Store.Load(id)
	if errors.Is(err, bench.ErrNotFound) {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	pending, err := bench.Pending(f, s.profiles.Find)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(pending) == 0 {
		writeError(w, http.StatusBadRequest, "nothing to resume: this run has no errors or unsent requests")
		return
	}
	if opts.BaseURL == "" {
		opts.BaseURL = f.ProviderURL // resume against the same server
	}
	p, ok := s.provider(w, f.Provider, opts)
	if !ok {
		return
	}
	started, err := s.manager.Resume(p, f, pending)
	if errors.Is(err, ErrBusy) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	meta := started.Meta()
	writeJSON(w, http.StatusAccepted, map[string]any{"run": meta, "requests": len(pending)})
}

func (s *Server) load(id string) (*bench.RunFile, error) {
	if a := s.manager.Active(); a != nil && a.ID == id {
		return a, nil
	}
	return s.cfg.Store.Load(id)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	f, err := s.load(r.PathValue("id"))
	if errors.Is(err, bench.ErrNotFound) {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) deleteRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if a := s.manager.Active(); a != nil && a.ID == id {
		writeError(w, http.StatusConflict, "stop the run before deleting it")
		return
	}
	if err := s.cfg.Store.Delete(id); err != nil {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) cancelRun(w http.ResponseWriter, r *http.Request) {
	if !s.manager.Cancel(r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "no such run in progress")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// events streams run progress as Server-Sent Events.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := s.manager.subscribe()
	defer s.manager.unsubscribe(ch)
	fmt.Fprint(w, ": connected\n\n")
	fl.Flush()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		case ev := <-ch:
			data, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", data)
			fl.Flush()
		}
	}
}

func (s *Server) importRun(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := bench.Import(data, r.URL.Query().Get("name"), s.profiles.Default().ByID(), time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.cfg.Store.Save(f); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, f.Meta())
}

// report returns a self-contained HTML dashboard for the chosen runs.
func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	var runs []*bench.RunFile
	for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if id = strings.TrimSpace(id); id == "" {
			continue
		}
		f, err := s.load(id)
		if err != nil {
			writeError(w, http.StatusNotFound, "run "+id+" not found")
			return
		}
		runs = append(runs, f)
	}
	if len(runs) == 0 {
		writeError(w, http.StatusBadRequest, "choose at least one run")
		return
	}
	html, err := report.Build(s.cfg.Web, runs, s.profiles.AllCategories(), s.profiles.Names(), time.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="llm-bench-report-%s.html"`, time.Now().Format("20060102-1504")))
	_, _ = w.Write(html)
}

// DirFS returns os.DirFS(dir) when dir exists, otherwise fallback.
func DirFS(dir string, fallback fs.FS) (fs.FS, bool) {
	if dir == "" {
		return fallback, false
	}
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return os.DirFS(dir), true
	}
	return fallback, false
}
