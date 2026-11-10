package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OpenRouterOptions configures the OpenRouter client.
type OpenRouterOptions struct {
	BaseURL string // default https://openrouter.ai/api/v1
	APIKey  string
	// MinInterval spaces requests to stay under the free tier's 20 requests/minute.
	MinInterval time.Duration // default 3.2s
	// MaxRetries for 429/5xx responses (daily-limit 429s are never retried).
	// Each retry is another request, which may count against the daily limit.
	MaxRetries int // default 3; negative means no retries
	// Sleep is replaceable in tests.
	Sleep func(ctx context.Context, d time.Duration) error
}

// OpenRouter talks to the OpenRouter chat completions API.
type OpenRouter struct {
	opt OpenRouterOptions
	cc  *chatClient

	modelsMu  sync.Mutex
	models    map[string]Model
	modelsAt  time.Time
	modelList []Model
}

// NewOpenRouter returns an OpenRouter client.
func NewOpenRouter(opt OpenRouterOptions) *OpenRouter {
	if opt.BaseURL == "" {
		opt.BaseURL = "https://openrouter.ai/api/v1"
	}
	opt.BaseURL = strings.TrimRight(opt.BaseURL, "/")
	if opt.MinInterval == 0 {
		opt.MinInterval = 3200 * time.Millisecond
	}
	cc := newChatClient("openrouter", opt.BaseURL, opt.APIKey, opt.MinInterval, opt.MaxRetries, opt.Sleep)
	cc.headers["X-Title"] = "llm-bench"
	return &OpenRouter{opt: opt, cc: cc}
}

// Name implements Provider.
func (o *OpenRouter) Name() string { return "openrouter" }

// HasKey reports whether an API key is configured.
func (o *OpenRouter) HasKey() bool { return o.opt.APIKey != "" }

// KeyHint tells the user how to provide a missing key.
func (o *OpenRouter) KeyHint() string {
	return "OpenRouter needs an API key: set OPENROUTER_API_KEY before starting the app, or enter one in the form"
}

type orModel struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	ContextLength int      `json:"context_length"`
	Supported     []string `json:"supported_parameters"`
	Pricing       struct {
		Prompt     string `json:"prompt"`
		Completion string `json:"completion"`
	} `json:"pricing"`
	Reasoning *struct {
		Mandatory bool `json:"mandatory"`
	} `json:"reasoning"`
}

// Models implements Provider using GET /models (cached for ten minutes).
func (o *OpenRouter) Models(ctx context.Context) ([]Model, error) {
	o.modelsMu.Lock()
	defer o.modelsMu.Unlock()
	if o.modelList != nil && time.Since(o.modelsAt) < 10*time.Minute {
		return o.modelList, nil
	}
	data, err := o.cc.get(ctx, "/models")
	if err != nil {
		return nil, err
	}
	var list struct {
		Data []orModel `json:"data"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("openrouter: decode models: %w", err)
	}
	out := make([]Model, 0, len(list.Data))
	byID := map[string]Model{}
	for _, m := range list.Data {
		mm := Model{ID: m.ID, Name: m.Name, ContextLength: m.ContextLength,
			Free: isZeroPrice(m.Pricing.Prompt) && isZeroPrice(m.Pricing.Completion), Reasoning: "none"}
		switch {
		case m.Reasoning != nil && m.Reasoning.Mandatory:
			mm.Reasoning = "mandatory"
		case m.Reasoning != nil || contains(m.Supported, "reasoning"):
			mm.Reasoning = "optional"
		}
		out = append(out, mm)
		byID[m.ID] = mm
	}
	o.modelList, o.models, o.modelsAt = out, byID, time.Now()
	return out, nil
}

func isZeroPrice(s string) bool {
	f, err := strconv.ParseFloat(s, 64)
	return err == nil && f == 0
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// reasoningOf returns "none", "optional", "mandatory" or "unknown" for a model.
func (o *OpenRouter) reasoningOf(ctx context.Context, id string) string {
	if _, err := o.Models(ctx); err != nil {
		return "unknown"
	}
	o.modelsMu.Lock()
	defer o.modelsMu.Unlock()
	if m, ok := o.models[id]; ok {
		return m.Reasoning
	}
	return "unknown"
}

// Chat implements Provider with POST /chat/completions.
func (o *OpenRouter) Chat(ctx context.Context, req Request) (*Response, error) {
	if o.opt.APIKey == "" {
		return nil, errors.New("openrouter: no API key (set OPENROUTER_API_KEY or enter one in the app)")
	}
	body := map[string]any{"model": req.Model, "messages": req.Messages}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	if req.Seed != nil {
		body["seed"] = *req.Seed
	}
	if req.Think != nil {
		mode := o.reasoningOf(ctx, req.Model)
		switch {
		case *req.Think && mode == "none":
			return nil, ErrThinkingUnsupported
		case *req.Think:
			body["reasoning"] = map[string]any{"enabled": true}
		case mode == "mandatory":
			return nil, ErrThinkingMandatory
		case mode == "optional" || mode == "unknown":
			body["reasoning"] = map[string]any{"effort": "none"}
		}
	}
	resp, err := o.cc.send(ctx, body, req.Timeout)
	// Some providers reject effort "none"; fall back to the older on/off switch once.
	if err != nil && req.Think != nil && !*req.Think && isBadRequest(err) {
		body["reasoning"] = map[string]any{"enabled": false}
		resp, err = o.cc.send(ctx, body, req.Timeout)
	}
	return resp, err
}
