package bench

import (
	"context"
	"errors"
	"testing"

	"llm-bench/internal/provider"
)

func TestTaskSetHashes(t *testing.T) {
	a := []Task{newTask("x", 1), newTask("y", 2)}
	b := []Task{newTask("y", 2), newTask("x", 1)} // same tasks, other order
	h1, h2 := TaskSetHashes(a), TaskSetHashes(b)
	if h1["default"] == "" || h1["default"] != h2["default"] || len(h1["default"]) != 12 {
		t.Fatalf("hashes = %v %v", h1, h2)
	}
	edited := []Task{newTask("x", 1), newTask("y", 2)}
	edited[1].Check.Expected = "5"
	if TaskSetHashes(edited)["default"] == h1["default"] {
		t.Error("an edited check must change the fingerprint")
	}
	sys := []Task{newTask("x", 1), newTask("y", 2)}
	sys[0].System, sys[1].System = "Be brief.", "Be brief."
	if TaskSetHashes(sys)["default"] == h1["default"] {
		t.Error("a system prompt must change the fingerprint")
	}
	two := []Task{newTask("x", 1), newTask("x", 1)}
	two[1].Profile = "p2"
	if h := TaskSetHashes(two); len(h) != 2 || h["default"] != h["p2"] {
		t.Errorf("per-profile hashes = %v", h)
	}
}

type describer struct {
	fake
	info map[string]provider.ModelInfo
	err  error
}

func (d *describer) Describe(context.Context) (map[string]provider.ModelInfo, error) {
	return d.info, d.err
}

func TestRecordEnvironment(t *testing.T) {
	f := &RunFile{Settings: Settings{Models: []string{"gemma4:e4b", "missing"}}}
	d := &describer{info: map[string]provider.ModelInfo{"gemma4:e4b": {Digest: "dc35", Quantization: "Q4_K_M", SizeBytes: 6_600_000_000}}}
	f.RecordEnvironment(context.Background(), d, TaskSetHashes([]Task{newTask("x", 1)}))
	if f.AppVersion == "" || f.TaskSets["default"] == "" || f.TaskSetsScope != "bench" {
		t.Errorf("record = %+v", f)
	}
	if len(f.ModelInfo) != 1 || f.ModelInfo["gemma4:e4b"].Quantization != "Q4_K_M" {
		t.Errorf("model info = %v", f.ModelInfo)
	}
	// a failing lookup, or a provider that cannot describe, records no models
	g := &RunFile{Settings: Settings{Models: []string{"m"}}}
	g.RecordEnvironment(context.Background(), &describer{err: errors.New("down")}, nil)
	h := &RunFile{Settings: Settings{Models: []string{"m"}}}
	h.RecordEnvironment(context.Background(), &fake{}, nil)
	if g.ModelInfo != nil || h.ModelInfo != nil {
		t.Error("model info recorded without a working lookup")
	}
}
