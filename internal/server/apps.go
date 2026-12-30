package server

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"llm-bench/internal/bench"
	"llm-bench/internal/provider"
)

func (s *Server) appRoutes() {
	s.mux.HandleFunc("POST /api/providers/test", s.testProvider)
	s.mux.HandleFunc("GET /api/across", s.across)
	s.mux.HandleFunc("POST /api/tools/bench", s.toolBench)
	s.mux.HandleFunc("GET /api/tools/{id}/ranking", s.toolRanking)
}

// testProvider sends one tiny request, so a builder or judge choice can be
// checked before a bench depends on it.
func (s *Server) testProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
		ProviderOptions
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		writeError(w, http.StatusBadRequest, "pick a model to test")
		return
	}
	p, ok := s.provider(w, req.Provider, req.ProviderOptions)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	start := time.Now()
	resp, err := p.Chat(ctx, provider.Request{Model: req.Model, MaxTokens: 64, Timeout: 90 * time.Second,
		Messages: []provider.Message{{Role: "user", Content: "Reply with the single word OK."}}})
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reply": strings.TrimSpace(resp.Content),
		"seconds": time.Since(start).Seconds()})
}

// acrossCell is one model configuration on one app's bench.
type acrossCell struct {
	RunID   string                `json:"run_id"`
	RunName string                `json:"run_name,omitempty"`
	Created time.Time             `json:"created"`
	Current bool                  `json:"current"` // the run used the bench's current version
	Passed  int                   `json:"passed"`
	Scored  int                   `json:"scored"`
	Seconds float64               `json:"avg_seconds"`
	Levels  map[int]*passCount    `json:"levels"`
	Cats    map[string]*passCount `json:"categories"`
}

type passCount struct {
	Passed int `json:"passed"`
	Scored int `json:"scored"`
}

type acrossRow struct {
	Key      string                 `json:"key"`
	Provider string                 `json:"provider"`
	Model    string                 `json:"model"`
	Mode     string                 `json:"mode"`
	Variant  string                 `json:"variant"`
	Size     int64                  `json:"size_bytes,omitempty"`
	Cells    map[string]*acrossCell `json:"cells"` // by profile API name
}

type acrossApp struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Tasks   int    `json:"tasks"`
	Exists  bool   `json:"exists"` // false: only known from old runs
}

// across builds the Models across apps table: for every model configuration
// and app, the latest run on the bench's current version (or, when there is
// none, the latest run on an older version, marked not current). Errors and
// skipped requests are not scored, as in the result views.
func (s *Server) across(w http.ResponseWriter, _ *http.Request) {
	apps, rows, err := s.acrossTable()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps, "rows": rows})
}

func (s *Server) acrossTable() ([]*acrossApp, []*acrossRow, error) {
	apps := map[string]*acrossApp{}
	var order []string
	for _, p := range s.profiles.List() {
		apps[p.ID] = &acrossApp{ID: p.ID, Name: p.Name, Version: p.Version, Tasks: p.Tasks, Exists: true}
		order = append(order, p.ID)
	}
	metas, err := s.cfg.Store.List()
	if err != nil {
		return nil, nil, err
	}
	rows := map[string]*acrossRow{}
	for _, m := range metas {
		f, err := s.cfg.Store.Load(m.ID)
		if err != nil || f.Status == bench.StatusRunning {
			continue
		}
		// one cell per configuration and profile in this run
		cells := map[[2]string]*acrossCell{}
		secs := map[[2]string]float64{}
		for _, r := range f.Results {
			if r.Skipped || r.Error != "" || r.CutOff() {
				continue
			}
			prof := bench.ProfileName(r.Profile)
			key := r.Provider + "|" + r.Model + "|" + r.Mode + "|" + r.Variant
			row := rows[key]
			if row == nil {
				row = &acrossRow{Key: key, Provider: r.Provider, Model: r.Model, Mode: r.Mode, Variant: r.Variant, Cells: map[string]*acrossCell{}}
				rows[key] = row
			}
			if info, ok := f.ModelInfo[r.Model]; ok && info.SizeBytes > 0 {
				row.Size = info.SizeBytes
			}
			ck := [2]string{key, prof}
			c := cells[ck]
			if c == nil {
				c = &acrossCell{RunID: f.ID, RunName: f.Name, Created: f.Created, Levels: map[int]*passCount{}, Cats: map[string]*passCount{}}
				cells[ck] = c
			}
			c.Scored++
			secs[ck] += r.Seconds
			if c.Levels[r.Level] == nil {
				c.Levels[r.Level] = &passCount{}
			}
			if c.Cats[r.Category] == nil {
				c.Cats[r.Category] = &passCount{}
			}
			c.Levels[r.Level].Scored++
			c.Cats[r.Category].Scored++
			if r.Pass {
				c.Passed++
				c.Levels[r.Level].Passed++
				c.Cats[r.Category].Passed++
			}
		}
		for ck, c := range cells {
			prof := ck[1]
			c.Seconds = secs[ck] / float64(c.Scored)
			app := apps[prof]
			if app == nil {
				app = &acrossApp{ID: prof, Name: prof}
				apps[prof] = app
				order = append(order, prof)
			}
			c.Current = f.TaskSetsScope == "bench" && app.Version != "" && f.TaskSets[prof] == app.Version
			row := rows[ck[0]]
			if old := row.Cells[prof]; old == nil || better(c, old) {
				row.Cells[prof] = c
			}
		}
	}
	outRows := make([]*acrossRow, 0, len(rows))
	for _, r := range rows {
		outRows = append(outRows, r)
	}
	sort.Slice(outRows, func(i, j int) bool { return outRows[i].Key < outRows[j].Key })
	outApps := make([]*acrossApp, 0, len(order))
	for _, id := range order {
		outApps = append(outApps, apps[id])
	}
	return outApps, outRows, nil
}

// better reports whether cell a should replace b: a run on the current bench
// beats one on an older version; otherwise the newer run wins.
func better(a, b *acrossCell) bool {
	if a.Current != b.Current {
		return a.Current
	}
	return a.Created.After(b.Created)
}
