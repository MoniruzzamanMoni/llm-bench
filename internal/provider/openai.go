package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Thinking switches an OpenAI-compatible server may understand.
const (
	// ThinkReasoningEffort sends reasoning_effort "none" (off) or "medium" (on).
	// Google AI Studio and Groq use it; which values a model accepts varies.
	ThinkReasoningEffort = "reasoning_effort"
	// ThinkTemplateKwargs sends chat_template_kwargs.enable_thinking (llama.cpp).
	ThinkTemplateKwargs = "chat_template_kwargs"
	// ThinkNone means the server has no switch: "off" is only accepted when the
	// model does not reason anyway, and "on" cannot be forced.
	ThinkNone = "none"
)

// Preset describes an OpenAI-compatible service.
type Preset struct {
	Name        string  `json:"name"`  // stored with results, e.g. "groq"
	Label       string  `json:"label"` // shown in the app
	BaseURL     string  `json:"base_url"`
	KeyEnv      string  `json:"key_env,omitempty"` // environment variable holding the key
	NeedsKey    bool    `json:"needs_key"`
	Local       bool    `json:"local"`
	Thinking    string  `json:"thinking"`
	Interval    float64 `json:"interval_seconds"` // default spacing between requests
	ModelsURL   string  `json:"-"`                // when the model list lives elsewhere
	KeysURL     string  `json:"keys_url,omitempty"`
	Note        string  `json:"note,omitempty"`
	URLEditable bool    `json:"url_editable"`
	NoSeed      bool    `json:"no_seed,omitempty"` // the server rejects a "seed" field
}

// Presets lists the built-in OpenAI-compatible services. Free-tier limits
// change often; the intervals are conservative defaults, adjustable per run.
var Presets = []Preset{
	{Name: "lmstudio", Label: "LM Studio (local)", BaseURL: "http://localhost:1234/v1", Local: true, Thinking: ThinkNone,
		URLEditable: true, Note: "Start the server in LM Studio (Developer tab). It can run MLX models on Apple silicon."},
	{Name: "llamacpp", Label: "llama.cpp server (local)", BaseURL: "http://localhost:8080/v1", Local: true, Thinking: ThinkTemplateKwargs,
		URLEditable: true, Note: "Run llama-server with --jinja so the thinking switch works on models that support it."},
	{Name: "groq", Label: "Groq", BaseURL: "https://api.groq.com/openai/v1", KeyEnv: "GROQ_API_KEY", NeedsKey: true,
		Thinking: ThinkReasoningEffort, Interval: 2.1, KeysURL: "https://console.groq.com/keys",
		Note: "Free plan: about 30 requests a minute; daily limits per model are in the console."},
	{Name: "google", Label: "Google AI Studio (Gemini, Gemma)", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai",
		KeyEnv: "GEMINI_API_KEY", NeedsKey: true, Thinking: ThinkReasoningEffort, Interval: 6.5, KeysURL: "https://aistudio.google.com/apikey", NoSeed: true,
		Note: "Free tier: roughly 5–15 requests a minute depending on the model; limits are shown in AI Studio."},
	{Name: "cerebras", Label: "Cerebras", BaseURL: "https://api.cerebras.ai/v1", KeyEnv: "CEREBRAS_API_KEY", NeedsKey: true,
		Thinking: ThinkReasoningEffort, Interval: 2.1, KeysURL: "https://cloud.cerebras.ai"},
	{Name: "mistral", Label: "Mistral", BaseURL: "https://api.mistral.ai/v1", KeyEnv: "MISTRAL_API_KEY", NeedsKey: true,
		Thinking: ThinkNone, Interval: 1.2, KeysURL: "https://console.mistral.ai/api-keys",
		Note: "Free Experiment plan; Mistral may use requests to train its models."},
	{Name: "github", Label: "GitHub Models", BaseURL: "https://models.github.ai/inference", KeyEnv: "GITHUB_TOKEN", NeedsKey: true,
		Thinking: ThinkNone, Interval: 4.1, ModelsURL: "https://models.github.ai/catalog/models",
		KeysURL: "https://github.com/settings/personal-access-tokens", Note: "Needs a token with the models:read permission; about 15 requests a minute."},
	{Name: "custom", Label: "Other OpenAI-compatible server", BaseURL: "", KeyEnv: "OPENAI_COMPAT_API_KEY", Thinking: ThinkNone,
		URLEditable: true, Note: "Any server with /v1/chat/completions, e.g. Cloudflare Workers AI: https://api.cloudflare.com/client/v4/accounts/<account-id>/ai/v1"},
}

