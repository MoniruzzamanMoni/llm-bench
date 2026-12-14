package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"llm-bench/internal/bench"
)

// Task library endpoints: list, edit, import and export the task set.
func (s *Server) libraryRoutes() {
	s.mux.HandleFunc("GET /api/library", s.getLibrary)
	s.mux.HandleFunc("POST /api/library/tasks", s.createTask)
	s.mux.HandleFunc("PUT /api/library/tasks/{id}", s.updateTask)
	s.mux.HandleFunc("DELETE /api/library/tasks/{id}", s.deleteTask)
	s.mux.HandleFunc("PUT /api/library/categories", s.orderCategories)
	s.mux.HandleFunc("PUT /api/library/categories/{id}", s.putCategory)
	s.mux.HandleFunc("DELETE /api/library/categories/{id}", s.deleteCategory)
	s.mux.HandleFunc("PUT /api/library/levels/{n}", s.putLevel)
	s.mux.HandleFunc("DELETE /api/library/levels/{n}", s.deleteLevel)
	s.mux.HandleFunc("GET /api/library/export", s.exportLibrary)
	s.mux.HandleFunc("POST /api/library/import", s.importLibrary)
	s.mux.HandleFunc("POST /api/library/check", s.tryCheck)
	s.mux.HandleFunc("POST /api/library/ai-prompt", s.aiPrompt)
	s.mux.HandleFunc("POST /api/library/refine-prompt", s.refinePrompt)
	s.mux.HandleFunc("GET /api/bench-prompt", s.benchPrompt)
	s.mux.HandleFunc("POST /api/apps/prompt", s.appPrompt)
	s.profileRoutes()
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

// libraryError maps library errors to HTTP statuses.
func libraryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, bench.ErrReadOnly):
		writeError(w, http.StatusForbidden, err.Error())
	case strings.Contains(err.Error(), "not found"):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func (s *Server) getLibrary(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	tasks, meta := lib.Snapshot()
	all, err := s.cfg.Store.TaskUsage()
	if err != nil {
		all = map[string]int{}
	}
	usage := map[string]int{} // this profile's task ids -> saved runs
	for _, t := range tasks {
		if n := all[bench.TaskKey(lib.Profile(), t.ID)]; n > 0 {
			usage[t.ID] = n
		}
	}
	name, desc := lib.Info()
	writeJSON(w, http.StatusOK, map[string]any{
		"tasks":         tasks,
		"categories":    meta.Categories,
		"levels":        meta.Levels,
		"writable":      lib.Writable(),
		"dir":           lib.Dir(),
		"on_disk":       lib.OnDisk(),
		"max_level":     bench.MaxLevel,
		"usage":         usage, // task id -> number of saved runs that include it
		"profile":       bench.ProfileName(lib.Profile()),
		"name":          name,
		"description":   desc,
		"system_prompt": lib.SystemPrompt(),
	})
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	var t bench.Task
	if !decodeBody(w, r, &t) {
		return
	}
	warnings, err := lib.PutTask("", t)
	if err != nil {
		libraryError(w, err)
		return
	}
	s.cfg.Log.Info("task added", "id", t.ID, "dir", lib.Dir())
	writeJSON(w, http.StatusCreated, map[string]any{"task": lib.ByID()[strings.TrimSpace(t.ID)], "warnings": nonNil(warnings)})
}

