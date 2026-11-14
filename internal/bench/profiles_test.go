package bench

import (
	"context"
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
