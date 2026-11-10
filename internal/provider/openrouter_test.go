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

const modelsJSON = `{"data":[
 {"id":"free/plain:free","name":"Plain","context_length":8000,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["max_tokens"]},
 {"id":"free/think:free","name":"Think","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["reasoning"],"reasoning":{"mandatory":false}},
 {"id":"free/always:free","name":"Always","pricing":{"prompt":"0","completion":"0"},"reasoning":{"mandatory":true}},
 {"id":"paid/model","name":"Paid","pricing":{"prompt":"0.000001","completion":"0.000002"}}
]}`

type fakeOR struct {
	mu       sync.Mutex
	bodies   []map[string]any
	statuses []int // queued statuses for /chat/completions; 200 when empty
	header   http.Header
	errBody  string
}

func (f *fakeOR) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/models" {
		_, _ = w.Write([]byte(modelsJSON))
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	f.bodies = append(f.bodies, body)
	status := 200
	if len(f.statuses) > 0 {
		status, f.statuses = f.statuses[0], f.statuses[1:]
	}
	f.mu.Unlock()
	if status != 200 {
		for k, v := range f.header {
			w.Header()[k] = v
		}
		w.WriteHeader(status)
		msg := f.errBody
		if msg == "" {
			msg = `{"error":{"code":429,"message":"Rate limit exceeded"}}`
		}
		_, _ = w.Write([]byte(msg))
		return
	}
	if r.Header.Get("Authorization") != "Bearer k" {
		w.WriteHeader(401)
		return
	}
	_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"43","reasoning":"17+26"},"finish_reason":"stop"}],
	  "usage":{"prompt_tokens":12,"completion_tokens":30,"completion_tokens_details":{"reasoning_tokens":28}}}`))
}

func newOR(t *testing.T, f *fakeOR) (*OpenRouter, *[]time.Duration) {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	var sleeps []time.Duration
	var mu sync.Mutex
	return NewOpenRouter(OpenRouterOptions{BaseURL: srv.URL, APIKey: "k", MinInterval: time.Hour,
		Sleep: func(ctx context.Context, d time.Duration) error {
			mu.Lock()
			sleeps = append(sleeps, d)
			mu.Unlock()
			return ctx.Err()
		}}), &sleeps
}

func ptr[T any](v T) *T { return &v }

func TestOpenRouterModels(t *testing.T) {
	o, _ := newOR(t, &fakeOR{})
	list, err := o.Models(context.Background())
	if err != nil || len(list) != 4 {
		t.Fatalf("models = %v, %v", list, err)
	}
	want := map[string][2]string{
		"free/plain:free": {"true", "none"}, "free/think:free": {"true", "optional"},
		"free/always:free": {"true", "mandatory"}, "paid/model": {"false", "none"},
	}
	for _, m := range list {
		w := want[m.ID]
		if (m.Free && w[0] != "true") || (!m.Free && w[0] != "false") || m.Reasoning != w[1] {
			t.Errorf("%s: free=%v reasoning=%s, want %v", m.ID, m.Free, m.Reasoning, w)
		}
	}
}

func TestOpenRouterChatAndReasoningSwitch(t *testing.T) {
	f := &fakeOR{}
	o, sleeps := newOR(t, f)
	ctx := context.Background()
	temp, seed := 0.0, 42
	resp, err := o.Chat(ctx, Request{Model: "free/think:free", Messages: []Message{{Role: "user", Content: "x"}},
		MaxTokens: 256, Temperature: &temp, Seed: &seed, Think: ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "43" || resp.Reasoning != "17+26" || resp.CompletionTokens != 30 || resp.ReasoningTokens != 28 || resp.Latency <= 0 {
		t.Errorf("resp = %+v", resp)
	}
	b := f.bodies[0]
	if b["max_tokens"] != float64(256) || b["seed"] != float64(42) || b["temperature"] != float64(0) {
		t.Errorf("body = %v", b)
	}
	if r, _ := b["reasoning"].(map[string]any); r["enabled"] != true {
		t.Errorf("think=on must send reasoning.enabled=true: %v", b["reasoning"])
	}
	if _, err := o.Chat(ctx, Request{Model: "free/think:free", Think: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.bodies[1]["reasoning"].(map[string]any); r["effort"] != "none" {
		t.Errorf("think=off must send effort none: %v", f.bodies[1]["reasoning"])
	}
	if _, err := o.Chat(ctx, Request{Model: "free/plain:free", Think: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, has := f.bodies[2]["reasoning"]; has {
		t.Error("no reasoning param for a model without reasoning")
	}
	if _, err := o.Chat(ctx, Request{Model: "free/plain:free", Think: ptr(true)}); !errors.Is(err, ErrThinkingUnsupported) {
		t.Errorf("want ErrThinkingUnsupported, got %v", err)
	}
	if _, err := o.Chat(ctx, Request{Model: "free/always:free", Think: ptr(false)}); !errors.Is(err, ErrThinkingMandatory) {
		t.Errorf("want ErrThinkingMandatory, got %v", err)
	}
	// Requests after the first wait for the rate limiter.
	if len(*sleeps) == 0 || (*sleeps)[0] < 59*time.Minute {
		t.Errorf("expected a rate-limit wait close to MinInterval, got %v", *sleeps)
	}
}

func TestOpenRouterRetriesThenSucceeds(t *testing.T) {
	f := &fakeOR{statuses: []int{429, 503}, header: http.Header{"Retry-After": {"7"}}}
	o, sleeps := newOR(t, f)
	resp, err := o.Chat(context.Background(), Request{Model: "free/plain:free"})
	if err != nil || resp.Content != "43" {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	if len(f.bodies) != 3 {
		t.Errorf("attempts = %d, want 3", len(f.bodies))
	}
	found := false
	for _, d := range *sleeps {
		if d == 7*time.Second {
			found = true
		}
	}
	if !found {
		t.Errorf("Retry-After not honoured: %v", *sleeps)
	}
}

func TestOpenRouterDailyLimitStopsImmediately(t *testing.T) {
	f := &fakeOR{statuses: []int{429, 429, 429},
		errBody: `{"error":{"code":429,"message":"Rate limit exceeded: free-models-per-day"}}`}
	o, _ := newOR(t, f)
	_, err := o.Chat(context.Background(), Request{Model: "free/plain:free"})
	if !errors.Is(err, ErrDailyLimit) {
		t.Fatalf("want ErrDailyLimit, got %v", err)
	}
	if len(f.bodies) != 1 {
		t.Errorf("daily limit must not be retried, attempts = %d", len(f.bodies))
	}
}

func TestOpenRouterGivesUpAfterMaxRetries(t *testing.T) {
	f := &fakeOR{statuses: []int{502, 502, 502, 502, 502, 502}, errBody: `{"error":{"message":"upstream down"}}`}
	o, _ := newOR(t, f)
	_, err := o.Chat(context.Background(), Request{Model: "free/plain:free"})
	if err == nil || !strings.Contains(err.Error(), "upstream down") || len(f.bodies) != 4 {
		t.Errorf("err=%v attempts=%d (want 4: one try and three retries)", err, len(f.bodies))
	}
}

func TestOpenRouterErrorInsideOKResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			_, _ = w.Write([]byte(modelsJSON))
			return
		}
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"bad model"}}`))
	}))
	defer srv.Close()
	o := NewOpenRouter(OpenRouterOptions{BaseURL: srv.URL, APIKey: "k", Sleep: func(context.Context, time.Duration) error { return nil }})
	if _, err := o.Chat(context.Background(), Request{Model: "x"}); err == nil || !strings.Contains(err.Error(), "bad model") {
		t.Errorf("err = %v", err)
	}
}

