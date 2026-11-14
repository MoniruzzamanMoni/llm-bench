package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A profile's system prompt must reach the model as a system message, first.
func TestSystemMessageIsSent(t *testing.T) {
	msgs := []Message{{Role: "system", Content: "You are a support agent."}, {Role: "user", Content: "Hi"}}
	check := func(t *testing.T, body []byte) {
		t.Helper()
		var b struct {
			Messages []Message `json:"messages"`
		}
		if err := json.Unmarshal(body, &b); err != nil || len(b.Messages) != 2 || b.Messages[0].Role != "system" || b.Messages[0].Content != "You are a support agent." {
			t.Errorf("messages sent = %s", body)
		}
	}

	t.Run("ollama", func(t *testing.T) {
		var got []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"message":{"content":"ok"},"done_reason":"stop","eval_count":1}`))
		}))
		defer srv.Close()
		if _, err := NewOllama(srv.URL).Chat(context.Background(), Request{Model: "m", Messages: msgs}); err != nil {
			t.Fatal(err)
		}
		check(t, got)
	})
	t.Run("openai-compatible", func(t *testing.T) {
		f := &fakeOAI{behave: func(map[string]any) (int, string) {
			return 200, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"completion_tokens":1}}`
		}}
		if _, err := newOAI(t, "custom", f, "k").Chat(context.Background(), Request{Model: "m", Messages: msgs}); err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(f.bodies[0])
		check(t, body)
	})
}
