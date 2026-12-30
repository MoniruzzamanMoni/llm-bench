package bench

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// A tool, such as Redact in Private AI Tools, can hand over its own test
// questions: a bundle with "tool" set and a profile that names the bench. Its
// task IDs start with the bench's ID and a dot, so tasks a person adds here
// are told apart and stay when the tool sends a newer version.

// ErrNoTool means the text isn't a tool's bench.
var ErrNoTool = errors.New("this isn't the text that a tool's Test models button copies. Press the button in the tool again, then paste here")

// ToolBench says what taking a tool's bench did, or would do.
type ToolBench struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	App         string `json:"app"`
	State       string `json:"state"` // "new", "same" or "changed"
	Tasks       int    `json:"tasks"`
	Kept        int    `json:"kept"` // tasks added here that stay
}

// TakeTool creates or updates the bench of a tool.
func (p *Profiles) TakeTool(text []byte, dryRun bool) (*ToolBench, error) {
	b, err := ParseBundle(text)
	if err != nil || b.Tool == nil || b.Profile == nil || strings.TrimSpace(b.Profile.ID) == "" {
		return nil, ErrNoTool
	}
	if b.Tool.MaxTokens < 0 || b.Tool.MaxTokens > 100000 || (len(b.Tool.ReplySchema) > 0 && !json.Valid(b.Tool.ReplySchema)) {
		return nil, ErrNoTool
	}
	id := b.Profile.ID
	for _, t := range b.Tasks {
		if !strings.HasPrefix(t.ID, id+".") {
			return nil, fmt.Errorf("task %q doesn't belong to %q", t.ID, id)
		}
	}
	out := &ToolBench{ID: id, Name: b.Profile.Name, Description: b.Profile.Description, App: b.Tool.App, State: "new", Tasks: len(b.Tasks)}
	app := &AppInfo{Tool: b.Tool, Source: []Provenance{{Via: "tool", Tasks: len(b.Tasks), At: time.Now().UTC()}}}

	lib, err := p.Get(id)
	if errors.Is(err, ErrProfileNotFound) {
		_, _, err := p.Create(CreateProfile{ID: id, App: app, Bundle: text, DryRun: dryRun})
		return out, err
	}
	if err != nil {
		return nil, err
	}
	old, meta := lib.Snapshot()
	if meta.App == nil || meta.App.Tool == nil {
		return nil, fmt.Errorf("you already have another bench called %q", id)
	}
	for _, t := range old {
		if !strings.HasPrefix(t.ID, id+".") {
			b.Tasks = append(b.Tasks, t)
			out.Kept++
		}
	}
	if meta.App.Tool.Version == b.Tool.Version {
		out.State = "same"
	} else {
		out.State = "changed"
	}
	if dryRun {
		return out, nil
	}
	data, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	if _, err := lib.Import(data, ImportOptions{Replace: true}); err != nil {
		return nil, err
	}
	if err := lib.SetInfo(b.Profile.Name, b.Profile.Description); err != nil {
		return nil, err
	}
	next := cloneApp(meta.App)
	next.Tool = b.Tool
	if out.State == "changed" {
		next.Source = append(next.Source, app.Source...)
	}
	return out, lib.SetApp(next)
}
