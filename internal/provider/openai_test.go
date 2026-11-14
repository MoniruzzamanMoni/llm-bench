package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeOAI imitates an OpenAI-compatible server. behave decides the reply for
// each chat request body; it returns a status and a JSON body.
type fakeOAI struct {
	mu     sync.Mutex
	models string
	bodies []map[string]any
	auth   []string
	behave func(body map[string]any) (int, string)
}

func (f *fakeOAI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	f.mu.Unlock()
	if strings.HasSuffix(r.URL.Path, "/models") {
		_, _ = w.Write([]byte(f.models))
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	f.bodies = append(f.bodies, body)
	f.mu.Unlock()
	code, out := 200, `{"choices":[{"message":{"content":"43"},"finish_reason":"stop"}],"usage":{"prompt_tokens":9,"completion_tokens":2}}`
	if f.behave != nil {
		code, out = f.behave(body)
	}
	w.WriteHeader(code)
	_, _ = w.Write([]byte(out))
}

func newOAI(t *testing.T, preset string, f *fakeOAI, key string) *OpenAI {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	p, _ := LookupPreset(preset)
	o, err := NewOpenAI(OpenAIOptions{Preset: p, BaseURL: srv.URL + "/v1", APIKey: key, MinInterval: time.Millisecond,
		Sleep: func(context.Context, time.Duration) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestOpenAIModelListsAreNormalised(t *testing.T) {
	cases := map[string]string{
		// Groq style: {"data": [...]} with context_window and non-chat models
		`{"data":[{"id":"llama-3.1-8b-instant","context_window":131072},{"id":"whisper-large-v3"},{"id":"meta-llama/llama-guard-4-12b"}]}`: "llama-3.1-8b-instant",
		// Google style: "models/" prefix and image models
		`{"object":"list","data":[{"id":"models/gemma-3-4b-it"},{"id":"models/imagen-4.0-generate"},{"id":"models/text-embedding-004"}]}`: "gemma-3-4b-it",
		// GitHub Models catalog: a bare array
		`[{"id":"openai/gpt-4.1-mini","name":"GPT-4.1 mini"},{"id":"openai/text-embedding-3-small","name":"emb"}]`: "openai/gpt-4.1-mini",
	}
	for body, want := range cases {
		o := newOAI(t, "custom", &fakeOAI{models: body}, "")
		list, err := o.Models(context.Background())
		if err != nil || len(list) != 1 || list[0].ID != want {
			t.Errorf("%s\n  -> %+v %v, want only %s", body, list, err, want)
		}
	}
	o := newOAI(t, "custom", &fakeOAI{models: `{"data":[{"id":"llama-3.1-8b-instant","context_window":131072}]}`}, "")
	list, _ := o.Models(context.Background())
	if list[0].ContextLength != 131072 {
		t.Errorf("context window not read: %+v", list[0])
	}
}

func TestOpenAIChatSendsSettingsAndKey(t *testing.T) {
	f := &fakeOAI{behave: func(map[string]any) (int, string) {
		return 200, `{"choices":[{"message":{"content":"43"},"finish_reason":"stop"}],"usage":{"prompt_tokens":9,"completion_tokens":20,"completion_time":0.5}}`
	}}
	o := newOAI(t, "groq", f, "gsk-test")
	temp, seed := 0.0, 7
	r, err := o.Chat(context.Background(), Request{Model: "m", Messages: []Message{{Role: "user", Content: "17+26?"}},
		MaxTokens: 128, Temperature: &temp, Seed: &seed})
	if err != nil {
		t.Fatal(err)
	}
	if r.Content != "43" || r.EvalDuration != 500*time.Millisecond || r.Latency <= 0 {
		t.Errorf("resp = %+v", r)
	}
	b := f.bodies[0]
	if b["model"] != "m" || b["max_tokens"] != float64(128) || b["seed"] != float64(7) || b["temperature"] != float64(0) {
		t.Errorf("body = %v", b)
	}
	if _, has := b["reasoning_effort"]; has {
		t.Error("no thinking parameter should be sent for the model default")
	}
	if f.auth[len(f.auth)-1] != "Bearer gsk-test" {
		t.Errorf("auth header = %q", f.auth)
	}
}

func TestOpenAIReasoningEffortSwitch(t *testing.T) {
	f := &fakeOAI{}
	o := newOAI(t, "google", f, "k")
	yes, no := true, false
	if _, err := o.Chat(context.Background(), Request{Model: "gemini-2.5-flash", Think: &no}); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Chat(context.Background(), Request{Model: "gemini-2.5-flash", Think: &yes}); err != nil {
		t.Fatal(err)
	}
	if f.bodies[0]["reasoning_effort"] != "none" || f.bodies[1]["reasoning_effort"] != "medium" {
		t.Errorf("efforts = %v / %v", f.bodies[0]["reasoning_effort"], f.bodies[1]["reasoning_effort"])
	}
}

func TestOpenAIThinkingFallbacks(t *testing.T) {
	yes, no := true, false
	ctx := context.Background()
	reject := func(body map[string]any) (int, string) {
		if _, has := body["reasoning_effort"]; has {
			return 400, `{"error":{"message":"reasoning_effort is not supported with this model","type":"invalid_request_error"}}`
		}
		return 200, `{"choices":[{"message":{"content":"43"},"finish_reason":"stop"}],"usage":{"completion_tokens":2}}`
	}

	// A model with no thinking rejects the switch: "off" retries plainly and succeeds…
	f := &fakeOAI{behave: reject}
	o := newOAI(t, "groq", f, "k")
	if r, err := o.Chat(ctx, Request{Model: "llama", Think: &no}); err != nil || r.Content != "43" || len(f.bodies) != 2 {
		t.Errorf("off on a plain model: %v %v (requests %d)", r, err, len(f.bodies))
	}
	// …and "on" is reported as unsupported.
	if _, err := o.Chat(ctx, Request{Model: "llama", Think: &yes}); !errors.Is(err, ErrThinkingUnsupported) {
		t.Errorf("on: want ErrThinkingUnsupported, got %v", err)
	}

	// A model that always reasons: "off" is rejected, the retry shows reasoning → mandatory.
	always := &fakeOAI{behave: func(body map[string]any) (int, string) {
		if body["reasoning_effort"] == "none" {
			return 400, `{"error":{"message":"reasoning_effort none is not supported for this model"}}`
		}
		return 200, `{"choices":[{"message":{"content":"43","reasoning":"let me think"},"finish_reason":"stop"}],"usage":{"completion_tokens":40}}`
	}}
	o = newOAI(t, "groq", always, "k")
	if _, err := o.Chat(ctx, Request{Model: "gpt-oss", Think: &no}); !errors.Is(err, ErrThinkingMandatory) {
		t.Errorf("want ErrThinkingMandatory, got %v", err)
	}

	// A server with no switch: "on" cannot be forced; "off" is fine unless the model reasons.
	local := &fakeOAI{behave: func(map[string]any) (int, string) {
		return 200, `{"choices":[{"message":{"content":"<think>hmm</think>43"},"finish_reason":"stop"}]}`
	}}
	o = newOAI(t, "lmstudio", local, "")
	if _, err := o.Chat(ctx, Request{Model: "qwen3", Think: &yes}); !errors.Is(err, ErrThinkingUnsupported) || len(local.bodies) != 0 {
		t.Errorf("on without a switch: %v (sent %d)", err, len(local.bodies))
	}
	if _, err := o.Chat(ctx, Request{Model: "qwen3", Think: &no}); !errors.Is(err, ErrThinkingMandatory) {
		t.Errorf("thinking model behind a server with no switch: %v", err)
	}
	if r, err := o.Chat(ctx, Request{Model: "qwen3"}); err != nil || !strings.Contains(r.Content, "43") {
		t.Errorf("model default must just work: %v %v", r, err)
	}

	// A wrong model name is a real error, not a thinking problem.
	bad := &fakeOAI{behave: func(map[string]any) (int, string) {
		return 404, `{"error":{"message":"The model 'nope' does not exist"}}`
	}}
	o = newOAI(t, "groq", bad, "k")
	if _, err := o.Chat(ctx, Request{Model: "nope", Think: &yes}); err == nil || errors.Is(err, ErrThinkingUnsupported) {
		t.Errorf("unknown model: %v", err)
	}
}

func TestOpenAITemplateKwargsAndReasoningContent(t *testing.T) {
	f := &fakeOAI{behave: func(body map[string]any) (int, string) {
		kw, _ := body["chat_template_kwargs"].(map[string]any)
		if kw["enable_thinking"] == true {
			return 200, `{"choices":[{"message":{"content":"43","reasoning_content":"17+26=43"},"finish_reason":"stop"}]}`
		}
		return 200, `{"choices":[{"message":{"content":"43"},"finish_reason":"stop"}]}`
	}}
	o := newOAI(t, "llamacpp", f, "")
	yes, no := true, false
	r, err := o.Chat(context.Background(), Request{Model: "qwen3", Think: &yes})
	if err != nil || r.Reasoning != "17+26=43" {
		t.Errorf("on: %+v %v", r, err)
	}
	if _, err := o.Chat(context.Background(), Request{Model: "qwen3", Think: &no}); err != nil {
		t.Errorf("off: %v", err)
	}
	if kw, _ := f.bodies[1]["chat_template_kwargs"].(map[string]any); kw["enable_thinking"] != false {
		t.Errorf("off must send enable_thinking=false: %v", f.bodies[1])
	}
}

func TestOpenAIKeysLimitsAndAddresses(t *testing.T) {
	p, _ := LookupPreset("groq")
	o, err := NewOpenAI(OpenAIOptions{Preset: p})
	if err != nil {
		t.Fatal(err)
	}
	if o.HasKey() {
		t.Error("groq without a key must report HasKey false")
	}
	if _, err := o.Chat(context.Background(), Request{Model: "m"}); err == nil || !strings.Contains(err.Error(), "GROQ_API_KEY") {
		t.Errorf("missing key error should name the variable: %v", err)
	}
	if lm, _ := LookupPreset("lmstudio"); !func() bool { c, _ := NewOpenAI(OpenAIOptions{Preset: lm}); return c.HasKey() }() {
		t.Error("local servers need no key")
	}
	c, _ := LookupPreset("custom")
	if _, err := NewOpenAI(OpenAIOptions{Preset: c}); err == nil {
		t.Error("custom needs a base URL")
	}
	if _, err := NewOpenAI(OpenAIOptions{Preset: c, BaseURL: "localhost:1234"}); err == nil {
		t.Error("a base URL without a scheme must be rejected")
	}
	t.Setenv("LMSTUDIO_BASE_URL", "http://studio.local:9999/v1")
	lm, _ := LookupPreset("lmstudio")
	if o, _ := NewOpenAI(OpenAIOptions{Preset: lm}); o.BaseURL() != "http://studio.local:9999/v1" {
		t.Errorf("env override ignored: %s", o.BaseURL())
	}

	// Groq's daily request limit stops instead of retrying
	daily := &fakeOAI{behave: func(map[string]any) (int, string) {
		return 429, `{"error":{"message":"Rate limit reached for model ` + "`llama`" + ` on requests per day (RPD): Limit 1000, Used 1000, Requested 1.","type":"requests","code":"rate_limit_exceeded"}}`
	}}
	g := newOAI(t, "groq", daily, "k")
	if _, err := g.Chat(context.Background(), Request{Model: "llama"}); !errors.Is(err, ErrDailyLimit) || len(daily.bodies) != 1 {
		t.Errorf("daily limit: %v (requests %d)", err, len(daily.bodies))
	}
	// Google's list-wrapped error body is readable
	if got := errorText([]byte(`[{"error":{"code":429,"message":"Quota exceeded for GenerateRequestsPerDayPerProjectPerModel-FreeTier","status":"RESOURCE_EXHAUSTED"}}]`)); !strings.Contains(got, "Quota exceeded") {
		t.Errorf("list-wrapped error: %q", got)
	}
	if !isDailyLimit("Quota exceeded for GenerateRequestsPerDayPerProjectPerModel-FreeTier", http.Header{}) {
		t.Error("Google's per-day quota should count as a daily limit")
	}
}

func TestOpenAISeedHandling(t *testing.T) {
	seed := 7
	ctx := context.Background()
	ok := `{"choices":[{"message":{"content":"43"},"finish_reason":"stop"}],"usage":{"completion_tokens":2}}`

	// Google's endpoint has no seed field: it is never sent.
	g := &fakeOAI{behave: func(map[string]any) (int, string) { return 200, ok }}
	if _, err := newOAI(t, "google", g, "k").Chat(ctx, Request{Model: "gemini-2.5-flash", Seed: &seed}); err != nil {
		t.Fatal(err)
	}
	if _, has := g.bodies[0]["seed"]; has {
		t.Error("seed should not be sent to Google")
	}

	// Another server rejecting it: retried once without the seed.
	f := &fakeOAI{behave: func(b map[string]any) (int, string) {
		if _, has := b["seed"]; has {
			return 400, `[{"error":{"code":400,"message":"Invalid JSON payload received. Unknown name \"seed\": Cannot find field.","status":"INVALID_ARGUMENT"}}]`
		}
		return 200, ok
	}}
	r, err := newOAI(t, "custom", f, "k").Chat(ctx, Request{Model: "m", Seed: &seed})
	if err != nil {
		t.Fatal(err)
	}
	if r.Content != "43" || len(f.bodies) != 2 {
		t.Errorf("content %q after %d requests", r.Content, len(f.bodies))
	}
}
