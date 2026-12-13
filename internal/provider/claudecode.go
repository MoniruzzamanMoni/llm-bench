package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ClaudeCode runs the user's own installed Claude Code CLI in print mode
// (`claude -p`) and reads its JSON result. It uses whatever login that CLI
// has; llm-bench never sees or stores it. It is meant for writing and
// judging benches on the user's own machine, not as a model to benchmark:
// Claude Code adds its own instructions and tools to every call.
//
// Anthropic does not allow third-party products to offer claude.ai login
// unless approved, so the app keeps this provider behind an opt-in setting
// and documents the API key route (Anthropic) instead.
type ClaudeCode struct {
	Bin string // path to the claude executable; "" = look it up on PATH
	// run is replaceable in tests.
	run func(ctx context.Context, dir string, args []string, stdin string) ([]byte, []byte, error)
}

// ClaudeCodeModels are the model aliases the CLI accepts.
var ClaudeCodeModels = []Model{
	{ID: "sonnet", Name: "Claude Sonnet (latest)", Reasoning: "none"},
	{ID: "opus", Name: "Claude Opus (latest)", Reasoning: "none"},
	{ID: "haiku", Name: "Claude Haiku (latest)", Reasoning: "none"},
}

// FindClaudeCode returns the path of the claude executable, or "" when it is
// not installed.
func FindClaudeCode() string {
	if p, err := exec.LookPath("claude"); err == nil {
		return p
	}
	return ""
}

// NewClaudeCode returns the provider; it fails when claude is not installed.
func NewClaudeCode(bin string) (*ClaudeCode, error) {
	if bin == "" {
		bin = FindClaudeCode()
	}
	if bin == "" {
		return nil, errors.New("Claude Code is not installed on this machine (no `claude` command on PATH)")
	}
	return &ClaudeCode{Bin: bin}, nil
}

// Name implements Provider.
func (c *ClaudeCode) Name() string { return "claude-code" }

// Models implements Provider.
func (c *ClaudeCode) Models(context.Context) ([]Model, error) { return ClaudeCodeModels, nil }

type claudeCodeResult struct {
	Type       string `json:"type"`
	Subtype    string `json:"subtype"`
	IsError    bool   `json:"is_error"`
	Result     string `json:"result"`
	DurationMS int    `json:"duration_ms"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

// Chat implements Provider. The conversation is sent as one prompt on stdin;
// system messages replace Claude Code's own system prompt.
func (c *ClaudeCode) Chat(ctx context.Context, req Request) (*Response, error) {
	if req.Think != nil && *req.Think {
		return nil, ErrThinkingUnsupported
	}
	var system []string
	var turns []string
	for _, m := range req.Messages {
		switch m.Role {
		case "system":
			system = append(system, m.Content)
		case "assistant":
			turns = append(turns, "Assistant: "+m.Content)
		default:
			turns = append(turns, m.Content)
		}
	}
	prompt := strings.Join(turns, "\n\n")
	if len(turns) > 1 {
		prompt = "Continue this conversation; reply to the last message only.\n\n" + prompt
	}
	args := []string{"-p", "--output-format", "json", "--permission-mode", "dontAsk"}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if len(system) > 0 {
		args = append(args, "--system-prompt", strings.Join(system, "\n\n"))
	}
	// an empty folder: no project files, settings or instructions to pick up
	dir, err := os.MkdirTemp("", "llm-bench-claude-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	actx, cancel := withTimeout(ctx, req.Timeout)
	defer cancel()
	run := c.run
	if run == nil {
		run = c.exec
	}
	start := time.Now()
	stdout, stderr, err := run(actx, dir, args, prompt)
	latency := time.Since(start)
	var out claudeCodeResult
	if jerr := json.Unmarshal(bytes.TrimSpace(stdout), &out); jerr != nil {
		if err != nil {
			return nil, fmt.Errorf("claude-code: %v: %s", err, firstLine(string(stderr)))
		}
		return nil, fmt.Errorf("claude-code: unreadable output: %s", firstLine(string(stdout)))
	}
	if out.IsError || err != nil {
		msg := out.Result
		if msg == "" {
			msg = firstLine(string(stderr))
		}
		return nil, fmt.Errorf("claude-code: %s", msg)
	}
	return &Response{Content: out.Result, DoneReason: "stop", PromptTokens: out.Usage.InputTokens,
		CompletionTokens: out.Usage.OutputTokens, Latency: latency}, nil
}

func (c *ClaudeCode) exec(ctx context.Context, dir string, args []string, stdin string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
