package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAnthropicChatAndModels(t *testing.T) {
	calls := 0
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "k" || r.Header.Get("anthropic-version") == "" {
			t.Errorf("headers: %v", r.Header)
		}
		switch r.URL.Path {
		case "/v1/models":
			w.Write([]byte(`{"data":[{"id":"claude-b","display_name":"B"},{"id":"claude-a","display_name":"A"}],"has_more":false}`))
		case "/v1/messages":
			calls++
			if calls == 1 {
				w.WriteHeader(529)
				w.Write([]byte(`{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`))
				return
			}
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			if body["system"] != "Be brief." || body["max_tokens"].(float64) != 8192 {
				t.Errorf("body = %v", body)
			}
			if msgs := body["messages"].([]any); len(msgs) != 1 {
				t.Errorf("messages = %v", msgs)
			}
			w.Write([]byte(`{"content":[{"type":"text","text":"OK"}],"stop_reason":"end_turn","usage":{"input_tokens":5,"output_tokens":1}}`))
		}
	}))
	defer hs.Close()
	a := NewAnthropic(AnthropicOptions{BaseURL: hs.URL, APIKey: "k", Sleep: func(context.Context, time.Duration) error { return nil }})
	ms, err := a.Models(context.Background())
	if err != nil || len(ms) != 2 || ms[0].ID != "claude-a" {
		t.Fatalf("models = %v, %v", ms, err)
	}
	r, err := a.Chat(context.Background(), Request{Model: "claude-a", Messages: []Message{{Role: "system", Content: "Be brief."}, {Role: "user", Content: "Hi"}}})
	if err != nil || r.Content != "OK" || r.DoneReason != "stop" || r.CompletionTokens != 1 {
		t.Fatalf("chat = %+v, %v", r, err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want a retry after 529", calls)
	}
	on := true
	if _, err := a.Chat(context.Background(), Request{Model: "m", Think: &on}); !errors.Is(err, ErrThinkingUnsupported) {
		t.Errorf("think on: %v", err)
	}
}

func TestAnthropicErrorMessage(t *testing.T) {
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte(`{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`))
	}))
	defer hs.Close()
	a := NewAnthropic(AnthropicOptions{BaseURL: hs.URL, APIKey: "bad"})
	_, err := a.Chat(context.Background(), Request{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
	if err == nil || !strings.Contains(err.Error(), "invalid x-api-key") {
		t.Fatalf("err = %v", err)
	}
}

func TestClaudeCodeChat(t *testing.T) {
	var gotArgs []string
	var gotIn string
	c := &ClaudeCode{Bin: "claude", run: func(_ context.Context, dir string, args []string, stdin string) ([]byte, []byte, error) {
		if dir == "" {
			t.Error("no temporary folder")
		}
		gotArgs, gotIn = args, stdin
		return []byte(`{"type":"result","subtype":"success","is_error":false,"result":"OK","usage":{"input_tokens":3,"output_tokens":1}}`), nil, nil
	}}
	r, err := c.Chat(context.Background(), Request{Model: "sonnet", Messages: []Message{{Role: "system", Content: "S"}, {Role: "user", Content: "Hi"}}})
	if err != nil || r.Content != "OK" {
		t.Fatalf("chat = %+v, %v", r, err)
	}
	joined := strings.Join(gotArgs, " ")
	for _, want := range []string{"-p", "--output-format json", "--model sonnet", "--system-prompt S", "--permission-mode dontAsk"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args %q lack %q", joined, want)
		}
	}
	if strings.Contains(joined, "--bare") {
		t.Error("--bare ignores the user's login")
	}
	if gotIn != "Hi" {
		t.Errorf("stdin = %q", gotIn)
	}
	c.run = func(context.Context, string, []string, string) ([]byte, []byte, error) {
		return []byte(`{"type":"result","is_error":true,"result":"Not logged in"}`), nil, errors.New("exit status 1")
	}
	if _, err := c.Chat(context.Background(), Request{Messages: []Message{{Role: "user", Content: "x"}}}); err == nil || !strings.Contains(err.Error(), "Not logged in") {
		t.Errorf("err = %v", err)
	}
}
