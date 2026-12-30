package bench

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// AppInfo is what a profile knows about the app it was made for: the parts
// of the description beyond the profile's name and description, how its
// bench is generated, and where the tasks came from. It is kept in meta.json
// and does not change the bench's fingerprint: editing it is not a new
// version of the tasks.
type AppInfo struct {
	// Samples are a few real inputs the app receives, one per paragraph.
	Samples string `json:"samples,omitempty"`
	// ReplyFormat is what a correct reply looks like ("JSON with keys …").
	ReplyFormat string `json:"reply_format,omitempty"`
	// Generation holds the bench generation settings chosen for this app.
	Generation *GenerationSettings `json:"generation,omitempty"`
	// Source says how the tasks were made, newest last.
	Source []Provenance `json:"source,omitempty"`
	// Tool is set when the bench came from a tool's Test models button.
	Tool *ToolInfo `json:"tool,omitempty"`
}

// ToolInfo is what a tool says about the way it uses a model, so a run can
// ask in the same way.
type ToolInfo struct {
	App     string `json:"app"`     // the app the tool belongs to
	Version string `json:"version"` // of the tool's questions
	// ReplySchema is the JSON schema the tool forces replies into.
	ReplySchema json.RawMessage `json:"reply_schema,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
}

// ModelRef names a model on a provider.
type ModelRef struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// GenerationSettings are the Bench generation settings of one app.
type GenerationSettings struct {
	Builder *ModelRef `json:"builder,omitempty"`
	// SecondOpinion has another model answer every new task before saving.
	SecondOpinion *bool     `json:"second_opinion,omitempty"` // nil = on
	SecondModel   *ModelRef `json:"second_model,omitempty"`
	// AIChecks is "auto" (on when the app writes free text), "on" or "off".
	AIChecks   string    `json:"ai_checks,omitempty"`
	Judge      *ModelRef `json:"judge,omitempty"`
	Levels     int       `json:"levels,omitempty"`     // default 5
	Categories int       `json:"categories,omitempty"` // default 4; 0 = let the model choose
	PerCell    int       `json:"per_cell,omitempty"`   // tasks per level per category, default 2
}

// Provenance records one way tasks entered the bench.
type Provenance struct {
	Via     string    `json:"via"` // "copy-prompt", "builder", "import", "manual"
	Builder *ModelRef `json:"builder,omitempty"`
	Tasks   int       `json:"tasks"`
	At      time.Time `json:"at"`
}

// Size returns levels, categories and tasks per cell with defaults applied.
func (g *GenerationSettings) Size() (levels, categories, perCell int) {
	levels, categories, perCell = 5, 4, 2
	if g == nil {
		return
	}
	if g.Levels > 0 {
		levels = g.Levels
	}
	if g.Categories > 0 {
		categories = g.Categories
	}
	if g.PerCell > 0 {
		perCell = g.PerCell
	}
	return
}

func (a *AppInfo) validate() error {
	if a == nil {
		return nil
	}
	if len(a.Samples) > 20000 || len(a.ReplyFormat) > 2000 {
		return fmt.Errorf("samples are limited to 20,000 characters and the reply format to 2,000")
	}
	if g := a.Generation; g != nil {
		switch g.AIChecks {
		case "", "auto", "on", "off":
		default:
			return fmt.Errorf("ai_checks must be auto, on or off")
		}
		if g.Levels < 0 || g.Levels > MaxLevel || g.Categories < 0 || g.Categories > 12 || g.PerCell < 0 || g.PerCell > 10 {
			return fmt.Errorf("size out of range: levels 1-%d, categories 0-12, tasks per cell 1-10", MaxLevel)
		}
	}
	return nil
}

func cloneApp(a *AppInfo) *AppInfo {
	if a == nil {
		return nil
	}
	c := *a
	if a.Generation != nil {
		g := *a.Generation
		c.Generation = &g
	}
	c.Source = append([]Provenance(nil), a.Source...)
	if a.Tool != nil {
		t := *a.Tool
		c.Tool = &t
	}
	return &c
}

// SetApp replaces the profile's app information. Source entries already
// recorded are kept unless the new value lists its own.
func (l *Library) SetApp(app *AppInfo) error {
	if err := app.validate(); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Writable() {
		return ErrReadOnly
	}
	meta := cloneMeta(l.meta)
	next := cloneApp(app)
	if next != nil {
		next.Samples, next.ReplyFormat = strings.TrimSpace(next.Samples), strings.TrimSpace(next.ReplyFormat)
		if next.Tool == nil && meta.App != nil {
			next.Tool = meta.App.Tool // the description form doesn't know it
		}
		if len(next.Source) == 0 && meta.App != nil {
			next.Source = meta.App.Source
		}
	}
	meta.App = next
	return l.commit(l.tasks, meta)
}

// App returns a copy of the profile's app information (nil when it has none).
func (l *Library) App() *AppInfo {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return cloneApp(l.meta.App)
}