// LookupPreset returns the preset with that name.
func LookupPreset(name string) (Preset, bool) {
	for _, p := range Presets {
		if p.Name == name {
			return p, true
		}
	}
	return Preset{}, false
}

// EnvBaseURL is the environment variable that overrides a preset's base URL,
// e.g. LMSTUDIO_BASE_URL.
func (p Preset) EnvBaseURL() string { return strings.ToUpper(p.Name) + "_BASE_URL" }

// OpenAIOptions configures an OpenAI-compatible client.
type OpenAIOptions struct {
	Preset      Preset
	BaseURL     string // overrides the preset's
	APIKey      string
	MinInterval time.Duration // 0 = the preset's interval
	MaxRetries  int           // 0 = 3; negative = none
	Sleep       func(ctx context.Context, d time.Duration) error
}

// OpenAI is a client for any OpenAI-compatible chat API.
type OpenAI struct {
	preset Preset
	cc     *chatClient
}

// NewOpenAI returns a client for an OpenAI-compatible service.
func NewOpenAI(opt OpenAIOptions) (*OpenAI, error) {
	p := opt.Preset
	base := opt.BaseURL
	if base == "" {
		base = os.Getenv(p.EnvBaseURL())
	}
	if base == "" {
		base = p.BaseURL
	}
	if base == "" {
		return nil, fmt.Errorf("%s: a base URL is required", p.Label)
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return nil, fmt.Errorf("%s: base URL must start with http:// or https://", p.Label)
	}
	interval := opt.MinInterval
	if interval == 0 {
		interval = time.Duration(p.Interval * float64(time.Second))
	}
	return &OpenAI{preset: p, cc: newChatClient(p.Name, base, opt.APIKey, interval, opt.MaxRetries, opt.Sleep)}, nil
}

// Name implements Provider.
func (o *OpenAI) Name() string { return o.preset.Name }

// BaseURL is the server address in use (stored with runs so they can be resumed).
func (o *OpenAI) BaseURL() string { return o.cc.baseURL }

// HasKey reports whether the client can authenticate (local servers need no key).
func (o *OpenAI) HasKey() bool { return !o.preset.NeedsKey || o.cc.apiKey != "" }

// KeyHint tells the user how to provide a missing key.
func (o *OpenAI) KeyHint() string {
	return fmt.Sprintf("%s needs an API key: set %s before starting the app, or enter one in the form", o.preset.Label, o.preset.KeyEnv)
}

// nonChat filters model IDs that cannot answer chat prompts.
var nonChat = regexp.MustCompile(`(?i)(whisper|tts|embed|guard|moderation|imagen|veo|-aqa|native-audio|transcribe|rerank|orpheus|image-generation|live-)`)