func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	var t bench.Task
	if !decodeBody(w, r, &t) {
		return
	}
	warnings, err := lib.PutTask(r.PathValue("id"), t)
	if err != nil {
		libraryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": lib.ByID()[strings.TrimSpace(t.ID)], "warnings": nonNil(warnings)})
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	if err := lib.DeleteTask(r.PathValue("id")); err != nil {
		libraryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) putCategory(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	var c bench.Category
	if !decodeBody(w, r, &c) {
		return
	}
	c.ID = r.PathValue("id")
	if err := lib.PutCategory(c); err != nil {
		libraryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	if err := lib.DeleteCategory(r.PathValue("id")); err != nil {
		libraryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) orderCategories(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	var req struct {
		Order []string `json:"order"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if err := lib.MoveCategory(req.Order); err != nil {
		libraryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func levelParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 || n > bench.MaxLevel {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("level must be 1-%d", bench.MaxLevel))
		return 0, false
	}
	return n, true
}

func (s *Server) putLevel(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	n, ok2 := levelParam(w, r)
	if !ok2 {
		return
	}
	var x bench.LevelInfo
	if !decodeBody(w, r, &x) {
		return
	}
	x.Level = n
	if err := lib.PutLevel(x); err != nil {
		libraryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteLevel(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	n, ok2 := levelParam(w, r)
	if !ok2 {
		return
	}
	if err := lib.DeleteLevel(n); err != nil {
		libraryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) exportLibrary(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	var levels []int
	if spec := q.Get("levels"); spec != "" && spec != "all" {
		var err error
		if levels, err = bench.ParseLevels(spec); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	var cats []string
	for _, c := range strings.Split(q.Get("categories"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			cats = append(cats, c)
		}
	}
	data, err := json.MarshalIndent(lib.Export(levels, cats), "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if q.Get("download") != "0" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="llm-bench-tasks-%s-%s.json"`, bench.ProfileName(lib.Profile()), time.Now().Format("20060102-1504")))
	}
	_, _ = w.Write(append(data, '\n'))
}

// importLibrary takes a bundle or task array as the body.
// Query: mode=merge|replace, dry_run=1, level=N (for tasks without a level),
// skip_invalid=1 (merge only: import the valid tasks, report the rest).
func (s *Server) importLibrary(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	data, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	opt := bench.ImportOptions{Replace: q.Get("mode") == "replace", DryRun: q.Get("dry_run") == "1", SkipInvalid: q.Get("skip_invalid") == "1"}
	if lv := q.Get("level"); lv != "" {
		if opt.Level, err = strconv.Atoi(lv); err != nil {
			writeError(w, http.StatusBadRequest, "bad level")
			return
		}
	}
	rep, err := lib.Import(data, opt)
	var ve *bench.ValidationError
	switch {
	case errors.As(err, &ve):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "report": rep})
	case err != nil:
		libraryError(w, err)
	default:
		if rep.Applied {
			s.cfg.Log.Info("tasks imported", "mode", rep.Mode, "added", len(rep.Added), "updated", len(rep.Updated),
				"removed", len(rep.Removed), "dir", lib.Dir())
		}
		writeJSON(w, http.StatusOK, map[string]any{"report": rep})
	}
}

