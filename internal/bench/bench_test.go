package bench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"llm-bench/internal/provider"
)

// taskFS is a frozen copy of the built-in tasks, so tests that rely on exact
// tasks and counts keep passing when the repo's tasks/ is edited in the app.
var taskFS = os.DirFS("testdata/tasks")

func allTasks(t *testing.T) []Task {
	t.Helper()
	levels, _ := ParseLevels("all")
	tasks, err := LoadLevels(taskFS, levels)
	if err != nil {
		t.Fatal(err)
	}
	return tasks
}

// TestTaskFiles checks invariants that hold for any valid task set, so tasks
// added or edited in the dashboard keep the suite green.
func TestTaskFiles(t *testing.T) {
	repo := os.DirFS("../../tasks") // the live, editable task set
	levels, _ := ParseLevels("all")
	tasks, err := LoadLevels(repo, levels)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := OpenLibrary("", repo)
	if err != nil {
		t.Fatal(err)
	}
	_, meta := lib.Snapshot()
	known := map[string]bool{}
	for _, c := range meta.Categories {
		known[c.ID] = true
	}
	for _, task := range tasks {
		if _, err := checkTask(task, known); err != nil {
			t.Error(err)
		}
		if task.Example != nil {
			if ok, _ := task.Check.Evaluate(task.Example.Answer); ok {
				t.Errorf("%s: example answer would pass the real check", task.ID)
			}
		}
	}
}

type fake struct {
	calls   []provider.Request
	respond func(provider.Request) (*provider.Response, error)
}

func (f *fake) Name() string                                     { return "fake" }
func (f *fake) Models(context.Context) ([]provider.Model, error) { return nil, nil }
func (f *fake) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	f.calls = append(f.calls, r)
	return f.respond(r)
}

