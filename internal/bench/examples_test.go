package bench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The example profiles must import cleanly: every gold answer passes its
// check, and no worked example gives the real answer away.
func TestExampleProfilesImport(t *testing.T) {
	files, _ := filepath.Glob("../../examples/profiles/*.json")
	if len(files) == 0 {
		t.Fatal("no example profiles")
	}
	p, _ := openTestProfiles(t)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		lib, rep, err := p.Create(CreateProfile{ID: id, Bundle: data})
		if err != nil {
			t.Errorf("%s: %v %+v", id, err, rep)
			continue
		}
		if len(rep.Warnings) > 0 {
			t.Errorf("%s warnings: %v", id, rep.Warnings)
		}
		tasks, meta := lib.Snapshot()
		if len(tasks) < 15 || meta.SystemPrompt == "" || meta.Description == "" {
			t.Errorf("%s: %d tasks, meta %+v", id, len(tasks), meta)
		}
	}
}
