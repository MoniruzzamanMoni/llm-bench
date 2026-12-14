package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	llmbench "llm-bench"
	"llm-bench/internal/bench"
	"llm-bench/internal/provider"
)

type slowFake struct{ delay time.Duration }

func (f slowFake) Name() string { return "fake" }
func (f slowFake) Models(context.Context) ([]provider.Model, error) {
	return []provider.Model{{ID: "m1", Free: true, Reasoning: "optional"}, {ID: "paid", Free: false}}, nil
}
func (f slowFake) Chat(ctx context.Context, r provider.Request) (*provider.Response, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(f.delay):
	}
	return &provider.Response{Content: "43", CompletionTokens: 3, Latency: f.delay}, nil
}

func newTestServer(t *testing.T, delay time.Duration) (*httptest.Server, *bench.Store) {
	t.Helper()
	store, err := bench.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Config{Store: store, Tasks: os.DirFS("../bench/testdata/tasks"), Web: llmbench.Web(),
		NewProvider: func(string, ProviderOptions) (provider.Provider, error) { return slowFake{delay}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { srv.Shutdown(); hs.Close() })
	return hs, store
}

func do(t *testing.T, method, url, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

const startBody = `{"provider":"fake","name":"t","settings":{"models":["m1"],"levels":[1],"modes":["off"],"variants":["plain","example"]}}`

func TestRunLifecycleWithEvents(t *testing.T) {
	hs, store := newTestServer(t, 5*time.Millisecond)

	// subscribe to events before starting
	evResp, err := http.Get(hs.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer evResp.Body.Close()

	code, meta := do(t, "POST", hs.URL+"/api/runs", startBody)
	if code != 201 || meta["total"] != float64(20) {
		t.Fatalf("start = %d %v", code, meta)
	}
	id := meta["id"].(string)

	sc := bufio.NewScanner(evResp.Body)
	progress, final := 0, ""
	deadline := time.After(10 * time.Second)
	lines := make(chan string)
	go func() {
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
loop:
	for {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for events")
		case l, ok := <-lines:
			if !ok {
				break loop
			}
			if !strings.HasPrefix(l, "data: ") {
				continue
			}
			var ev Event
			_ = json.Unmarshal([]byte(l[6:]), &ev)
			if ev.Type == "progress" {
				progress++
			}
			if ev.Type == "status" {
				final = ev.Status
				break loop
			}
		}
	}
	if progress != 20 || final != bench.StatusDone {
		t.Fatalf("progress=%d final=%q", progress, final)
	}
	f, err := store.Load(id)
	if err != nil || len(f.Results) != 20 || f.Finished == nil {
		t.Fatalf("saved run: %v %+v", err, f)
	}
	code, list := do(t, "GET", hs.URL+"/api/runs", "")
	if code != 200 || len(list["runs"].([]any)) != 1 {
		t.Errorf("list = %v", list)
	}
	code, got := do(t, "GET", hs.URL+"/api/runs/"+id, "")
	if code != 200 || len(got["results"].([]any)) != 20 {
		t.Errorf("get = %d", code)
	}
	// report
	resp, err := http.Get(hs.URL + "/api/report?ids=" + id)
	if err != nil {
		t.Fatal(err)
	}
	html, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(html), "window.BENCH_STATIC") || strings.Contains(string(html), `src="app.js"`) {
		t.Errorf("report: status %d, %d bytes", resp.StatusCode, len(html))
	}
	if code, _ := do(t, "DELETE", hs.URL+"/api/runs/"+id, ""); code != 204 {
		t.Errorf("delete = %d", code)
	}
	if code, _ := do(t, "GET", hs.URL+"/api/runs/"+id, ""); code != 404 {
		t.Errorf("deleted run still found: %d", code)
	}
}

func TestBusyCancelAndValidation(t *testing.T) {
	hs, store := newTestServer(t, 200*time.Millisecond)
	code, meta := do(t, "POST", hs.URL+"/api/runs", startBody)
	if code != 201 {
		t.Fatalf("start = %d %v", code, meta)
	}
	id := meta["id"].(string)
	if code, _ := do(t, "POST", hs.URL+"/api/runs", startBody); code != 409 {
		t.Errorf("second run should be rejected with 409, got %d", code)
	}
	if code, _ := do(t, "DELETE", hs.URL+"/api/runs/"+id, ""); code != 409 {
		t.Errorf("deleting a running run should be refused, got %d", code)
	}
	if code, _ := do(t, "POST", hs.URL+"/api/runs/"+id+"/cancel", ""); code != 204 {
		t.Errorf("cancel = %d", code)
	}
	f, _ := store.Load(id)
	if f.Status != bench.StatusCancelled || len(f.Results) >= 20 {
		t.Errorf("after cancel: status=%s results=%d", f.Status, len(f.Results))
	}
	for _, bad := range []string{`{"provider":"fake","settings":{"levels":[1]}}`, `{"provider":"fake","settings":{"models":["m"],"levels":[12]}}`, `not json`} {
		if code, _ := do(t, "POST", hs.URL+"/api/runs", bad); code != 400 {
			t.Errorf("%s -> %d, want 400", bad, code)
		}
	}
	if code, _ := do(t, "GET", hs.URL+"/api/runs/..%2F..%2Fetc", ""); code != 404 {
		t.Errorf("bad id -> %d", code)
	}
}

func TestModelsImportAndStaticFiles(t *testing.T) {
	hs, _ := newTestServer(t, time.Millisecond)
	code, m := do(t, "GET", hs.URL+"/api/models?provider=fake&free=1", "")
	if code != 200 || len(m["models"].([]any)) != 1 {
		t.Errorf("free filter: %v", m)
	}
	legacy := `{"summary":[],"results":[{"model":"x","mode":"off","variant":"plain","level":1,"task_id":"add","run":1,"response":"43","pass":true,"wall_seconds":0.5,"completion_tokens":2}]}`
	code, meta := do(t, "POST", hs.URL+"/api/import?name=old", legacy)
	if code != 201 || meta["name"] != "old" || meta["passed"] != float64(1) {
		t.Errorf("import = %d %v", code, meta)
	}
	for _, path := range []string{"/", "/app.js", "/app.css", "/chart.umd.min.js"} {
		resp, err := http.Get(hs.URL + path)
		if err != nil || resp.StatusCode != 200 {
			t.Errorf("%s: %v %v", path, err, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

type flaky struct {
	mu    *sync.Mutex
	fails *int
}

func (f flaky) Name() string                                     { return "flaky" }
func (f flaky) Models(context.Context) ([]provider.Model, error) { return nil, nil }
func (f flaky) Chat(context.Context, provider.Request) (*provider.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if *f.fails > 0 {
		*f.fails--
		return nil, fmt.Errorf("%w: busy", provider.ErrUpstreamBusy)
	}
	return &provider.Response{Content: "43", CompletionTokens: 1}, nil
}

func TestResumeEndpoint(t *testing.T) {
	store, err := bench.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	fails := 2
	srv, err := New(Config{Store: store, Tasks: os.DirFS("../bench/testdata/tasks"), Web: llmbench.Web(),
		NewProvider: func(string, ProviderOptions) (provider.Provider, error) { return flaky{&mu, &fails}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	defer func() { srv.Shutdown(); hs.Close() }()

	waitDone := func(id string) *bench.RunFile {
		for i := 0; i < 200; i++ {
			if f, err := store.Load(id); err == nil && f.Status != bench.StatusRunning {
				return f
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("run did not finish")
		return nil
	}
	_, meta := do(t, "POST", hs.URL+"/api/runs", `{"provider":"flaky","settings":{"models":["m"],"levels":[1]}}`)
	id := meta["id"].(string)
	f := waitDone(id)
	if m := f.Meta(); m.Errors != 2 || m.Resumable != 2 {
		t.Fatalf("first run meta = %+v", m)
	}
	code, body := do(t, "POST", hs.URL+"/api/runs/"+id+"/resume", `{"retries":0,"interval_seconds":1}`)
	if code != 202 || body["requests"] != float64(2) {
		t.Fatalf("resume = %d %v", code, body)
	}
	f = waitDone(id)
	if m := f.Meta(); m.Errors != 0 || m.Scored != 10 || len(f.Results) != 10 || f.Status != bench.StatusDone {
		t.Errorf("after resume: %+v (results %d)", m, len(f.Results))
	}
	if code, _ := do(t, "POST", hs.URL+"/api/runs/"+id+"/resume", ""); code != 400 {
		t.Errorf("resuming a complete run = %d, want 400", code)
	}
	if code, _ := do(t, "POST", hs.URL+"/api/runs/"+id+"/resume", `{"retries":50}`); code != 400 {
		t.Errorf("bad retries = %d, want 400", code)
	}
}

func TestOpenAICompatibleRunRemembersServerForResume(t *testing.T) {
	var mu sync.Mutex
	failures := 2
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = w.Write([]byte(`{"data":[{"id":"local-model"}]}`))
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if failures > 0 {
			failures--
			w.WriteHeader(503)
			_, _ = w.Write([]byte(`{"error":{"message":"loading model"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"43"},"finish_reason":"stop"}],"usage":{"completion_tokens":1}}`))
	}))
	defer fake.Close()

	store, _ := bench.NewStore(t.TempDir())
	srv, err := New(Config{Store: store, Tasks: os.DirFS("../bench/testdata/tasks"), Web: llmbench.Web()})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	defer func() { srv.Shutdown(); hs.Close() }()

	_, info := do(t, "GET", hs.URL+"/api/info", "")
	names := []string{}
	for _, p := range info["providers"].([]any) {
		names = append(names, p.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "ollama,openrouter,anthropic,lmstudio,llamacpp,groq,google,cerebras,mistral,github,custom,claude-code" {
		t.Errorf("providers = %v", names)
	}

	req, _ := http.NewRequest("GET", hs.URL+"/api/models?provider=lmstudio", nil)
	req.Header.Set("X-Base-Url", fake.URL+"/v1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("models via X-Base-Url: %v %v", err, resp.StatusCode)
	}
	resp.Body.Close()

	if code, body := do(t, "POST", hs.URL+"/api/runs", `{"provider":"groq","settings":{"models":["m"],"levels":[1]}}`); code != 400 || !strings.Contains(body["error"].(string), "GROQ_API_KEY") {
		t.Errorf("groq without a key: %d %v", code, body)
	}

	start := `{"provider":"lmstudio","base_url":"` + fake.URL + `/v1","retries":0,"settings":{"models":["local-model"],"levels":[1]}}`
	code, meta := do(t, "POST", hs.URL+"/api/runs", start)
	if code != 201 {
		t.Fatalf("start = %d %v", code, meta)
	}
	id := meta["id"].(string)
	wait := func() *bench.RunFile {
		for i := 0; i < 300; i++ {
			if f, err := store.Load(id); err == nil && f.Status != bench.StatusRunning {
				return f
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("run did not finish")
		return nil
	}
	f := wait()
	if f.ProviderURL != fake.URL+"/v1" || f.Meta().Errors != 2 {
		t.Fatalf("first run: url=%q meta=%+v", f.ProviderURL, f.Meta())
	}
	// Resume with an empty body: the stored address is used.
	if code, body := do(t, "POST", hs.URL+"/api/runs/"+id+"/resume", ""); code != 202 {
		t.Fatalf("resume = %d %v", code, body)
	}
	if m := wait().Meta(); m.Errors != 0 || m.Scored != 10 {
		t.Errorf("after resume: %+v", m)
	}
}

func TestLibraryEndpoints(t *testing.T) {
	store, err := bench.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir() + "/tasks" // missing: the first edit creates it from the built-in set
	srv, err := New(Config{Store: store, Tasks: os.DirFS("../bench/testdata/tasks"), TasksDir: dir, Web: llmbench.Web(),
		NewProvider: func(string, ProviderOptions) (provider.Provider, error) { return slowFake{time.Millisecond}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { srv.Shutdown(); hs.Close() })

	code, lib := do(t, "GET", hs.URL+"/api/library", "")
	if code != 200 || len(lib["tasks"].([]any)) != 100 || lib["writable"] != true || lib["on_disk"] != false {
		t.Fatalf("library = %d writable=%v on_disk=%v", code, lib["writable"], lib["on_disk"])
	}
	task := `{"id":"new-1","level":11,"category":"math","prompt":"What is 6 x 7? Reply with only the number.","check":{"type":"equals","expected":"42"},"gold":"42"}`
	code, out := do(t, "POST", hs.URL+"/api/library/tasks", task)
	if code != 201 || len(out["warnings"].([]any)) != 1 {
		t.Fatalf("create = %d %v", code, out)
	}
	if code, _ = do(t, "POST", hs.URL+"/api/library/tasks", task); code != 400 {
		t.Errorf("duplicate create = %d", code)
	}
	code, info := do(t, "GET", hs.URL+"/api/info", "")
	if lv := info["levels"].(map[string]any); code != 200 || lv["11"] != float64(1) {
		t.Errorf("info levels = %v", info["levels"])
	}
	// a run on the new level uses the edited library
	code, _ = do(t, "POST", hs.URL+"/api/runs", `{"provider":"fake","settings":{"models":["m1"],"levels":[11],"modes":["off"],"variants":["plain"]}}`)
	if code != 201 {
		t.Errorf("run on level 11 = %d", code)
	}
	if code, _ = do(t, "PUT", hs.URL+"/api/library/tasks/new-1", strings.Replace(task, `"gold":"42"`, `"gold":"41"`, 1)); code != 400 {
		t.Errorf("update with failing gold = %d", code)
	}
	if code, _ = do(t, "PUT", hs.URL+"/api/library/categories/math", `{"label":"Maths"}`); code != 204 {
		t.Errorf("rename category label = %d", code)
	}
	if code, _ = do(t, "DELETE", hs.URL+"/api/library/categories/math", ""); code != 400 {
		t.Errorf("delete used category = %d", code)
	}
	if code, _ = do(t, "PUT", hs.URL+"/api/library/levels/11", `{"name":"Expert"}`); code != 204 {
		t.Errorf("name level = %d", code)
	}
	code, out = do(t, "POST", hs.URL+"/api/library/check", `{"check":{"type":"equals","expected":"42"},"answer":"42."}`)
	if code != 200 || out["pass"] != true {
		t.Errorf("check = %v", out)
	}
	code, out = do(t, "POST", hs.URL+"/api/library/ai-prompt", `{"count":5,"levels":[3],"categories":["math"]}`)
	if p, _ := out["prompt"].(string); code != 200 || !strings.Contains(p, "`math`") || !strings.Contains(p, `"format": "llm-bench-tasks"`) {
		t.Errorf("ai prompt = %d %.200s", code, p)
	}

	code, out = do(t, "POST", hs.URL+"/api/library/refine-prompt", `{"runs":["r1"],"answers":[{"task_id":"l04-math","model":"m","mode":"off","response":"43","reason":"want \"44\""}],"stats":{"l04-math":{"answered":2,"passed":1}}}`)
	if p, _ := out["prompt"].(string); code != 200 || !strings.Contains(p, "### l04-math") || !strings.Contains(p, "1 of 2 answers passed") || !strings.Contains(p, `"format": "llm-bench-tasks"`) {
		t.Errorf("refine prompt = %d %.300s", code, p)
	}

	// export → import (dry run) changes nothing
	resp, err := http.Get(hs.URL + "/api/library/export")
	if err != nil {
		t.Fatal(err)
	}
	exported, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "llm-bench-tasks-") {
		t.Errorf("export headers = %v", resp.Header)
	}
	code, out = do(t, "POST", hs.URL+"/api/library/import?dry_run=1", string(exported))
	rep := out["report"].(map[string]any)
	if code != 200 || rep["unchanged"] != float64(101) || len(rep["added"].([]any)) != 0 || rep["applied"] != false {
		t.Errorf("round trip = %d %v", code, rep)
	}
	code, out = do(t, "POST", hs.URL+"/api/library/import", `[{"id":"x","level":2,"category":"math","prompt":"1+1?","check":{"type":"equals","expected":"2"},"gold":"3"}]`)
	if code != 422 || len(out["report"].(map[string]any)["errors"].([]any)) != 1 {
		t.Errorf("bad import = %d %v", code, out)
	}
	if code, _ = do(t, "DELETE", hs.URL+"/api/library/tasks/new-1", ""); code != 204 {
		t.Errorf("delete = %d", code)
	}

	// read-only library
	hs2, _ := newTestServer(t, time.Millisecond)
	if code, _ = do(t, "POST", hs2.URL+"/api/library/tasks", task); code != 403 {
		t.Errorf("read-only create = %d", code)
	}
}

func waitDone(t *testing.T, url, id string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		_, run := do(t, "GET", url+"/api/runs/"+id, "")
		if run["status"] != bench.StatusRunning {
			return run
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("run did not finish")
	return nil
}

func TestProfilesEndpointsAndMultiProfileRun(t *testing.T) {
	store, err := bench.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	srv, err := New(Config{Store: store, Tasks: os.DirFS("../bench/testdata/tasks"), TasksDir: root + "/tasks", ProfilesDir: root + "/profiles",
		Web: llmbench.Web(), NewProvider: func(string, ProviderOptions) (provider.Provider, error) { return slowFake{time.Millisecond}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { srv.Shutdown(); hs.Close() })

	code, out := do(t, "POST", hs.URL+"/api/profiles", `{"id":"p2","name":"Copy","from":"default"}`)
	if code != 201 || out["profile"].(map[string]any)["tasks"] != float64(100) {
		t.Fatalf("copy profile = %d %v", code, out)
	}
	// a chat reply as a string bundle; one bad task → 422 and no profile
	bad := `{"id":"bad","bundle":"` + "```json\\n[{\\\"id\\\":\\\"x\\\",\\\"level\\\":1,\\\"category\\\":\\\"nope\\\",\\\"prompt\\\":\\\"?\\\",\\\"check\\\":{\\\"type\\\":\\\"equals\\\",\\\"expected\\\":\\\"1\\\"},\\\"gold\\\":\\\"1\\\"}]\\n```" + `"}`
	if code, out = do(t, "POST", hs.URL+"/api/profiles", bad); code != 422 {
		t.Errorf("bad bundle = %d %v", code, out)
	}
	if code, out = do(t, "POST", hs.URL+"/api/profiles", `{"id":"mine","name":"My task","description":"Extract order numbers."}`); code != 201 {
		t.Fatalf("empty profile = %d %v", code, out)
	}
	// a PUT changes only the fields it sends
	if code, out = do(t, "PUT", hs.URL+"/api/profiles/mine", `{"system_prompt":"Be brief."}`); code != 200 {
		t.Fatalf("system prompt only = %d %v", code, out)
	}
	if pr := out["profile"].(map[string]any); pr["name"] != "My task" || pr["description"] != "Extract order numbers." {
		t.Errorf("a PUT without name or description changed them: %v", pr)
	}
	code, list := do(t, "GET", hs.URL+"/api/profiles", "")
	if code != 200 || len(list["profiles"].([]any)) != 3 {
		t.Fatalf("profiles = %v", list)
	}

	// library calls are scoped by ?profile=
	if code, _ = do(t, "PUT", hs.URL+"/api/library/categories/orders?profile=mine", `{"label":"Orders"}`); code != 204 {
		t.Fatalf("category in mine = %d", code)
	}
	task := `{"id":"add","level":1,"category":"orders","prompt":"Order #A-17 shipped. Reply with only the order number.","check":{"type":"equals","expected":"A-17"},"gold":"A-17"}`
	if code, out = do(t, "POST", hs.URL+"/api/library/tasks?profile=mine", task); code != 201 {
		t.Fatalf("task in mine = %d %v", code, out)
	}
	_, lib := do(t, "GET", hs.URL+"/api/library?profile=mine", "")
	if len(lib["tasks"].([]any)) != 1 || lib["name"] != "My task" {
		t.Errorf("mine = %v", lib)
	}
	_, def := do(t, "GET", hs.URL+"/api/library", "")
	if len(def["tasks"].([]any)) != 100 {
		t.Errorf("default changed: %d tasks", len(def["tasks"].([]any)))
	}
	if code, _ = do(t, "GET", hs.URL+"/api/library?profile=..%2Fetc", ""); code != 404 {
		t.Errorf("unknown profile = %d", code)
	}

	// one run over three profiles; "add" exists in all of them
	code, meta := do(t, "POST", hs.URL+"/api/runs", `{"provider":"fake","settings":{"profiles":["default","p2","mine"],"models":["m1"],"levels":[1],"modes":["off"],"variants":["plain"]}}`)
	if code != 201 || meta["total"] != float64(21) {
		t.Fatalf("multi-profile run = %d %v", code, meta)
	}
	run := waitDone(t, hs.URL, meta["id"].(string))
	byProfile := map[string]int{}
	for _, r := range run["results"].([]any) {
		res := r.(map[string]any)
		p, _ := res["profile"].(string)
		if res["task_id"] == "add" {
			byProfile[p]++
		}
	}
	if byProfile[""] != 1 || byProfile["p2"] != 1 || byProfile["mine"] != 1 {
		t.Errorf("results for task add by profile = %v", byProfile)
	}
	_, runs := do(t, "GET", hs.URL+"/api/runs", "")
	if ps := runs["runs"].([]any)[0].(map[string]any)["profiles"].([]any); len(ps) != 3 {
		t.Errorf("run profiles = %v", ps)
	}
	_, lib = do(t, "GET", hs.URL+"/api/library?profile=mine", "")
	if lib["usage"].(map[string]any)["add"] != float64(1) {
		t.Errorf("usage in mine = %v", lib["usage"])
	}

	if code, out = do(t, "DELETE", hs.URL+"/api/profiles/p2", ""); code != 200 || !strings.Contains(out["moved_to"].(string), ".trash") {
		t.Errorf("delete = %d %v", code, out)
	}
	if code, _ = do(t, "DELETE", hs.URL+"/api/profiles/default", ""); code != 400 {
		t.Errorf("delete default = %d", code)
	}
	code, info := do(t, "GET", hs.URL+"/api/info", "")
	if code != 200 || len(info["profiles"].([]any)) != 2 {
		t.Errorf("info profiles = %v", info["profiles"])
	}
}