// Models implements Provider with GET {base}/models (or the preset's catalog URL).
func (o *OpenAI) Models(ctx context.Context) ([]Model, error) {
	url := "/models"
	if o.preset.ModelsURL != "" {
		url = o.preset.ModelsURL
	}
	data, err := o.cc.get(ctx, url)
	if err != nil {
		return nil, err
	}
	type entry struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		DisplayName   string `json:"display_name"`
		ContextLength int    `json:"context_length"`
		ContextWindow int    `json:"context_window"` // Groq
		MaxInput      int    `json:"max_input_tokens"`
	}
	var entries []entry
	var wrapped struct {
		Data []entry `json:"data"`
	}
	if json.Unmarshal(data, &wrapped) == nil && wrapped.Data != nil {
		entries = wrapped.Data
	} else if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("%s: unexpected model list format", o.preset.Name)
	}
	out := make([]Model, 0, len(entries))
	seen := map[string]bool{}
	for _, e := range entries {
		id := strings.TrimPrefix(e.ID, "models/") // Google lists "models/gemini-…"
		if id == "" || seen[id] || nonChat.MatchString(id) {
			continue
		}
		seen[id] = true
		name := e.Name
		if name == "" {
			name = e.DisplayName
		}
		out = append(out, Model{ID: id, Name: name, Reasoning: "unknown",
			ContextLength: max(e.ContextLength, e.ContextWindow, e.MaxInput)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Chat implements Provider with POST {base}/chat/completions.
//
// Thinking control is checked against what the model actually does: if "off"
// is requested and the model still reasons, ErrThinkingMandatory is returned
// rather than mislabelled results; if the server rejects the switch for "on",
// ErrThinkingUnsupported is returned.
func (o *OpenAI) Chat(ctx context.Context, req Request) (*Response, error) {
	if !o.HasKey() {
		return nil, errors.New(o.KeyHint())
	}
	body := map[string]any{"model": req.Model, "messages": req.Messages}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	if req.Seed != nil && !o.preset.NoSeed {
		body["seed"] = *req.Seed
	}
	switched := false // whether a thinking parameter was sent
	if req.Think != nil {
		switch o.preset.Thinking {
		case ThinkReasoningEffort:
			body["reasoning_effort"] = map[bool]string{true: "medium", false: "none"}[*req.Think]
			switched = true
		case ThinkTemplateKwargs:
			body["chat_template_kwargs"] = map[string]any{"enable_thinking": *req.Think}
			switched = true
		default:
			if *req.Think {
				return nil, fmt.Errorf("%w: %s has no switch to turn thinking on (use the model default)", ErrThinkingUnsupported, o.preset.Label)
			}
		}
	}
	resp, err := o.cc.send(ctx, body, req.Timeout)
	if _, has := body["seed"]; err != nil && has && isBadRequest(err) && strings.Contains(strings.ToLower(err.Error()), "seed") {
		// Some servers reject the field outright; results stay usable without it.
		delete(body, "seed")
		resp, err = o.cc.send(ctx, body, req.Timeout)
	}
	if err != nil && switched && isBadRequest(err) && !isUnknownModel(err) {
		if *req.Think {
			return nil, fmt.Errorf("%w: %s", ErrThinkingUnsupported, shortErr(err))
		}
		// "Off" was rejected: the model may simply have no thinking. Ask again
		// without the switch and check whether it reasons anyway.
		delete(body, "reasoning_effort")
		delete(body, "chat_template_kwargs")
		resp, err = o.cc.send(ctx, body, req.Timeout)
	}
	if err != nil {
		return nil, err
	}
	if req.Think != nil && !*req.Think && reasoned(resp) {
		return nil, fmt.Errorf("%w: it reasoned even with thinking off", ErrThinkingMandatory)
	}
	return resp, nil
}

func reasoned(r *Response) bool {
	return strings.TrimSpace(r.Reasoning) != "" || r.ReasoningTokens > 0 || strings.Contains(r.Content, "<think>")
}

func isUnknownModel(err error) bool {
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "model") && (strings.Contains(m, "not found") || strings.Contains(m, "does not exist") || strings.Contains(m, "decommissioned"))
}

func shortErr(err error) string {
	var se *statusError
	if errors.As(err, &se) {
		return clip(se.msg, 160)
	}
	return clip(err.Error(), 160)
}
