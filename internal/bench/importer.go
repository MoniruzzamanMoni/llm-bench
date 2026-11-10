package bench

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Import converts uploaded JSON into a RunFile. It accepts this app's own run
// files and the bench-*.json files written by the Local AI Workbench
// (`make bench`). byID maps task IDs to tasks so old results get categories
// and levels.
func Import(data []byte, name string, byID map[string]Task, now time.Time) (*RunFile, error) {
	var probe struct {
		Version int               `json:"version"`
		Results []json.RawMessage `json:"results"`
		Summary json.RawMessage   `json:"summary"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("not a JSON results file: %w", err)
	}
	if len(probe.Results) == 0 {
		return nil, errors.New("the file has no results")
	}
	if probe.Version >= 1 {
		var f RunFile
		if err := json.Unmarshal(data, &f); err != nil {
			return nil, err
		}
		f.ID = NewID(now)
		if f.Status == StatusRunning {
			f.Status = StatusCancelled
		}
		return &f, nil
	}
	return importWorkbench(data, name, byID, now)
}

type workbenchResult struct {
	Model            string  `json:"model"`
	Mode             string  `json:"mode"`
	Variant          string  `json:"variant"`
	Level            int     `json:"level"`
	TaskID           string  `json:"task_id"`
	Run              int     `json:"run"`
	Response         string  `json:"response"`
	Pass             bool    `json:"pass"`
	Reason           string  `json:"reason"`
	Error            string  `json:"error"`
	Skipped          bool    `json:"skipped"`
	DoneReason       string  `json:"done_reason"`
	WallSeconds      float64 `json:"wall_seconds"`
	LoadSeconds      float64 `json:"load_seconds"`
	EvalSeconds      float64 `json:"eval_seconds"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	ThinkingChars    int     `json:"thinking_chars"`
	TokensPerSecond  float64 `json:"tokens_per_second"`
}

func importWorkbench(data []byte, name string, byID map[string]Task, now time.Time) (*RunFile, error) {
	var in struct {
		Results []workbenchResult `json:"results"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, err
	}
	f := &RunFile{Version: 1, ID: NewID(now), Name: name, Created: now, Status: StatusDone,
		Provider: "ollama", Imported: "local-ai-workbench"}
	models, modes, variants, levels := set(), set(), set(), map[int]bool{}
	tasksSeen := map[string]bool{}
	maxRun := 1
	for _, w := range in.Results {
		t, ok := byID[w.TaskID]
		if !ok {
			return nil, fmt.Errorf("unknown task %q: this file was made with a different task set", w.TaskID)
		}
		variant := w.Variant
		if variant == "" {
			variant = VariantPlain
		}
		r := Result{Provider: "ollama", Model: w.Model, Mode: w.Mode, Variant: variant, Level: t.Level,
			Category: t.Category, TaskID: w.TaskID, Run: max(w.Run, 1), Response: w.Response, Pass: w.Pass,
			Reason: w.Reason, Error: w.Error, Skipped: w.Skipped, DoneReason: w.DoneReason,
			Seconds: w.WallSeconds, LoadSeconds: w.LoadSeconds, EvalSeconds: w.EvalSeconds,
			PromptTokens: w.PromptTokens, CompletionTokens: w.CompletionTokens, ReasoningChars: w.ThinkingChars}
		r.TokensPerSecond, r.TPSSource = tokensPerSecond(&r)
		f.Results = append(f.Results, r)
		models.add(w.Model)
		modes.add(w.Mode)
		variants.add(variant)
		levels[t.Level] = true
		maxRun = max(maxRun, r.Run)
		if !tasksSeen[t.ID] {
			tasksSeen[t.ID] = true
			f.Tasks = append(f.Tasks, TaskInfo{ID: t.ID, Level: t.Level, Category: t.Category, Prompt: t.Prompt})
		}
	}
	f.Settings = Settings{Models: models.list, Modes: modes.list, Variants: variants.list, Runs: maxRun}
	for l := range levels {
		f.Settings.Levels = append(f.Settings.Levels, l)
	}
	sort.Ints(f.Settings.Levels)
	sort.Slice(f.Tasks, func(i, j int) bool {
		if f.Tasks[i].Level != f.Tasks[j].Level {
			return f.Tasks[i].Level < f.Tasks[j].Level
		}
		return f.Tasks[i].ID < f.Tasks[j].ID
	})
	f.Total = len(f.Results)
	if f.Name == "" {
		f.Name = "Imported " + strings.Join(models.list, ", ")
	}
	return f, nil
}

type orderedSet struct {
	seen map[string]bool
	list []string
}

func set() *orderedSet { return &orderedSet{seen: map[string]bool{}} }

func (s *orderedSet) add(v string) {
	if v != "" && !s.seen[v] {
		s.seen[v] = true
		s.list = append(s.list, v)
	}
}
