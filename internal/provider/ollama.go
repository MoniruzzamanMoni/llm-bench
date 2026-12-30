package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const maxBody = 10 << 20

// Ollama talks to a local Ollama server.
type Ollama struct {
	baseURL string
	client  *http.Client
}

// NewOllama returns a client for the server at baseURL (e.g. http://localhost:11434).
func NewOllama(baseURL string) *Ollama {
	return &Ollama{baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{}}
}

// Name implements Provider.
func (o *Ollama) Name() string { return "ollama" }

type ollamaChatResp struct {
	Message struct {
		Content  string `json:"content"`
		Thinking string `json:"thinking"`
	} `json:"message"`
	DoneReason      string `json:"done_reason"`
	LoadDuration    int64  `json:"load_duration"`
	EvalDuration    int64  `json:"eval_duration"`
	PromptEvalCount int    `json:"prompt_eval_count"`
	EvalCount       int    `json:"eval_count"`
	Error           string `json:"error"`
}

// Chat implements Provider with POST /api/chat (stream=false).
func (o *Ollama) Chat(ctx context.Context, req Request) (*Response, error) {
	body := map[string]any{"model": req.Model, "messages": req.Messages, "stream": false}
	if req.Think != nil {
		body["think"] = *req.Think
	}
	if len(req.ReplySchema) > 0 {
		body["format"] = req.ReplySchema
	}
	opts := map[string]any{}
	if req.MaxTokens > 0 {
		opts["num_predict"] = req.MaxTokens
	}
	if req.Temperature != nil {
		opts["temperature"] = *req.Temperature
	}
	if req.Seed != nil {
		opts["seed"] = *req.Seed
	}
	if len(opts) > 0 {
		body["options"] = opts
	}
	actx, cancel := withTimeout(ctx, req.Timeout)
	defer cancel()
	start := time.Now()
	data, err := o.do(actx, http.MethodPost, "/api/chat", body)
	latency := time.Since(start)
	if err != nil {
		if strings.Contains(err.Error(), "does not support thinking") {
			if req.Think != nil && *req.Think {
				return nil, ErrThinkingUnsupported
			}
			// "think: false" on a model without thinking is a no-op: retry without it.
			req.Think = nil
			return o.Chat(ctx, req)
		}
		return nil, err
	}
	var out ollamaChatResp
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("ollama: decode response: %w", err)
	}
	if out.Error != "" {
		return nil, fmt.Errorf("ollama: %s", out.Error)
	}
	return &Response{
		Content:          out.Message.Content,
		Reasoning:        out.Message.Thinking,
		DoneReason:       out.DoneReason,
		PromptTokens:     out.PromptEvalCount,
		CompletionTokens: out.EvalCount,
		LoadDuration:     time.Duration(out.LoadDuration),
		EvalDuration:     time.Duration(out.EvalDuration),
		Latency:          latency,
	}, nil
}

func withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d)
}

// Models implements Provider with GET /api/tags. Ollama does not say which
// models can think, so Reasoning is "unknown"; the runner finds out per model.
func (o *Ollama) Models(ctx context.Context) ([]Model, error) {
	data, err := o.do(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Models []struct {
			Name        string  `json:"name"`
			Size        float64 `json:"size"`
			RemoteModel string  `json:"remote_model"`
			RemoteHost  string  `json:"remote_host"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("ollama: decode tags: %w", err)
	}
	out := make([]Model, 0, len(resp.Models))
	for _, m := range resp.Models {
		_, tag, _ := strings.Cut(m.Name, ":")
		cloud := m.RemoteModel != "" || m.RemoteHost != "" || tag == "cloud" || strings.HasSuffix(tag, "-cloud")
		out = append(out, Model{ID: m.Name, Name: m.Name, Free: true, Reasoning: "unknown", Size: int64(m.Size), Cloud: cloud})
	}
	return out, nil
}

// Prepare implements Preparer: it unloads every loaded model so the next one starts cold.
func (o *Ollama) Prepare(ctx context.Context, _ string) error {
	data, err := o.do(ctx, http.MethodGet, "/api/ps", nil)
	if err != nil {
		return err
	}
	var ps struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &ps); err != nil {
		return err
	}
	for _, m := range ps.Models {
		if _, err := o.do(ctx, http.MethodPost, "/api/generate", map[string]any{"model": m.Name, "keep_alive": 0}); err != nil {
			return err
		}
	}
	return nil
}

func (o *Ollama) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, o.baseURL+path, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("ollama: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama: status %d: %s", resp.StatusCode, errorText(data))
	}
	return data, nil
}

// errorText extracts a readable message from an error body: Ollama's
// {"error": "..."} or OpenRouter's {"error": {"message", "metadata"}}, falling
// back to the raw body.
func errorText(data []byte) string {
	if t := strings.TrimSpace(string(data)); strings.HasPrefix(t, "[") {
		var list []json.RawMessage
		if json.Unmarshal(data, &list) == nil && len(list) > 0 {
			data = list[0] // Google's OpenAI endpoint wraps errors in a list
		}
	}
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && len(e.Error) > 0 {
		var s string
		if json.Unmarshal(e.Error, &s) == nil && s != "" {
			return s
		}
		if _, msg := embeddedError(e.Error); msg != "" {
			return msg
		}
	}
	return clip(strings.TrimSpace(string(data)), 300)
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// Describe implements Describer from GET /api/tags. Names are listed with and
// without a ":latest" tag, as users type either.
func (o *Ollama) Describe(ctx context.Context) (map[string]ModelInfo, error) {
	data, err := o.do(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Models []struct {
			Name    string   `json:"name"`
			Size    int64    `json:"size"`
			Digest  string   `json:"digest"`
			Caps    []string `json:"capabilities"`
			Details struct {
				Format        string `json:"format"`
				Family        string `json:"family"`
				ParameterSize string `json:"parameter_size"`
				Quantization  string `json:"quantization_level"`
				ContextLength int    `json:"context_length"`
			} `json:"details"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("ollama: decode tags: %w", err)
	}
	out := map[string]ModelInfo{}
	for _, m := range resp.Models {
		info := ModelInfo{Digest: m.Digest, Family: m.Details.Family, ParameterSize: m.Details.ParameterSize,
			Quantization: m.Details.Quantization, Format: m.Details.Format, SizeBytes: m.Size,
			ContextLength: m.Details.ContextLength, Capabilities: m.Caps}
		out[m.Name] = info
		if base, ok := strings.CutSuffix(m.Name, ":latest"); ok {
			out[base] = info
		}
	}
	return out, nil
}
