package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// chatClient is the HTTP side shared by every OpenAI-style API (OpenRouter,
// Groq, Google AI Studio, LM Studio, llama.cpp …): POST {base}/chat/completions
// with request spacing, retries with backoff, and readable errors.
type chatClient struct {
	name        string // shown in errors, e.g. "groq"
	baseURL     string
	apiKey      string
	headers     map[string]string
	minInterval time.Duration
	maxRetries  int
	sleep       func(ctx context.Context, d time.Duration) error
	http        *http.Client

	mu   sync.Mutex
	last time.Time // when the previous request started
}

func newChatClient(name, baseURL, apiKey string, minInterval time.Duration, maxRetries int,
	sleep func(context.Context, time.Duration) error) *chatClient {
	if maxRetries == 0 {
		maxRetries = 3
	}
	if maxRetries < 0 {
		maxRetries = 0
	}
	if sleep == nil {
		sleep = sleepCtx
	}
	return &chatClient{name: name, baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey,
		minInterval: minInterval, maxRetries: maxRetries, sleep: sleep, http: &http.Client{}, headers: map[string]string{}}
}

type statusError struct {
	name     string
	code     int
	msg      string
	upstream bool // the model's host returned the error, not the gateway itself
}

func (e *statusError) Error() string { return fmt.Sprintf("%s: status %d: %s", e.name, e.code, e.msg) }

func isBadRequest(err error) bool {
	var se *statusError
	return errors.As(err, &se) && (se.code == http.StatusBadRequest || se.code == http.StatusUnprocessableEntity)
}

func (c *chatClient) setHeaders(req *http.Request) {
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
}

// get fetches {base}{path} (or an absolute URL) and returns the body of a 200.
func (c *chatClient) get(ctx context.Context, pathOrURL string) ([]byte, error) {
	url := pathOrURL
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		url = c.baseURL + pathOrURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	c.setHeaders(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.name, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 50<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %d: %s", c.name, resp.StatusCode, errorText(data))
	}
	return data, nil
}

// send performs one logical chat request: it waits for the rate limiter and
// retries rate-limit and server errors with backoff. A model that is busy at
// its host gets longer waits (15s, 30s, 60s …) than a short server hiccup.
func (c *chatClient) send(ctx context.Context, body map[string]any, timeout time.Duration) (*Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	backoff := 5 * time.Second
	for attempt := 0; ; attempt++ {
		if err := c.wait(ctx); err != nil {
			return nil, err
		}
		resp, retryAfter, err := c.attempt(ctx, payload, timeout)
		if err == nil {
			return resp, nil
		}
		var se *statusError
		retryable := errors.As(err, &se) && (se.code == http.StatusTooManyRequests || se.code >= 500 || se.code == http.StatusRequestTimeout)
		busy := se != nil && se.code == http.StatusTooManyRequests && se.upstream
		if errors.Is(err, ErrDailyLimit) || !retryable || attempt >= c.maxRetries {
			if busy {
				return nil, fmt.Errorf("%w: %s", ErrUpstreamBusy, se.msg)
			}
			return nil, err
		}
		d := backoff
		if busy {
			d = max(backoff, 15*time.Second)
		}
		if retryAfter > 0 {
			d = retryAfter
		}
		d = min(d, 2*time.Minute)
		if err := c.sleep(ctx, d); err != nil {
			return nil, err
		}
		if busy {
			backoff = min(max(backoff, 15*time.Second)*2, time.Minute)
		} else {
			backoff *= 2
		}
	}
}

func (c *chatClient) wait(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d := c.minInterval - time.Since(c.last); !c.last.IsZero() && d > 0 {
		if err := c.sleep(ctx, d); err != nil {
			return err
		}
	}
	c.last = time.Now()
	return nil
}

