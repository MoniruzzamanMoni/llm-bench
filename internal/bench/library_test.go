package bench

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copyTasks copies the repo's task files into a temp dir.
func copyTasks(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "tasks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("testdata/tasks")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join("testdata/tasks", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func newTask(id string, level int) Task {
	return Task{ID: id, Level: level, Category: "math", Prompt: "What is 2 + 2? Reply with only the number.",
		Check: Check{Type: "equals", Expected: "4"}, Gold: "4",
		Example: &Example{Prompt: "What is 3 + 3? Reply with only the number.", Answer: "6"}}
}

func TestLibraryFilesRoundTripByteForByte(t *testing.T) {
	lib, err := OpenLibrary("", os.DirFS("testdata/tasks"))
	if err != nil {
		t.Fatal(err)
	}
	tasks, meta := lib.Snapshot()
	byLevel := map[int][]Task{}
	for _, tk := range tasks {
		byLevel[tk.Level] = append(byLevel[tk.Level], tk)
	}
	for lv, ts := range byLevel {
		got, err := encodeLevel(ts)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := os.ReadFile(filepath.Join("testdata/tasks", LevelFile(lv)))
		if string(got) != string(want) {
			t.Errorf("%s would be rewritten differently; first lines:\n%.300s\nvs\n%.300s", LevelFile(lv), got, want)
		}
	}
	got, _ := encodeMeta(meta)
	want, _ := os.ReadFile("testdata/tasks/meta.json")
	if string(got) != string(want) {
		t.Errorf("meta.json would be rewritten:\n%s", got)
	}
}

func TestLibrarySeedsDirectoryOnFirstWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new-tasks")
	lib, err := OpenLibrary(dir, os.DirFS("testdata/tasks"))
	if err != nil {
		t.Fatal(err)
	}
	if lib.OnDisk() || len(lib.ByID()) != 100 {
		t.Fatalf("should read the fallback set: ondisk=%v n=%d", lib.OnDisk(), len(lib.ByID()))
	}
	if _, err := lib.PutTask("", newTask("my-1", 3)); err != nil {
		t.Fatal(err)
	}
	if !lib.OnDisk() {
		t.Fatal("directory not created")
	}
	re, err := OpenLibrary(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(re.ByID()); n != 101 {
		t.Fatalf("reopened library has %d tasks, want 101", n)
	}
	if c := re.Counts(); c[3] != 11 || c[1] != 10 {
		t.Errorf("counts = %v", c)
	}
	// unchanged level files keep their exact bytes
	a, _ := os.ReadFile(filepath.Join(dir, "level-01.json"))
	b, _ := os.ReadFile("testdata/tasks/level-01.json")
	if string(a) != string(b) {
		t.Error("level-01.json changed although none of its tasks did")
	}
}

