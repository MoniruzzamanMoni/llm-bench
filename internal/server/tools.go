package server

import (
	"errors"
	"net/http"
	"sort"
	"time"

	"llm-bench/internal/bench"
)

// toolBench takes the text a tool's Test models button copied. dry_run only
// says what it holds.
func (s *Server) toolBench(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text   string `json:"text"`
		DryRun bool   `json:"dry_run"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	t, err := s.profiles.TakeTool([]byte(req.Text), req.DryRun)
	var ve *bench.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case err != nil:
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeJSON(w, http.StatusOK, t)
	}
}

// toolScore is one local model's latest result on a tool's bench.
type toolScore struct {
	Model   string    `json:"model"`
	Passed  int       `json:"passed"`
	Scored  int       `json:"scored"`
	Seconds float64   `json:"seconds"` // per question
	Tested  time.Time `json:"tested"`
}

// toolRanking answers a tool that asks which models were tested for it. Only
// runs on the bench as it is now, with the tool's own settings and a local
// Ollama model, count; so do only nearly complete ones.
func (s *Server) toolRanking(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	out := struct {
		Tool    string      `json:"tool"`
		Found   bool        `json:"found"`
		Version string      `json:"version"`
		Tasks   int         `json:"tasks"`
		Models  []toolScore `json:"models"`
	}{Tool: id, Models: []toolScore{}}
	info := s.profileInfo(id)
	if info == nil || info.App == nil || info.App.Tool == nil {
		writeJSON(w, http.StatusOK, out)
		return
	}
	out.Found, out.Version, out.Tasks = true, info.App.Tool.Version, info.Tasks
	_, rows, err := s.acrossTable()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, row := range rows {
		c := row.Cells[id]
		if c == nil || !c.Current || row.Provider != "ollama" || row.Mode != bench.ModeOff || row.Variant != bench.VariantPlain || c.Scored*4 < info.Tasks*3 {
			continue
		}
		out.Models = append(out.Models, toolScore{row.Model, c.Passed, c.Scored, c.Seconds, c.Created})
	}
	sort.Slice(out.Models, func(i, j int) bool { return out.Models[i].Model < out.Models[j].Model })
	if r.URL.Query().Get("download") == "1" { // to import in the tool on another computer
		w.Header().Set("Content-Disposition", `attachment; filename="`+id+`-results.json"`)
	}
	writeJSON(w, http.StatusOK, out)
}
