package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	llmbench "llm-bench"
	"llm-bench/internal/bench"
	"llm-bench/internal/provider"
)

// toolFake answers with every item it sees asked for, except model "bad".
type toolFake struct{ schemas *int }

func (toolFake) Name() string                                     { return "ollama" }
func (toolFake) Models(context.Context) ([]provider.Model, error) { return nil, nil }
func (f toolFake) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	if len(r.ReplySchema) > 0 && r.Think != nil && !*r.Think && strings.Contains(r.Messages[0].Content, "confidential") {
		*f.schemas++
	}
	out := `{"items":[]}`
	if r.Model == "good" && strings.Contains(r.Messages[1].Content, "Tiger-42-lamp") {
		out = `{"items":[{"text":"Tiger-42-lamp","type":"secret"}]}`
	}
	return &provider.Response{Content: out, DoneReason: "stop", CompletionTokens: 5, Latency: time.Millisecond}, nil
}

func TestToolBenchRunAndRanking(t *testing.T) {
	store, err := bench.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, schemas := t.TempDir(), 0
	srv, err := New(Config{Store: store, Tasks: os.DirFS("../bench/testdata/tasks"), TasksDir: root + "/tasks", ProfilesDir: root + "/profiles",
		Web: llmbench.Web(), NewProvider: func(string, ProviderOptions) (provider.Provider, error) { return toolFake{&schemas}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { srv.Shutdown(); hs.Close() })
	text, err := os.ReadFile("testdata/tool-redact.json") // copied by Private AI Tools
	if err != nil {
		t.Fatal(err)
	}
	send := func(text string, dry bool) (int, map[string]any) {
		b, _ := json.Marshal(map[string]any{"text": text, "dry_run": dry})
		return do(t, "POST", hs.URL+"/api/tools/bench", string(b))
	}
	ranking := func() map[string]any {
		_, out := do(t, "GET", hs.URL+"/api/tools/private-redact/ranking", "")
		return out
	}

	for _, bad := range []string{"", "hello", `{"tasks":[]}`, `{"tasks":[],"tool":{"app":"x"}}`} {
		if code, out := send(bad, true); code != 400 {
			t.Errorf("%q = %d %v", bad, code, out)
		}
	}
	if code, out := send(string(text), true); code != 200 || out["state"] != "new" || out["tasks"] != 20.0 || out["name"] != "Redact" {
		t.Fatal(code, out)
	}
	if ranking()["found"] != false {
		t.Fatal("a dry run made the bench")
	}
	if code, out := send(string(text), false); code != 200 {
		t.Fatal(code, out)
	}
	if _, out := send(string(text), true); out["state"] != "same" {
		t.Error(out)
	}

	code, run := do(t, "POST", hs.URL+"/api/runs", `{"provider":"ollama","settings":{"profiles":["private-redact"],"models":["good","bad"],"levels":[1],"modes":["off"],"variants":["plain"],"max_tokens":1500}}`)
	if code != 201 {
		t.Fatal(code, run)
	}
	var list []any
	for i := 0; i < 200; i++ {
		if list = ranking()["models"].([]any); len(list) == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(list) != 2 {
		t.Fatal("no ranking", ranking())
	}
	b, g := list[0].(map[string]any), list[1].(map[string]any)
	if b["model"] != "bad" || b["passed"] != 2.0 || g["passed"] != 3.0 || g["scored"] != 20.0 {
		t.Errorf("%v %v", b, g)
	}
	if schemas != 40 {
		t.Errorf("%d of 40 requests used the tool's own settings", schemas)
	}

	// Editing the description keeps what the tool said about itself.
	if code, out := do(t, "PUT", hs.URL+"/api/profiles/private-redact", `{"app":{"samples":"x"}}`); code != 200 || ranking()["found"] != true {
		t.Error("the tool is forgotten", code, out)
	}
	// Tasks added here stay when the tool sends new questions; old results no longer count.
	if code, out := do(t, "POST", hs.URL+"/api/library/tasks?profile=private-redact", `{"id":"mine-1","level":1,"category":"names","prompt":"p","check":{"type":"contains","contains":["a"],"excludes":["b"]},"gold":"a"}`); code/100 != 2 {
		t.Fatal(code, out)
	}
	next := strings.Replace(strings.Replace(string(text), "Tiger-42-lamp", "Tiger-43-lamp", -1), `"version": "`, `"version": "x`, 1)
	if code, out := send(next, false); code != 200 || out["state"] != "changed" || out["kept"] != 1.0 {
		t.Error(code, out)
	}
	if r := ranking(); len(r["models"].([]any)) != 0 || !strings.HasPrefix(r["version"].(string), "x") {
		t.Error(r)
	}
}

func TestExcludes(t *testing.T) {
	c := bench.Check{Type: "contains", Contains: []string{"Will"}, Excludes: []string{"Thursday"}}
	if ok, why := c.Evaluate("will"); !ok {
		t.Error(why)
	}
	if ok, why := c.Evaluate("Will, Thursday"); ok || !strings.Contains(why, "Thursday") {
		t.Error(ok, why)
	}
}