func TestLibraryTaskRules(t *testing.T) {
	lib, err := OpenLibrary(copyTasks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	bad := newTask("x1", 2)
	bad.Gold = "5"
	if _, err := lib.PutTask("", bad); err == nil || !strings.Contains(err.Error(), "gold") {
		t.Errorf("gold that fails its check must be rejected: %v", err)
	}
	bad = newTask("x1", 2)
	bad.Category = "nope"
	if _, err := lib.PutTask("", bad); err == nil || !strings.Contains(err.Error(), "unknown category") {
		t.Errorf("unknown category: %v", err)
	}
	if _, err := lib.PutTask("", newTask("l04-math", 2)); err == nil {
		t.Error("duplicate id must be rejected")
	}
	noEx := newTask("x2", 2)
	noEx.Example = nil
	w, err := lib.PutTask("", noEx)
	if err != nil || len(w) != 1 {
		t.Errorf("missing example is a warning: %v %v", w, err)
	}
	// rename and move to another level
	moved := newTask("x2-renamed", 12)
	if _, err := lib.PutTask("x2", moved); err != nil {
		t.Fatal(err)
	}
	ids := lib.ByID()
	if _, ok := ids["x2"]; ok || ids["x2-renamed"].Level != 12 {
		t.Errorf("rename/move failed: %+v", ids["x2-renamed"])
	}
	if _, err := os.Stat(filepath.Join(lib.Dir(), "level-12.json")); err != nil {
		t.Error("level-12.json not written")
	}
	if err := lib.DeleteLevel(12); err == nil {
		t.Error("deleting a level with tasks must fail")
	}
	if err := lib.DeleteTask("x2-renamed"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lib.Dir(), "level-12.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("empty level file should be removed")
	}
	if err := lib.DeleteCategory("math"); err == nil {
		t.Error("deleting a used category must fail")
	}
	if err := lib.PutCategory(Category{ID: "Bad Id"}); err == nil {
		t.Error("bad category id accepted")
	}
	if err := lib.PutCategory(Category{ID: "translate", Label: "Translation"}); err != nil {
		t.Fatal(err)
	}
	if err := lib.PutLevel(LevelInfo{Level: 11, Name: "Expert"}); err != nil {
		t.Fatal(err)
	}
	_, meta := lib.Snapshot()
	if last := meta.Categories[len(meta.Categories)-1]; last.ID != "translate" || meta.Levels[0].Name != "Expert" {
		t.Errorf("meta = %+v", meta)
	}
	if err := lib.DeleteCategory("translate"); err != nil {
		t.Error(err)
	}

	// every task of a level deleted: the library and LoadLevels still work
	for id, tk := range lib.ByID() {
		if tk.Level == 1 {
			if err := lib.DeleteTask(id); err != nil {
				t.Fatal(err)
			}
		}
	}
	re, err := OpenLibrary(lib.Dir(), nil)
	if err != nil {
		t.Fatalf("reopen after emptying level 1: %v", err)
	}
	all, _ := ParseLevels("all")
	if tasks, err := re.Load(all); err != nil || len(tasks) != 90 {
		t.Errorf("load all = %d, %v", len(tasks), err)
	}
	if _, err := re.Load([]int{1}); !errors.Is(err, ErrNoTasks) {
		t.Errorf("empty level: %v", err)
	}
	if _, err := LoadLevels(os.DirFS(lib.Dir()), all); err != nil {
		t.Errorf("LoadLevels on edited dir: %v", err)
	}
}

func TestLibraryImportExport(t *testing.T) {
	lib, err := OpenLibrary(copyTasks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	exported, _ := json.Marshal(lib.Export(nil, nil))
	rep, err := lib.Import(exported, ImportOptions{})
	if err != nil || len(rep.Added)+len(rep.Updated)+len(rep.Removed) != 0 || rep.Unchanged != 100 {
		t.Fatalf("export→import must change nothing: %+v %v", rep, err)
	}

	// a chat reply with a fenced bundle that adds a category and a level
	reply := "Here are your tasks:\n```json\n" + `{"categories": [{"id": "translate", "label": "Translation"}],
 "levels": [{"level": 11, "name": "Expert"}],
 "tasks": [
  {"id": "tr-1", "level": 11, "category": "translate", "prompt": "Translate 'bonjour' to English. Reply with one word.", "check": {"type": "equals", "expected": "hello"}, "gold": "Hello"},
  {"id": "l04-math", "level": 4, "category": "math", "prompt": "What is 25 + 37 - 18? Reply with only the number.", "check": {"type": "equals", "expected": "44"}, "gold": "44", "example": {"prompt": "What is 1 + 1? Reply with only the number.", "answer": "2"}}
 ]}` + "\n```\nLet me know!"
	rep, err = lib.Import([]byte(reply), ImportOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Added) != 1 || len(rep.Updated) != 1 || rep.Applied || len(rep.Categories) != 1 || len(rep.Levels) != 1 {
		t.Fatalf("dry run report = %+v", rep)
	}
	if _, ok := lib.ByID()["tr-1"]; ok {
		t.Fatal("dry run wrote")
	}
	if rep, err = lib.Import([]byte(reply), ImportOptions{}); err != nil || !rep.Applied {
		t.Fatalf("import: %+v %v", rep, err)
	}
	if lib.ByID()["tr-1"].Level != 11 {
		t.Error("tr-1 not imported")
	}

	// one bad task blocks the whole import and is reported with its index
	bad := `[{"id": "ok-1", "level": 2, "category": "math", "prompt": "1+1?", "check": {"type": "equals", "expected": "2"}, "gold": "2"},
	         {"id": "bad-1", "level": 2, "category": "math", "prompt": "2+2?", "check": {"type": "equals", "expected": "4"}, "gold": "5"},
	         {"id": "bad-2", "category": "math", "prompt": "3+3?", "check": {"type": "equals", "expected": "6"}, "gold": "6"}]`
	rep, err = lib.Import([]byte(bad), ImportOptions{})
	var ve *ValidationError
	if !errors.As(err, &ve) || len(rep.Errors) != 2 || rep.Errors[0].Index != 1 || rep.Errors[1].Index != 2 {
		t.Fatalf("bad import: %+v %v", rep.Errors, err)
	}
	if _, ok := lib.ByID()["ok-1"]; ok {
		t.Error("a failed import must change nothing")
	}
	// a bare array gets its level from the options
	rep, err = lib.Import([]byte(`[{"id": "lv-1", "category": "math", "prompt": "3+3?", "check": {"type": "equals", "expected": "6"}, "gold": "6"}]`), ImportOptions{Level: 5})
	if err != nil || lib.ByID()["lv-1"].Level != 5 {
		t.Fatalf("level option: %+v %v", rep, err)
	}

	// replace keeps only the imported tasks
	sub, _ := json.Marshal(lib.Export([]int{4}, []string{"math"}))
	rep, err = lib.Import(sub, ImportOptions{Replace: true})
	if err != nil || len(lib.ByID()) != 1 || len(rep.Removed) != 101 {
		t.Fatalf("replace: removed=%d left=%d %v", len(rep.Removed), len(lib.ByID()), err)
	}
	if _, err := lib.Import([]byte(`{"tasks": []}`), ImportOptions{Replace: true}); err == nil {
		t.Error("replacing with nothing must be refused")
	}

	// SkipInvalid imports the valid tasks and lists the rest; replace mode and
	// an import with nothing valid are still refused
	if _, err := lib.Import([]byte(bad), ImportOptions{SkipInvalid: true, Replace: true}); !errors.As(err, &ve) {
		t.Errorf("replace with invalid tasks must be refused even with SkipInvalid: %v", err)
	}
	rep, err = lib.Import([]byte(bad), ImportOptions{SkipInvalid: true, DryRun: true})
	if err != nil || rep.Applied || rep.Skipped != 2 || len(rep.Added) != 1 {
		t.Fatalf("skip invalid, dry run: %+v %v", rep, err)
	}
	rep, err = lib.Import([]byte(bad), ImportOptions{SkipInvalid: true})
	if err != nil || !rep.Applied || rep.Skipped != 2 || len(rep.Errors) != 2 || len(rep.Added) != 1 {
		t.Fatalf("skip invalid: %+v %v", rep, err)
	}
	if _, ok := lib.ByID()["ok-1"]; !ok {
		t.Error("the valid task was not imported")
	}
	allBad := `[{"id": "bad-3", "level": 2, "category": "math", "prompt": "2+2?", "check": {"type": "equals", "expected": "4"}, "gold": "5"}]`
	if _, err := lib.Import([]byte(allBad), ImportOptions{SkipInvalid: true}); !errors.As(err, &ve) {
		t.Errorf("an import with nothing valid must be refused: %v", err)
	}
}

func TestLibraryReadOnly(t *testing.T) {
	lib, err := OpenLibrary("", os.DirFS("testdata/tasks"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.PutTask("", newTask("a", 1)); !errors.Is(err, ErrReadOnly) {
		t.Errorf("want read-only, got %v", err)
	}
	if rep, err := lib.Import([]byte(`[]`), ImportOptions{DryRun: true}); err != nil || rep.Applied {
		t.Errorf("dry run on read-only library should work: %v", err)
	}
}

// <, > and & in a check must be saved as written, not as < and so on.
func TestSavedChecksKeepAngleBrackets(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	task := newTask("re", 1)
	task.Check = Check{Type: "regex", Pattern: "^4$|^<4>$|^4 & 4$"}
	task.Gold = "<4>"
	if _, err := lib.PutTask("", task); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(lib.Dir(), LevelFile(1)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `^4$|^<4>$|^4 & 4$`) || strings.Contains(string(raw), "\\u00") {
		t.Errorf("the saved pattern is escaped:\n%s", raw)
	}
}
