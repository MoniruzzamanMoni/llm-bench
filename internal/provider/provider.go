// Package provider talks to model servers: a local Ollama or OpenRouter.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Message is one chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Request is a provider-independent, non-streaming chat request.
type Request struct {
	Model       string
	Messages    []Message
	Think       *bool // nil = model default; true/false = force reasoning on/off
	MaxTokens   int   // 0 = no cap; includes reasoning tokens
	Temperature *float64
	Seed        *int
	// Timeout bounds each attempt (rate-limit waits and retries are not counted).
	Timeout time.Duration
	// ReplySchema forces the reply into a JSON schema. Only Ollama uses it.
	ReplySchema json.RawMessage
}

// Response is a provider-independent chat response.
type Response struct {
	Content          string
	Reasoning        string
	DoneReason       string // "stop", "length", ...
	PromptTokens     int
	CompletionTokens int // includes reasoning tokens
	ReasoningTokens  int // when the provider reports it separately
	LoadDuration     time.Duration
	EvalDuration     time.Duration // 0 when the provider does not report generation time
	Latency          time.Duration // duration of the successful attempt only
}

// Model describes a model a provider can serve.
type Model struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Free          bool   `json:"free"`
	Reasoning     string `json:"reasoning"` // "none", "optional", "mandatory" or "unknown"
	ContextLength int    `json:"context_length,omitempty"`
	Size          int64  `json:"size,omitempty"`  // bytes on disk (Ollama)
	Cloud         bool   `json:"cloud,omitempty"` // an Ollama model that runs on a server
}

// Provider is implemented by every backend.
type Provider interface {
	Name() string
	Chat(ctx context.Context, req Request) (*Response, error)
	Models(ctx context.Context) ([]Model, error)
}

// Preparer is implemented by providers that need a step before a model is
// tested (Ollama unloads everything so each model starts cold).
type Preparer interface {
	Prepare(ctx context.Context, model string) error
}

var (
	// ErrThinkingUnsupported means reasoning was requested from a model without it.
	ErrThinkingUnsupported = errors.New("model has no thinking mode")
	// ErrThinkingMandatory means reasoning cannot be switched off for this model.
	ErrThinkingMandatory = errors.New("model cannot switch thinking off")
	// ErrDailyLimit means the provider's daily quota is used up; retrying is pointless.
	ErrDailyLimit = errors.New("daily request limit reached")
	// ErrUpstreamBusy means the model's host kept rate-limiting after all retries
	// (common for popular free OpenRouter models). Trying again later usually works.
	ErrUpstreamBusy = errors.New("model is rate-limited by its provider")
)

// ModelInfo says exactly which build of a model answered, so results can be
// reproduced: "gemma4:e4b" changes when it is pulled again.
type ModelInfo struct {
	Digest        string   `json:"digest,omitempty"`
	Family        string   `json:"family,omitempty"`
	ParameterSize string   `json:"parameter_size,omitempty"`
	Quantization  string   `json:"quantization,omitempty"`
	Format        string   `json:"format,omitempty"`
	SizeBytes     int64    `json:"size_bytes,omitempty"`
	ContextLength int      `json:"context_length,omitempty"`
	Capabilities  []string `json:"capabilities,omitempty"`
}

// Describer is implemented by providers that can describe the models they
// serve (local servers); the map is keyed by model name.
type Describer interface {
	Describe(ctx context.Context) (map[string]ModelInfo, error)
}