func TestOpenRouterNeedsKey(t *testing.T) {
	o := NewOpenRouter(OpenRouterOptions{BaseURL: "http://127.0.0.1:1"})
	if _, err := o.Chat(context.Background(), Request{Model: "x"}); err == nil || !strings.Contains(err.Error(), "API key") {
		t.Errorf("err = %v", err)
	}
}

func TestOllamaThinkingFallbacks(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		bodies = append(bodies, b)
		if _, has := b["think"]; has {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"\"m\" does not support thinking"}`))
			return
		}
		_, _ = w.Write([]byte(`{"message":{"content":"ok"},"done_reason":"stop","eval_count":3,"eval_duration":100000000}`))
	}))
	defer srv.Close()
	o := NewOllama(srv.URL)
	if _, err := o.Chat(context.Background(), Request{Model: "m", Think: ptr(true)}); !errors.Is(err, ErrThinkingUnsupported) {
		t.Errorf("think on: %v", err)
	}
	r, err := o.Chat(context.Background(), Request{Model: "m", Think: ptr(false)})
	if err != nil || r.Content != "ok" || r.EvalDuration != 100*time.Millisecond {
		t.Errorf("think off should retry without the flag: %+v %v", r, err)
	}
}

// The body OpenRouter returns when a free model's host is overloaded
// (reported in LibreChat discussion #11480).
const upstreamBusy = `{"error":{"code":429,"message":"Provider returned error","metadata":{"is_byok":false,"provider_name":"OpenInference","raw":"openai/gpt-oss-120b:free is temporarily rate-limited upstream. Please retry shortly, or add your own key to accumulate your rate limits: https://openrouter.ai/settings/integrations"}}}`

func TestUpstreamRateLimitIsExplainedAndRetriedPatiently(t *testing.T) {
	f := &fakeOR{statuses: []int{429, 429, 429, 429}, errBody: upstreamBusy}
	o, sleeps := newOR(t, f)
	_, err := o.Chat(context.Background(), Request{Model: "free/plain:free"})
	if !errors.Is(err, ErrUpstreamBusy) {
		t.Fatalf("want ErrUpstreamBusy, got %v", err)
	}
	for _, want := range []string{"rate-limited upstream", "OpenInference"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err, want)
		}
	}
	if errors.Is(err, ErrDailyLimit) {
		t.Error("an upstream limit must not be mistaken for the daily limit")
	}
	if len(f.bodies) != 4 {
		t.Errorf("attempts = %d, want 4", len(f.bodies))
	}
	var waits []time.Duration
	for _, d := range *sleeps {
		if d < 10*time.Minute { // skip the rate limiter's spacing (MinInterval is an hour in tests)
			waits = append(waits, d)
		}
	}
	if len(waits) != 3 || waits[0] != 15*time.Second || waits[1] != 30*time.Second || waits[2] != time.Minute {
		t.Errorf("backoff = %v, want [15s 30s 1m0s]", waits)
	}
}

func TestUpstreamRateLimitRecovers(t *testing.T) {
	f := &fakeOR{statuses: []int{429}, errBody: upstreamBusy}
	o, _ := newOR(t, f)
	resp, err := o.Chat(context.Background(), Request{Model: "free/plain:free"})
	if err != nil || resp.Content != "43" {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
}

func TestNoRetriesOption(t *testing.T) {
	f := &fakeOR{statuses: []int{429}, errBody: upstreamBusy}
	srv := httptest.NewServer(f)
	defer srv.Close()
	o := NewOpenRouter(OpenRouterOptions{BaseURL: srv.URL, APIKey: "k", MaxRetries: -1,
		Sleep: func(context.Context, time.Duration) error { return nil }})
	if _, err := o.Chat(context.Background(), Request{Model: "x"}); !errors.Is(err, ErrUpstreamBusy) || len(f.bodies) != 1 {
		t.Errorf("err=%v attempts=%d, want one attempt", err, len(f.bodies))
	}
}

func TestErrorTextFormats(t *testing.T) {
	cases := map[string]string{
		upstreamBusy: "Provider returned error (provider: OpenInference): openai/gpt-oss-120b:free is temporarily rate-limited upstream",
		`{"error":{"code":502,"message":"Provider returned error","metadata":{"provider_name":"X","raw":"{\"error\":{\"message\":\"model overloaded\"}}"}}}`: "Provider returned error (provider: X): model overloaded",
		`{"error":"model 'nope' not found"}`:                           "model 'nope' not found",
		`{"error":{"code":401,"message":"No auth credentials found"}}`: "No auth credentials found",
		`<html>bad gateway</html>`:                                     "<html>bad gateway</html>",
	}
	for body, want := range cases {
		if got := errorText([]byte(body)); !strings.HasPrefix(got, want) {
			t.Errorf("errorText(%s)\n got  %q\n want prefix %q", body, got, want)
		}
	}
	if !isUpstream([]byte(upstreamBusy)) || isUpstream([]byte(`{"error":{"code":429,"message":"Rate limit exceeded: free-models-per-min"}}`)) {
		t.Error("isUpstream misclassifies")
	}
}