func TestRunScoresSkipsAndStops(t *testing.T) {
	tasks := []Task{
		{ID: "a", Category: "math", Level: 1, Prompt: "17+26?", Check: Check{Type: "equals", Expected: "43"}, Example: &Example{Prompt: "1+1?", Answer: "2"}},
		{ID: "b", Category: "count", Level: 2, Prompt: "r in strawberry?", Check: Check{Type: "equals", Expected: "3"}, Example: &Example{Prompt: "a in banana?", Answer: "3x"}},
	}
	f := &fake{respond: func(r provider.Request) (*provider.Response, error) {
		if r.Model == "plain" && r.Think != nil && *r.Think {
			return nil, provider.ErrThinkingUnsupported
		}
		ans := "43"
		if strings.Contains(r.Messages[0].Content, "strawberry") {
			ans = "2"
		}
		return &provider.Response{Content: "<think>hmm</think>" + ans, CompletionTokens: 10,
			EvalDuration: 500 * time.Millisecond, Latency: time.Second, DoneReason: "stop"}, nil
	}}
	s := Settings{Models: []string{"m", "plain"}, Levels: []int{1, 2}, Modes: []string{"off", "on"},
		Variants: []string{"plain", "example"}, Runs: 1, Seed: 42}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	var got []Status
	if err := Run(context.Background(), f, s, tasks, func(st Status) { got = append(got, st) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 16 || got[15].Done != 16 || got[0].Total != 16 {
		t.Fatalf("statuses = %d", len(got))
	}
	r0 := got[0].Result
	if !r0.Pass || r0.Category != "math" || r0.Level != 1 || r0.TokensPerSecond != 20 || r0.TPSSource != "eval" || r0.Seconds != 1 {
		t.Errorf("first result = %+v", r0)
	}
	if got[1].Result.Pass || got[1].Result.Reason == "" {
		t.Errorf("second result should fail: %+v", got[1].Result)
	}
	// example variant writes the example into one message
	ex := f.calls[2].Messages
	if len(ex) != 1 || !strings.Contains(ex[0].Content, "Example reply: 2") || !strings.HasSuffix(ex[0].Content, "17+26?") {
		t.Errorf("example prompt = %q", ex[0].Content)
	}
	skipped := 0
	for _, st := range got {
		if st.Result.Skipped {
			skipped++
			if st.Result.Model != "plain" || st.Result.Mode != "on" {
				t.Errorf("unexpected skip %+v", st.Result)
			}
		}
	}
	if skipped != 4 {
		t.Errorf("skipped = %d, want 4", skipped)
	}

	daily := &fake{respond: func(provider.Request) (*provider.Response, error) {
		return nil, provider.ErrDailyLimit
	}}
	n := 0
	err := Run(context.Background(), daily, s, tasks, func(Status) { n++ })
	if !errors.Is(err, provider.ErrDailyLimit) || n != 1 {
		t.Errorf("daily limit must stop the run: err=%v results=%d", err, n)
	}
}

func TestTokensPerSecondFallback(t *testing.T) {
	r := Result{CompletionTokens: 100, Seconds: 2, EvalSeconds: 5000, LoadSeconds: 1}
	if tps, src := tokensPerSecond(&r); src != "wall" || tps != 100 {
		t.Errorf("impossible eval time: %v %s", tps, src)
	}
	r = Result{CompletionTokens: 100, Seconds: 4}
	if tps, src := tokensPerSecond(&r); src != "wall" || tps != 25 {
		t.Errorf("no eval time: %v %s", tps, src)
	}
}

func TestStoreAndImport(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Task{}
	for _, task := range allTasks(t) {
		byID[task.ID] = task
	}
	legacy := `{"summary":[],"results":[
	 {"model":"gemma4:e4b","mode":"off","variant":"plain","level":6,"task_id":"l06-count","run":1,"response":"4","pass":false,"reason":"want 6","wall_seconds":1.2,"completion_tokens":2,"eval_seconds":0.1},
	 {"model":"gemma4:e4b","mode":"off","variant":"example","level":6,"task_id":"l06-tool","run":1,"response":"{}","pass":true,"wall_seconds":1.5,"completion_tokens":20,"eval_seconds":1.0}]}`
	f, err := Import([]byte(legacy), "old", byID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if f.Provider != "ollama" || f.Imported == "" || len(f.Results) != 2 || f.Results[0].Category != "count" || f.Results[1].Category != "tool" {
		t.Fatalf("import = %+v", f)
	}
	if f.Results[1].TokensPerSecond != 20 || len(f.Settings.Variants) != 2 || f.Settings.Levels[0] != 6 {
		t.Errorf("import details: %+v %+v", f.Results[1], f.Settings)
	}
	if err := st.Save(f); err != nil {
		t.Fatal(err)
	}
	list, _ := st.List()
	if len(list) != 1 || list[0].Passed != 1 || list[0].Scored != 2 {
		t.Errorf("list = %+v", list)
	}
	back, err := st.Load(f.ID)
	if err != nil || len(back.Results) != 2 {
		t.Fatalf("load: %v", err)
	}
	if _, err := st.Load("../../etc/passwd"); !errors.Is(err, ErrNotFound) {
		t.Errorf("path traversal must be rejected: %v", err)
	}
	if _, err := Import([]byte(`{"results":[{"task_id":"nope","model":"m"}]}`), "", byID, time.Now()); err == nil {
		t.Error("unknown task should fail")
	}
	// re-importing one of our own files works
	data, _ := os.ReadFile(st.Dir() + "/" + f.ID + ".json")
	again, err := Import(data, "", byID, time.Now().Add(time.Second))
	if err != nil || again.ID == f.ID || len(again.Results) != 2 {
		t.Errorf("own format import: %v", err)
	}
	if err := st.Delete(f.ID); err != nil {
		t.Error(err)
	}
}

func TestSettingsValidate(t *testing.T) {
	s := Settings{Models: []string{"m"}, Levels: []int{1}}
	if err := s.Validate(); err != nil || s.MaxTokens != 2048 || s.Runs != 1 || s.Modes[0] != "off" || s.Variants[0] != "plain" {
		t.Errorf("defaults: %+v %v", s, err)
	}
	for _, bad := range []Settings{
		{Levels: []int{1}, Models: nil},
		{Models: []string{"m"}, Levels: []int{MaxLevel + 1}},
		{Models: []string{"m"}, Levels: []int{1}, Modes: []string{"maybe"}},
		{Models: []string{"m"}, Levels: []int{1}, Variants: []string{"cot"}},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("expected error for %+v", bad)
		}
	}
}

func TestBusyModelIsSetAsideAndRunResumes(t *testing.T) {
	tasks := allTasks(t)[:10]
	busy := true
	f := &fake{respond: func(r provider.Request) (*provider.Response, error) {
		if r.Model == "popular:free" && busy {
			return nil, fmt.Errorf("%w: is temporarily rate-limited upstream", provider.ErrUpstreamBusy)
		}
		return &provider.Response{Content: "x", CompletionTokens: 1, Latency: time.Millisecond}, nil
	}}
	s := Settings{Models: []string{"popular:free", "quiet:free"}, Levels: []int{1}}
	_ = s.Validate()
	run := &RunFile{Version: 1, ID: NewID(time.Now()), Settings: s, Total: s.Requests(len(tasks)), Tasks: TaskInfos(tasks)}
	if err := Run(context.Background(), f, s, tasks, func(st Status) { run.Results = append(run.Results, st.Result) }); err != nil {
		t.Fatal(err)
	}
	sentToBusy := 0
	for _, c := range f.calls {
		if c.Model == "popular:free" {
			sentToBusy++
		}
	}
	if sentToBusy != busyLimit {
		t.Errorf("sent %d requests to the busy model, want %d", sentToBusy, busyLimit)
	}
	notRun, quiet := 0, 0
	for _, r := range run.Results {
		if strings.HasPrefix(r.Error, NotRunPrefix) {
			notRun++
		}
		if r.Model == "quiet:free" && r.Error == "" {
			quiet++
		}
	}
	if notRun != 10-busyLimit || quiet != 10 {
		t.Errorf("notRun=%d quiet=%d", notRun, quiet)
	}
	m := run.Meta()
	if m.Errors != 10 || m.Resumable != 10 || m.Scored != 10 {
		t.Errorf("meta = %+v", m)
	}

	// Later the model is free again: resuming re-sends exactly the 10 failed requests.
	busy = false
	byID := map[string]Task{}
	for _, task := range tasks {
		byID[task.ID] = task
	}
	pending, err := Pending(run, DefaultLookup(byID))
	if err != nil || len(pending) != 10 {
		t.Fatalf("pending = %d, %v", len(pending), err)
	}
	jobs := make([]Job, len(pending))
	for i, p := range pending {
		jobs[i] = p.Job
	}
	if err := RunJobs(context.Background(), f, s, jobs, func(st Status) { run.Results[pending[st.Index].Index] = st.Result }); err != nil {
		t.Fatal(err)
	}
	if m := run.Meta(); m.Errors != 0 || m.Scored != 20 || m.Resumable != 0 {
		t.Errorf("after resume: %+v", m)
	}
}

func TestPendingIncludesUnsentRequestsAfterStop(t *testing.T) {
	tasks := allTasks(t)[:10]
	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	f := &fake{respond: func(provider.Request) (*provider.Response, error) {
		n++
		if n == 4 {
			cancel()
		}
		return &provider.Response{Content: "x", CompletionTokens: 1}, nil
	}}
	s := Settings{Models: []string{"m"}, Levels: []int{1}}
	_ = s.Validate()
	run := &RunFile{Version: 1, Settings: s, Total: 10, Tasks: TaskInfos(tasks)}
	err := Run(ctx, f, s, tasks, func(st Status) { run.Results = append(run.Results, st.Result) })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	byID := map[string]Task{}
	for _, task := range tasks {
		byID[task.ID] = task
	}
	pending, _ := Pending(run, DefaultLookup(byID))
	if len(pending) != 10-len(run.Results) || pending[0].Index != -1 || run.Meta().Resumable != len(pending) {
		t.Errorf("recorded=%d pending=%d meta=%+v", len(run.Results), len(pending), run.Meta())
	}
	run.Imported = "x"
	if p, _ := Pending(run, DefaultLookup(byID)); len(p) != 0 {
		t.Error("imported runs must not invent unsent requests")
	}
	delete(byID, tasks[9].ID)
	run.Imported = ""
	if _, err := Pending(run, DefaultLookup(byID)); err == nil {
		t.Error("a task missing from the task set should be reported")
	}
}

// A task saved without a worked example can't be sent with the example
// prompt. It is skipped, not an error, so resuming the run leaves it alone.
func TestExamplePromptSkipsTasksWithoutAnExample(t *testing.T) {
	task := newTask("bare", 1)
	task.Example = nil
	f := &fake{respond: func(provider.Request) (*provider.Response, error) { return &provider.Response{Content: "4"}, nil }}
	s := Settings{Models: []string{"m"}, Levels: []int{1}, Variants: []string{VariantPlain, VariantExample}}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	var got []Result
	if err := RunJobs(context.Background(), f, s, Jobs(s, []Task{task}), func(st Status) { got = append(got, st.Result) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(f.calls) != 1 {
		t.Fatalf("got %d results and %d requests, want 2 results and 1 request", len(got), len(f.calls))
	}
	for _, r := range got {
		if r.Variant == VariantExample && !r.Skipped {
			t.Errorf("the example-prompt result is %+v, want skipped", r)
		}
		if r.Variant == VariantPlain && (r.Skipped || r.Error != "" || !r.Pass) {
			t.Errorf("the plain-prompt result is %+v, want a pass", r)
		}
	}
	run := &RunFile{Settings: s, Total: 2, Results: got}
	if m := run.Meta(); m.Errors != 0 || m.Resumable != 0 {
		t.Errorf("the run shows %d errors and %d to resume, want none", m.Errors, m.Resumable)
	}
	pending, err := Pending(run, func(string, string) (Task, bool) { return task, true })
	if err != nil || len(pending) != 0 {
		t.Fatalf("resuming would send %d requests (err %v), want none", len(pending), err)
	}
}