type chatResp struct {
	Choices []struct {
		Message struct {
			Content          *string `json:"content"`
			Reasoning        *string `json:"reasoning"`         // OpenRouter, Groq (parsed)
			ReasoningContent *string `json:"reasoning_content"` // llama.cpp, LM Studio, DeepSeek-style
		} `json:"message"`
		FinishReason string          `json:"finish_reason"`
		Error        json.RawMessage `json:"error"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int     `json:"prompt_tokens"`
		CompletionTokens int     `json:"completion_tokens"`
		CompletionTime   float64 `json:"completion_time"` // Groq: seconds spent generating
		Details          struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
	TimeInfo struct {
		CompletionTime float64 `json:"completion_time"` // Cerebras
	} `json:"time_info"`
	Error json.RawMessage `json:"error"`
}

func (c *chatClient) attempt(ctx context.Context, payload []byte, timeout time.Duration) (*Response, time.Duration, error) {
	actx, cancel := withTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(actx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	c.setHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", c.name, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	latency := time.Since(start)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: read response: %w", c.name, err)
	}
	if resp.StatusCode != http.StatusOK {
		msg := errorText(data)
		upstream := isUpstream(data)
		if resp.StatusCode == http.StatusTooManyRequests && !upstream && isDailyLimit(msg, resp.Header) {
			return nil, 0, fmt.Errorf("%w: %s", ErrDailyLimit, msg)
		}
		if resp.StatusCode == http.StatusPaymentRequired && c.name == "openrouter" {
			msg += " (OpenRouter needs a non-negative credit balance, even for free models)"
		}
		return nil, retryAfter(resp.Header), &statusError{name: c.name, code: resp.StatusCode, msg: msg, upstream: upstream}
	}
	var out chatResp
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, 0, fmt.Errorf("%s: decode response: %w", c.name, err)
	}
	if len(out.Error) > 0 && string(out.Error) != "null" {
		code, msg := embeddedError(out.Error)
		if code == 0 {
			code = http.StatusBadGateway
		}
		return nil, 0, &statusError{name: c.name, code: code, msg: msg, upstream: true}
	}
	if len(out.Choices) == 0 {
		return nil, 0, &statusError{name: c.name, code: http.StatusBadGateway, msg: "response has no choices", upstream: true}
	}
	ch := out.Choices[0]
	if len(ch.Error) > 0 && string(ch.Error) != "null" {
		code, msg := embeddedError(ch.Error)
		if code == 0 {
			code = http.StatusBadGateway
		}
		return nil, 0, &statusError{name: c.name, code: code, msg: msg, upstream: true}
	}
	r := &Response{
		DoneReason:       ch.FinishReason,
		PromptTokens:     out.Usage.PromptTokens,
		CompletionTokens: out.Usage.CompletionTokens,
		ReasoningTokens:  out.Usage.Details.ReasoningTokens,
		Latency:          latency,
	}
	// Generation time, when the host reports it, gives a true tokens/s.
	if t := max(out.Usage.CompletionTime, out.TimeInfo.CompletionTime); t > 0 {
		r.EvalDuration = time.Duration(t * float64(time.Second))
	}
	if ch.Message.Content != nil {
		r.Content = *ch.Message.Content
	}
	switch {
	case ch.Message.Reasoning != nil:
		r.Reasoning = *ch.Message.Reasoning
	case ch.Message.ReasoningContent != nil:
		r.Reasoning = *ch.Message.ReasoningContent
	}
	return r, 0, nil
}

// embeddedError reads {"code", "message", "metadata"}. For provider errors
// OpenRouter's message is only "Provider returned error"; the useful part is
// metadata.raw (e.g. "… is temporarily rate-limited upstream …") and
// metadata.provider_name, so both are added to the message.
func embeddedError(raw json.RawMessage) (int, string) {
	var e struct {
		Code     any    `json:"code"`
		Message  string `json:"message"`
		Metadata struct {
			ProviderName string          `json:"provider_name"`
			Raw          json.RawMessage `json:"raw"`
		} `json:"metadata"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return 0, clip(string(raw), 300)
	}
	code := 0
	switch c := e.Code.(type) {
	case float64:
		code = int(c)
	case string:
		code, _ = strconv.Atoi(c)
	}
	msg := e.Message
	if e.Metadata.ProviderName != "" {
		msg += " (provider: " + e.Metadata.ProviderName + ")"
	}
	if detail := rawDetail(e.Metadata.Raw); detail != "" && !strings.Contains(msg, detail) {
		if msg != "" {
			msg += ": "
		}
		msg += detail
	}
	return code, msg
}

// rawDetail turns metadata.raw (a string, or a provider's JSON error) into text.
func rawDetail(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		// Some providers put a JSON document in the string.
		if inner := strings.TrimSpace(s); strings.HasPrefix(inner, "{") {
			if _, m := embeddedError(json.RawMessage(inner)); m != "" {
				return clip(m, 300)
			}
			var wrapped struct {
				Error json.RawMessage `json:"error"`
			}
			if json.Unmarshal([]byte(inner), &wrapped) == nil && len(wrapped.Error) > 0 {
				if _, m := embeddedError(wrapped.Error); m != "" {
					return clip(m, 300)
				}
			}
		}
		return clip(strings.TrimSpace(s), 300)
	}
	if _, m := embeddedError(raw); m != "" {
		return clip(m, 300)
	}
	return clip(string(raw), 300)
}

// isUpstream reports whether an error body came from the model's host rather
// than from the gateway's own limits (OpenRouter reports these with metadata).
func isUpstream(data []byte) bool {
	var e struct {
		Error struct {
			Message  string `json:"message"`
			Metadata struct {
				ProviderName string          `json:"provider_name"`
				Raw          json.RawMessage `json:"raw"`
			} `json:"metadata"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &e) != nil {
		return false
	}
	m := e.Error.Message
	return e.Error.Metadata.ProviderName != "" || len(e.Error.Metadata.Raw) > 0 ||
		strings.Contains(m, "Provider returned error") || strings.Contains(m, "rate-limited upstream")
}

// isDailyLimit spots quota errors that will not clear for hours: OpenRouter's
// "free-models-per-day", Groq's "requests per day (RPD)", Google's
// "…PerDay…" quota IDs, or a reset more than ten minutes away.
func isDailyLimit(msg string, h http.Header) bool {
	m := strings.ToLower(msg)
	for _, s := range []string{"per-day", "per day", "perday", "daily"} {
		if strings.Contains(m, s) {
			return true
		}
	}
	if ms, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil && ms > 1e12 {
		return time.Until(time.UnixMilli(ms)) > 10*time.Minute
	}
	return false
}

func retryAfter(h http.Header) time.Duration {
	if s, err := strconv.ParseFloat(h.Get("Retry-After"), 64); err == nil && s > 0 {
		return time.Duration(s * float64(time.Second))
	}
	if ms, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil && ms > 1e12 {
		if d := time.Until(time.UnixMilli(ms)); d > 0 {
			return d + 500*time.Millisecond
		}
	}
	return 0
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
