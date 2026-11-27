package bench

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llm-bench/internal/provider"
)

func openTestProfiles(t *testing.T) (*Profiles, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "profiles")
	p, err := OpenProfiles(copyTasks(t), nil, root)
	if err != nil {
		t.Fatal(err)
	}
	return p, root
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestProfilesCreateCopyDelete(t *testing.T) {
	p, root := openTestProfiles(t)
	if l := p.List(); len(l) != 1 || !l[0].Default || l[0].Tasks != 100 {
		t.Fatalf("list = %+v", l)
	}
	for _, bad := range []string{"default", "../x", "Has Caps", ""} {
		if _, _, err := p.Create(CreateProfile{ID: bad}); err == nil {
			t.Errorf("id %q accepted", bad)
		}
	}
	lib, _, err := p.Create(CreateProfile{ID: "support", Name: "Customer support", Description: "Triage and answer support emails."})
	if err != nil {
		t.Fatal(err)
	}
	if tasks, meta := lib.Snapshot(); len(tasks) != 0 || len(meta.Categories) != 0 || meta.Name != "Customer support" {
		t.Errorf("empty profile = %d tasks, %+v", len(tasks), meta)
	}
	if _, _, err := p.Create(CreateProfile{ID: "support"}); err == nil {
		t.Error("duplicate profile accepted")
	}
	std, _, err := p.Create(CreateProfile{ID: "std", StandardCategories: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, meta := std.Snapshot(); len(meta.Categories) != 10 {
		t.Errorf("standard categories = %d", len(meta.Categories))
	}
	cp, _, err := p.Create(CreateProfile{ID: "p2", From: "default"})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(cp.ByID()); n != 100 {
		t.Fatalf("copy has %d tasks", n)
	}

	// a bad bundle leaves no folder behind
	bad := `{"tasks": [{"id": "x", "level": 1, "category": "math", "prompt": "1+1?", "check": {"type": "equals", "expected": "2"}, "gold": "3"}]}`
	_, rep, err := p.Create(CreateProfile{ID: "broken", Bundle: []byte(bad)})
	var ve *ValidationError
	if !errors.As(err, &ve) || rep == nil || len(rep.Errors) != 1 {
		t.Fatalf("bad bundle: %v %+v", err, rep)
	}
	if names := strings.Join(dirNames(t, root), ","); names != "p2,std,support" {
		t.Errorf("profiles folder = %s", names)
	}
	// a shared profile file names itself
	shared := `{"format": "llm-bench-tasks", "profile": {"id": "x", "name": "Shared set", "description": "From a colleague."},
	  "categories": [{"id": "dates", "label": "Dates"}],
	  "tasks": [{"id": "d1", "level": 2, "category": "dates", "prompt": "What year follows 1999? Reply with only the year.", "check": {"type": "equals", "expected": "2000"}, "gold": "2000"}]}`
	sh, rep, err := p.Create(CreateProfile{ID: "shared", Bundle: []byte(shared)})
	if err != nil || len(rep.Added) != 1 {
		t.Fatalf("shared: %v %+v", err, rep)
	}
	if name, desc := sh.Info(); name != "Shared set" || desc != "From a colleague." {
		t.Errorf("shared info = %q %q", name, desc)
	}

	// reopening finds every profile, without the built-in categories
	re, err := OpenProfiles(p.Default().Dir(), nil, root)
	if err != nil {
		t.Fatal(err)
	}
	if l := re.List(); len(l) != 5 {
		t.Fatalf("reopened: %d profiles", len(l))
	}
	sup, _ := re.Get("support")
	if _, meta := sup.Snapshot(); len(meta.Categories) != 0 || meta.Description == "" {
		t.Errorf("reopened support = %+v", meta)
	}

	dest, err := re.Delete("p2")
	if err != nil || !strings.Contains(dest, ".trash") {
		t.Fatalf("delete: %s %v", dest, err)
	}
	if _, err := re.Get("p2"); !errors.Is(err, ErrProfileNotFound) {
		t.Error("deleted profile still there")
	}
	if _, err := re.Delete("default"); err == nil {
		t.Error("default profile deleted")
	}
	again, err := OpenProfiles(p.Default().Dir(), nil, root)
	if err != nil || len(again.List()) != 4 {
		t.Fatalf("after delete: %v %d", err, len(again.List()))
	}
}

func TestProfilesRunAndResumeKeepTasksApart(t *testing.T) {
	p, _ := openTestProfiles(t)
	if _, _, err := p.Create(CreateProfile{ID: "p2", From: "default"}); err != nil {
		t.Fatal(err)
	}
	tasks, err := p.Load([]string{"default", "p2"}, []int{1})
	if err != nil || len(tasks) != 20 {
		t.Fatalf("load = %d %v", len(tasks), err)
	}
	perProfile := map[string]int{}
	for _, tk := range tasks {
		perProfile[tk.Profile]++
	}
	if perProfile[""] != 10 || perProfile["p2"] != 10 {
		t.Fatalf("profiles = %v", perProfile)
	}
	if tk, ok := p.Find("p2", "add"); !ok || tk.Profile != "p2" {
		t.Errorf("find = %+v %v", tk, ok)
	}

	s := Settings{Models: []string{"m"}, Levels: []int{1}, Profiles: []string{"default", "p2"}}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	f := &RunFile{Settings: s, Tasks: TaskInfos(tasks), Total: s.Requests(len(tasks))}
	// the run stopped after the default profile's ten tasks, the last one failed
	for i, j := range Jobs(s, tasks)[:10] {
		r := Result{Model: j.Model, Mode: j.Mode, Variant: j.Variant, Profile: NormProfile(j.Task.Profile), TaskID: j.Task.ID, Run: j.Run, Pass: true}
		if i == 9 {
			r.Error = "timeout"
		}
		f.Results = append(f.Results, r)
	}
	pending, err := Pending(f, p.Find)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 11 {
		t.Fatalf("pending = %d, want 1 retry + 10 unsent p2 tasks", len(pending))
	}
	if pending[0].Index != 9 || pending[0].Task.Profile != "" {
		t.Errorf("retry = %+v", pending[0])
	}
	for _, pj := range pending[1:] {
		if pj.Task.Profile != "p2" || pj.Index != -1 {
			t.Errorf("unsent job = profile %q index %d", pj.Task.Profile, pj.Index)
		}
	}
	if names := f.ProfileNames(); strings.Join(names, ",") != "default,p2" {
		t.Errorf("profile names = %v", names)
	}

	// a run file from before profiles existed resumes against the default
	old := &RunFile{Settings: Settings{Models: []string{"m"}, Levels: []int{1}, Modes: []string{"off"}, Variants: []string{"plain"}, Runs: 1},
		Tasks: []TaskInfo{{ID: "add", Level: 1, Category: "math"}}, Total: 1}
	if pending, err := Pending(old, p.Find); err != nil || len(pending) != 1 || pending[0].Task.Profile != "" {
		t.Errorf("old run: %v %+v", err, pending)
	}
	if names := old.ProfileNames(); len(names) != 1 || names[0] != "default" {
		t.Errorf("old run profiles = %v", names)
	}
	// a deleted profile gives a clear error
	gone := &RunFile{Settings: s, Tasks: []TaskInfo{{ID: "add", Profile: "nope", Level: 1}}, Total: 1}
	if _, err := Pending(gone, p.Find); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("missing profile: %v", err)
	}
}

func TestAIPromptForNewProfile(t *testing.T) {
	p, _ := openTestProfiles(t)
	lib, _, err := p.Create(CreateProfile{ID: "invoices", Name: "Invoice parsing", Description: "Pull totals, dates and vendors out of invoice text."})
	if err != nil {
		t.Fatal(err)
	}
	prompt := lib.AIPrompt(AIPromptOptions{Count: 5, Levels: []int{1, 2}}, p.Default().ByIDList())
	for _, want := range []string{"Invoice parsing", "Pull totals", "has none yet", `"categories"`, `"check"`, "different task set"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}

func TestProfileSystemPromptIsSentAndRecorded(t *testing.T) {
	p, _ := openTestProfiles(t)
	lib, _, err := p.Create(CreateProfile{ID: "support", StandardCategories: true, SystemPrompt: "You are a support agent. Be brief."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.PutTask("", newTask("s1", 1)); err != nil {
		t.Fatal(err)
	}
	tasks, err := p.Load([]string{"default", "support"}, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{respond: func(provider.Request) (*provider.Response, error) { return &provider.Response{Content: "4"}, nil }}
	s := Settings{Models: []string{"m"}, Levels: []int{1}}
	_ = s.Validate()
	if err := Run(context.Background(), f, s, tasks, nil); err != nil {
		t.Fatal(err)
	}
	var withSystem, without int
	for _, c := range f.calls {
		switch {
		case len(c.Messages) == 2 && c.Messages[0].Role == "system" && c.Messages[0].Content == "You are a support agent. Be brief.":
			withSystem++
		case len(c.Messages) == 1 && c.Messages[0].Role == "user":
			without++
		default:
			t.Errorf("unexpected messages %+v", c.Messages)
		}
	}
	if withSystem != 1 || without != 10 {
		t.Errorf("with system %d, without %d", withSystem, without)
	}
	rec := SystemPromptsOf(tasks)
	if len(rec) != 1 || rec["support"] == "" {
		t.Errorf("recorded = %v", rec)
	}

	// resume sends the prompt the run started with, even after it changed
	run := &RunFile{Settings: s, Tasks: TaskInfos(tasks), SystemPrompts: rec, Total: len(tasks)}
	if err := lib.SetSystemPrompt("A new prompt."); err != nil {
		t.Fatal(err)
	}
	pending, err := Pending(run, p.Find)
	if err != nil {
		t.Fatal(err)
	}
	for _, pj := range pending {
		if pj.Task.Profile == "support" && pj.Task.System != "You are a support agent. Be brief." {
			t.Errorf("resume system prompt = %q", pj.Task.System)
		}
		if pj.Task.Profile == "" && pj.Task.System != "" {
			t.Errorf("default profile got a system prompt %q", pj.Task.System)
		}
	}
	// it survives a reload and shows in the bundle
	re, _ := OpenProfiles(p.Default().Dir(), nil, p.Root())
	sup, _ := re.Get("support")
	if sup.SystemPrompt() != "A new prompt." || lib.Export(nil, nil).Profile.SystemPrompt != "A new prompt." {
		t.Errorf("reloaded system prompt = %q", sup.SystemPrompt())
	}
}

// The template's own example must import as a bench, with its categories,
// levels and profile, so an AI that copies its shape writes a valid file.
func TestBenchPromptExampleCreatesABench(t *testing.T) {
	p, _ := openTestProfiles(t)
	prompt := BenchPrompt(p.Default().ByIDList())
	for _, want := range []string{"My bench (fill in", `"profile"`, `"levels"`, `"categories"`, "json_schema", "MUST pass"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("template lacks %q", want)
		}
	}
	i := strings.Index(prompt, "```json\n")
	j := strings.Index(prompt[i+8:], "\n```")
	if i < 0 || j < 0 {
		t.Fatal("template has no ```json block")
	}
	block := prompt[i+8 : i+8+j]
	b, err := ParseBundle([]byte(block))
	if err != nil {
		t.Fatal(err)
	}
	lib, rep, err := p.Create(CreateProfile{ID: "from-template", Bundle: []byte(block)})
	if err != nil {
		t.Fatalf("create from the template's example: %v (%+v)", err, rep)
	}
	tasks, meta := lib.Snapshot()
	if len(tasks) == 0 || len(tasks) != len(b.Tasks) {
		t.Fatalf("imported %d tasks, want %d", len(tasks), len(b.Tasks))
	}
	if meta.Name != "My bench" || meta.Description == "" {
		t.Errorf("profile not taken from the file: name %q, description %q", meta.Name, meta.Description)
	}
	cats := map[string]bool{}
	for _, c := range meta.Categories {
		cats[c.ID] = true
	}
	for _, c := range b.Categories {
		if !cats[c.ID] {
			t.Errorf("category %q missing", c.ID)
		}
	}
	names := map[int]string{}
	for _, l := range meta.Levels {
		names[l.Level] = l.Name
	}
	for _, l := range b.Levels {
		if names[l.Level] != l.Name {
			t.Errorf("level %d named %q, want %q", l.Level, names[l.Level], l.Name)
		}
	}
}

func TestCreateSkipsInvalidTasksOnlyWhenAsked(t *testing.T) {
	p, root := openTestProfiles(t)
	bad := newTask("bad-1", 1)
	bad.Gold = "5" // fails its own check
	data, _ := json.Marshal(Bundle{Format: BundleFormat, Version: 1, Categories: []Category{{ID: "math", Label: "Math"}},
		Tasks: []Task{newTask("good-1", 1), bad}})
	if _, _, err := p.Create(CreateProfile{ID: "strict", Bundle: data}); err == nil {
		t.Fatal("a bundle with a failing gold was accepted")
	}
	if _, err := os.Stat(filepath.Join(root, "strict")); err == nil {
		t.Fatal("a refused bundle left its folder behind")
	}
	lib, rep, err := p.Create(CreateProfile{ID: "lenient", Bundle: data, SkipInvalid: true})
	if err != nil {
		t.Fatal(err)
	}
	if tasks, _ := lib.Snapshot(); len(tasks) != 1 || tasks[0].ID != "good-1" || rep.Skipped != 1 {
		t.Fatalf("got %d tasks, %d skipped; want good-1 only, 1 skipped", len(tasks), rep.Skipped)
	}
}

// Runs of different levels of an unchanged bench must record the same
// fingerprint; an edit anywhere in the bench must change it.
func TestFingerprintsCoverTheWholeBench(t *testing.T) {
	p, _ := openTestProfiles(t)
	data, _ := json.Marshal(Bundle{Format: BundleFormat, Version: 1, Categories: []Category{{ID: "math", Label: "Math"}},
		Tasks: []Task{newTask("one", 1), newTask("two", 2)}})
	lib, _, err := p.Create(CreateProfile{ID: "fp", Bundle: data})
	if err != nil {
		t.Fatal(err)
	}
	l1, _ := p.Load([]string{"fp"}, []int{1})
	l2, _ := p.Load([]string{"fp"}, []int{2})
	before := p.Fingerprints(l1)["fp"]
	if before == "" || before != p.Fingerprints(l2)["fp"] {
		t.Fatalf("levels 1 and 2 of an unchanged bench: %q and %q, want the same", before, p.Fingerprints(l2)["fp"])
	}
	edited := newTask("two", 2)
	edited.Prompt = "What is 2 + 2? Reply with only the digit."
	if _, err := lib.PutTask("two", edited); err != nil {
		t.Fatal(err)
	}
	if p.Fingerprints(l1)["fp"] == before {
		t.Error("editing level 2 left the bench's fingerprint unchanged")
	}
}

// A bench whose tasks load and run (a hand-written one without gold answers,
// say) must copy, and a failed create must not leave its temporary folder.
func TestCopyKeepsTasksAnImportWouldRefuse(t *testing.T) {
	p, root := openTestProfiles(t)
	data, _ := json.Marshal(Bundle{Format: BundleFormat, Version: 1, Categories: []Category{{ID: "math", Label: "Math"}},
		Tasks: []Task{newTask("good", 1)}})
	if _, _, err := p.Create(CreateProfile{ID: "src", Bundle: data}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "src", LevelFile(1))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var tasks []Task
	if err := json.Unmarshal(raw, &tasks); err != nil {
		t.Fatal(err)
	}
	noGold := newTask("no-gold", 1)
	noGold.Gold = ""
	raw, _ = json.Marshal(append(tasks, noGold))
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err = OpenProfiles(copyTasks(t), nil, root)
	if err != nil {
		t.Fatal(err)
	}
	lib, _, err := p.Create(CreateProfile{ID: "copy", Name: "Copy", From: "src"})
	if err != nil {
		t.Fatalf("copying a bench with a task without gold: %v", err)
	}
	if got, _ := lib.Snapshot(); len(got) != 2 {
		t.Fatalf("the copy has %d tasks, want 2", len(got))
	}
	if _, _, err := p.Create(CreateProfile{ID: "broken", From: "src", Bundle: []byte("not json")}); err == nil {
		t.Fatal("a bundle that isn't JSON was accepted")
	}
	for _, n := range dirNames(t, root) {
		if strings.HasPrefix(n, ".tmp-") {
			t.Errorf("a failed create left %s behind", n)
		}
	}
}

// A level file outside 1-MaxLevel is never loaded, so an edit must not delete it.
func TestEditKeepsLevelFilesItNeverLoaded(t *testing.T) {
	p, root := openTestProfiles(t)
	data, _ := json.Marshal(Bundle{Format: BundleFormat, Version: 1, Categories: []Category{{ID: "math", Label: "Math"}},
		Tasks: []Task{newTask("one", 1), newTask("two", 2)}})
	lib, _, err := p.Create(CreateProfile{ID: "odd", Bundle: data})
	if err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(root, "odd", "level-25.json")
	if err := os.WriteFile(stray, []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := lib.DeleteTask("two"); err != nil { // level 2's file goes, level 25's must stay
		t.Fatal(err)
	}
	if _, err := os.Stat(stray); err != nil {
		t.Errorf("an edit removed a level file it never loaded: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "odd", LevelFile(2))); err == nil {
		t.Error("the emptied level 2 file was kept")
	}
}

func TestProfilesOfListsOnlyBenchesThatSentTasks(t *testing.T) {
	d, s := newTask("a", 1), newTask("b", 1)
	s.Profile = "support"
	if got := ProfilesOf([]Task{d}); got != nil {
		t.Errorf("default only: %v, want nil", got)
	}
	if got := ProfilesOf([]Task{d, s, d}); len(got) != 2 || got[0] != "default" || got[1] != "support" {
		t.Errorf("default and support: %v", got)
	}
}
