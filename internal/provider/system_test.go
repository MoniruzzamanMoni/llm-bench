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

func TestOllamaDescribe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"models":[{"name":"llama3.2:latest","size":2019393189,"digest":"a80c4f17acd5",
		  "details":{"format":"gguf","family":"llama","parameter_size":"3.2B","quantization_level":"Q4_K_M","context_length":131072},
		  "capabilities":["completion","tools"]}]}`))
	}))
	defer srv.Close()
	info, err := NewOllama(srv.URL).Describe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"llama3.2:latest", "llama3.2"} {
		m := info[name]
		if m.Digest != "a80c4f17acd5" || m.Quantization != "Q4_K_M" || m.ParameterSize != "3.2B" || m.SizeBytes != 2019393189 || m.ContextLength != 131072 {
			t.Errorf("%s = %+v", name, m)
		}
	}
}
