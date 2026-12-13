package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// AnthropicOptions configures the Claude API client.
type AnthropicOptions struct {
	BaseURL string // default https://api.anthropic.com
	APIKey  string // ANTHROPIC_API_KEY
	// MinInterval spaces requests; 0 sends them back to back.
	MinInterval time.Duration
	MaxRetries  int // default 3; negative means no retries
	Sleep       func(ctx context.Context, d time.Duration) error
}

// Anthropic talks to the Claude API (the native Messages API, not the
// OpenAI compatibility layer, which drops fields such as seed and is not
// meant for long-term use).
type Anthropic struct {
	opt  AnthropicOptions
	http *http.Client

	mu   sync.Mutex
	last time.Time
}

const anthropicVersion = "2023-06-01"

// NewAnthropic returns a Claude API client.
func NewAnthropic(opt AnthropicOptions) *Anthropic {
	if opt.BaseURL == "" {
		opt.BaseURL = "https://api.anthropic.com"
	}
	opt.BaseURL = strings.TrimRight(opt.BaseURL, "/")
	if opt.MaxRetries == 0 {
		opt.MaxRetries = 3
	}
	if opt.MaxRetries < 0 {
		opt.MaxRetries = 0
	}
	if opt.Sleep == nil {
		opt.Sleep = sleepCtx
	}
	return &Anthropic{opt: opt, http: &http.Client{}}
}

// Name implements Provider.
func (a *Anthropic) Name() string { return "anthropic" }

// HasKey reports whether an API key is configured.
func (a *Anthropic) HasKey() bool { return a.opt.APIKey != "" }

// KeyHint tells the user how to provide a missing key.
func (a *Anthropic) KeyHint() string {
	return "The Claude API needs a key from the Claude Console: set ANTHROPIC_API_KEY before starting the app, or enter one in the form. It is billed separately from Claude Pro or Max."
}

func (a *Anthropic) do(ctx context.Context, method, path string, body []byte) (*http.Response, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.opt.BaseURL+path, rd)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("x-api-key", a.opt.APIKey)
	req.Header.Set("anthropic-version", anthropicVersion)
	if body != nil {
		req.Header.Set("content-type", "application/json")
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("anthropic: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, nil, fmt.Errorf("anthropic: read response: %w", err)
	}
	return resp, data, nil
}

// Models implements Provider with GET /v1/models.
func (a *Anthropic) Models(ctx context.Context) ([]Model, error) {
	var out []Model
	after := ""
	for page := 0; page < 10; page++ {
		path := "/v1/models?limit=100"
		if after != "" {
			path += "&after_id=" + after
		}
		resp, data, err := a.do(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("anthropic: status %d: %s", resp.StatusCode, anthropicError(data))
		}
		var list struct {
			Data []struct {
				ID          string `json:"id"`
				DisplayName string `json:"display_name"`
			} `json:"data"`
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
		}
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("anthropic: decode models: %w", err)
		}
		for _, m := range list.Data {
			// thinking is left at the model's default: the switch is not offered
			out = append(out, Model{ID: m.ID, Name: m.DisplayName, Reasoning: "none"})
		}
		if !list.HasMore || list.LastID == "" {
			break
		}
		after = list.LastID
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

type anthropicResp struct {
	Content []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		Thinking string `json:"thinking"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

// Chat implements Provider with POST /v1/messages.
func (a *Anthropic) Chat(ctx context.Context, req Request) (*Response, error) {
	if req.Think != nil && *req.Think {
		return nil, ErrThinkingUnsupported
	}
	body := map[string]any{"model": req.Model}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 8192 // the API requires a cap
	}
	body["max_tokens"] = maxTokens
	var system []string
	var msgs []map[string]string
	for _, m := range req.Messages {
		if m.Role == "system" {
			system = append(system, m.Content)
			continue
		}
		msgs = append(msgs, map[string]string{"role": m.Role, "content": m.Content})
	}
	if len(system) > 0 {
		body["system"] = strings.Join(system, "\n\n")
	}
	body["messages"] = msgs
	if req.Temperature != nil {
		body["temperature"] = min(max(*req.Temperature, 0), 1)
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	backoff := 5 * time.Second
	for attempt := 0; ; attempt++ {
		if err := a.wait(ctx); err != nil {
			return nil, err
		}
		actx, cancel := withTimeout(ctx, req.Timeout)
		start := time.Now()
		resp, data, err := a.do(actx, http.MethodPost, "/v1/messages", payload)
		latency := time.Since(start)
		cancel()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusOK {
			var out anthropicResp
			if err := json.Unmarshal(data, &out); err != nil {
				return nil, fmt.Errorf("anthropic: decode response: %w", err)
			}
			r := &Response{DoneReason: anthropicStop(out.StopReason), PromptTokens: out.Usage.InputTokens,
				CompletionTokens: out.Usage.OutputTokens, Latency: latency}
			for _, c := range out.Content {
				switch c.Type {
				case "text":
					r.Content += c.Text
				case "thinking":
					r.Reasoning += c.Thinking
				}
			}
			return r, nil
		}
		code := resp.StatusCode
		se := &statusError{name: "anthropic", code: code, msg: anthropicError(data)}
		retryable := code == http.StatusTooManyRequests || code == 529 || code >= 500
		if !retryable || attempt >= a.opt.MaxRetries {
			return nil, se
		}
		d := backoff
		if ra := retryAfter(resp.Header); ra > 0 {
			d = ra
		}
		if err := a.opt.Sleep(ctx, min(d, 2*time.Minute)); err != nil {
			return nil, err
		}
		backoff *= 2
	}
}

func (a *Anthropic) wait(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if d := a.opt.MinInterval - time.Since(a.last); !a.last.IsZero() && d > 0 {
		if err := a.opt.Sleep(ctx, d); err != nil {
			return err
		}
	}
	a.last = time.Now()
	return nil
}

func anthropicStop(s string) string {
	switch s {
	case "end_turn", "stop_sequence":
		return "stop"
	case "max_tokens":
		return "length"
	}
	return s
}

func anthropicError(data []byte) string {
	var e struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	return errorText(data)
}
