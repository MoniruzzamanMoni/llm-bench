package server

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	llmbench "llm-bench"
	"llm-bench/internal/bench"
	"llm-bench/internal/provider"
)

func TestAppsPromptCreateAndAcross(t *testing.T) {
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

	// the filled-in prompt names the app and keeps no brackets to fill
	code, out := do(t, "POST", hs.URL+"/api/apps/prompt", `{"id":"triage","name":"Ticket triage","description":"Sort support emails.","samples":"My card was charged twice","levels":3}`)
	prompt, _ := out["prompt"].(string)
	if code != 200 || !strings.Contains(prompt, "Ticket triage") || !strings.Contains(prompt, "charged twice") ||
		!strings.Contains(prompt, "Levels: 3") || strings.Contains(prompt, "fill in the brackets") || !strings.Contains(prompt, "`triage`") {
		t.Fatalf("app prompt = %d %.400s", code, prompt)
	}
	if code, _ = do(t, "POST", hs.URL+"/api/apps/prompt", `{"name":"x"}`); code != 400 {
		t.Errorf("no description = %d", code)
	}

	app := `"app":{"samples":"s","reply_format":"one word","generation":{"ai_checks":"auto"}}`
	// a dry run checks and creates nothing
	if code, out = do(t, "POST", hs.URL+"/api/profiles", `{"id":"triage","name":"Ticket triage","from":"default","dry_run":true,`+app+`}`); code != 200 || out["dry_run"] != true {
		t.Fatalf("dry run = %d %v", code, out)
	}
	if _, err := os.Stat(root + "/profiles/triage"); err == nil {
		t.Fatal("dry run created the profile")
	}
	code, out = do(t, "POST", hs.URL+"/api/profiles", `{"id":"triage","name":"Ticket triage","description":"Sort support emails.","from":"default","via":"copy-prompt",`+app+`}`)
	if code != 201 {
		t.Fatalf("create = %d %v", code, out)
	}
	pr := out["profile"].(map[string]any)
	if pr["app"] == nil {
		t.Fatalf("no app: %v", pr)
	}
	a := pr["app"].(map[string]any)
	if a["reply_format"] != "one word" || pr["version"] == "" || len(a["source"].([]any)) != 1 {
		t.Fatalf("profile = %v", pr)
	}
	if a["source"].([]any)[0].(map[string]any)["via"] != "copy-prompt" {
		t.Errorf("source = %v", a["source"])
	}
	// editing the app keeps its source
	if code, out = do(t, "PUT", hs.URL+"/api/profiles/triage", `{"app":{"samples":"new"}}`); code != 200 {
		t.Fatalf("put app = %d %v", code, out)
	}
	a = out["profile"].(map[string]any)["app"].(map[string]any)
	if a["samples"] != "new" || a["source"] == nil {
		t.Errorf("after PUT app = %v", a)
	}
	if code, _ = do(t, "PUT", hs.URL+"/api/profiles/triage", `{"app":{"generation":{"ai_checks":"maybe"}}}`); code != 400 {
		t.Errorf("bad ai_checks = %d", code)
	}
	// Claude Code is never benchmarked
	if code, _ = do(t, "POST", hs.URL+"/api/runs", `{"provider":"claude-code","settings":{"models":["sonnet"],"levels":[1]}}`); code != 400 {
		t.Errorf("claude-code run = %d", code)
	}

	// a run on the app shows up in Models across apps, on the current version
	_, meta := do(t, "POST", hs.URL+"/api/runs", `{"provider":"fake","settings":{"models":["m1"],"levels":[1],"modes":["off"],"variants":["plain"],"profiles":["triage"]}}`)
	waitDone(t, hs.URL, meta["id"].(string))
	code, out = do(t, "GET", hs.URL+"/api/across", "")
	if code != 200 {
		t.Fatalf("across = %d %v", code, out)
	}
	rows := out["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	cell := rows[0].(map[string]any)["cells"].(map[string]any)["triage"].(map[string]any)
	if cell["current"] != true || cell["scored"].(float64) == 0 {
		t.Errorf("cell = %v", cell)
	}
	// changing the bench makes the run an older version
	do(t, "PUT", hs.URL+"/api/profiles/triage", `{"system_prompt":"Be brief."}`)
	_, out = do(t, "GET", hs.URL+"/api/across", "")
	cell = out["rows"].([]any)[0].(map[string]any)["cells"].(map[string]any)["triage"].(map[string]any)
	if cell["current"] != false {
		t.Errorf("after an edit, cell = %v", cell)
	}
}