// tryCheck scores an answer against a check, so the editor can test checks
// with exactly the scoring the runner uses.
func (s *Server) tryCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Check  bench.Check `json:"check"`
		Answer string      `json:"answer"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if err := req.Check.Validate(); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"pass": false, "reason": "the check itself is invalid: " + err.Error()})
		return
	}
	pass, reason := req.Check.Evaluate(req.Answer)
	writeJSON(w, http.StatusOK, map[string]any{"pass": pass, "reason": reason})
}

func (s *Server) aiPrompt(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	var o bench.AIPromptOptions
	if !decodeBody(w, r, &o) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prompt": lib.AIPrompt(o, s.profiles.Default().ByIDList())})
}

// refinePrompt returns instructions for an assistant to review a run's wrong
// answers against the bench and reply with fixes that Import (merge) reads.
func (s *Server) refinePrompt(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.libFor(w, r)
	if !ok {
		return
	}
	var o bench.RefineOptions
	if !decodeBody(w, r, &o) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prompt": lib.RefinePrompt(o)})
}

// benchPrompt returns the template for having an AI assistant write a whole
// bench that Import bench accepts.
func (s *Server) benchPrompt(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"prompt": bench.BenchPrompt(s.profiles.Default().ByIDList())})
}

// appPrompt returns the bench prompt filled in from an app's description, to
// paste into any assistant (Copy prompt).
func (s *Server) appPrompt(w http.ResponseWriter, r *http.Request) {
	var req bench.AppPrompt
	if !decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Description) == "" {
		writeError(w, http.StatusBadRequest, "the app needs a name and a description")
		return
	}
	if req.Levels < 0 || req.Levels > bench.MaxLevel || req.Categories < 0 || req.Categories > 12 || req.PerCell < 0 || req.PerCell > 10 {
		writeError(w, http.StatusBadRequest, "size out of range")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prompt": bench.BenchPromptFor(s.profiles.Default().ByIDList(), &req)})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// libFor returns the profile named by ?profile= (default: the default
// profile). Names are only looked up in the loaded profiles, never used as
// paths.
func (s *Server) libFor(w http.ResponseWriter, r *http.Request) (*bench.Library, bool) {
	lib, err := s.profiles.Get(r.URL.Query().Get("profile"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return nil, false
	}
	return lib, true
}

func (s *Server) profileRoutes() {
	s.mux.HandleFunc("GET /api/profiles", s.listProfiles)
	s.mux.HandleFunc("POST /api/profiles", s.createProfile)
	s.mux.HandleFunc("PUT /api/profiles/{id}", s.updateProfile)
	s.mux.HandleFunc("DELETE /api/profiles/{id}", s.deleteProfile)
}

func (s *Server) listProfiles(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"profiles": s.profiles.List(), "dir": s.profiles.Root()})
}

// createProfile takes {id, name, description, from, standard_categories,
// bundle}; bundle is a task bundle object/array, or a string holding one (for
// example a pasted chat reply).
func (s *Server) createProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		bench.CreateProfile
		Bundle json.RawMessage `json:"bundle"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	c := req.CreateProfile
	if raw := strings.TrimSpace(string(req.Bundle)); raw != "" && raw != "null" {
		var text string
		if err := json.Unmarshal(req.Bundle, &text); err == nil {
			c.Bundle = []byte(text)
		} else {
			c.Bundle = req.Bundle
		}
	}
	lib, rep, err := s.profiles.Create(c)
	var ve *bench.ValidationError
	switch {
	case errors.As(err, &ve):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "report": rep})
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if c.DryRun {
		writeJSON(w, http.StatusOK, map[string]any{"dry_run": true, "report": rep})
		return
	}
	s.cfg.Log.Info("profile created", "id", c.ID, "dir", lib.Dir())
	writeJSON(w, http.StatusCreated, map[string]any{"profile": s.profileInfo(c.ID), "report": rep})
}

func (s *Server) profileInfo(id string) *bench.ProfileInfo {
	for _, p := range s.profiles.List() {
		if p.ID == bench.ProfileName(id) {
			return &p
		}
	}
	return nil
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	lib, err := s.profiles.Get(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct { // each field: absent = unchanged
		Name         *string         `json:"name"`
		Description  *string         `json:"description"`
		SystemPrompt *string         `json:"system_prompt"`
		App          json.RawMessage `json:"app"` // null clears it
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if len(req.App) > 0 {
		var app *bench.AppInfo
		if err := json.Unmarshal(req.App, &app); err != nil {
			writeError(w, http.StatusBadRequest, "app: "+err.Error())
			return
		}
		if err := lib.SetApp(app); err != nil {
			libraryError(w, err)
			return
		}
	}
	if req.Name != nil || req.Description != nil {
		_, meta := lib.Snapshot()
		name, desc := meta.Name, meta.Description
		if req.Name != nil {
			name = *req.Name
		}
		if req.Description != nil {
			desc = *req.Description
		}
		if err := lib.SetInfo(name, desc); err != nil {
			libraryError(w, err)
			return
		}
	}
	if req.SystemPrompt != nil {
		if err := lib.SetSystemPrompt(*req.SystemPrompt); err != nil {
			libraryError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": s.profileInfo(r.PathValue("id"))})
}

func (s *Server) deleteProfile(w http.ResponseWriter, r *http.Request) {
	dest, err := s.profiles.Delete(r.PathValue("id"))
	if errors.Is(err, bench.ErrProfileNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.cfg.Log.Info("profile deleted", "id", r.PathValue("id"), "moved_to", dest)
	writeJSON(w, http.StatusOK, map[string]any{"moved_to": dest})
}
