package bench

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"llm-bench/internal/provider"
)

// Thinking modes and prompt variants.
const (
	ModeOff     = "off"
	ModeOn      = "on"
	ModeDefault = "default"

	VariantPlain   = "plain"
	VariantExample = "example"
)

// Settings describes what a run covers. It is stored with the results.
type Settings struct {
	// Profiles are the task sets the run covers, by API name; empty means the
	// default profile only.
	Profiles  []string `json:"profiles,omitempty"`
	Models    []string `json:"models"`
	Levels    []int    `json:"levels"`
	Modes     []string `json:"modes"`
	Variants  []string `json:"variants"`
	Runs      int      `json:"runs"`
	MaxTokens int      `json:"max_tokens"`
	// ThinkMaxTokens caps thinking-mode requests (on and default), where the
	// reasoning counts against the cap; 0 in runs made before it existed.
	ThinkMaxTokens int     `json:"think_max_tokens,omitempty"`
	Temperature    float64 `json:"temperature"`
	Seed           int     `json:"seed"`
	TimeoutSeconds int     `json:"timeout_seconds"`
}

// Validate fills defaults and rejects unknown values.
func (s *Settings) Validate() error {
	if len(s.Models) == 0 {
		return errors.New("choose at least one model")
	}
	if len(s.Levels) == 0 {
		return errors.New("choose at least one level")
	}
	for _, l := range s.Levels {
		if l < 1 || l > MaxLevel {
			return fmt.Errorf("level %d is out of range 1-%d", l, MaxLevel)
		}
	}
	if len(s.Modes) == 0 {
		s.Modes = []string{ModeOff}
	}
	for _, m := range s.Modes {
		if m != ModeOff && m != ModeOn && m != ModeDefault {
			return fmt.Errorf("unknown thinking mode %q (use off, on, default)", m)
		}
	}
	if len(s.Variants) == 0 {
		s.Variants = []string{VariantPlain}
	}
	for _, v := range s.Variants {
		if v != VariantPlain && v != VariantExample {
			return fmt.Errorf("unknown prompt variant %q (use plain, example)", v)
		}
	}
	if s.Runs < 1 {
		s.Runs = 1
	}
	if s.Runs > 20 {
		return errors.New("at most 20 runs per task")
	}
	if s.MaxTokens <= 0 {
		s.MaxTokens = 2048
	}
	if s.ThinkMaxTokens <= 0 {
		s.ThinkMaxTokens = DefaultThinkMaxTokens
	}
	if s.TimeoutSeconds <= 0 {
		s.TimeoutSeconds = 300
	}
	if s.Temperature < 0 || s.Temperature > 2 {
		return errors.New("temperature must be between 0 and 2")
	}
	return nil
}

// DefaultThinkMaxTokens leaves room for reasoning: at 2048 small thinking
// models often spend the whole cap thinking and return no answer.
const DefaultThinkMaxTokens = 8000

// TokenCap is the generation cap for a request in the given thinking mode.
func (s Settings) TokenCap(mode string) int {
	if mode != ModeOff && s.ThinkMaxTokens > 0 {
		return s.ThinkMaxTokens
	}
	return s.MaxTokens
}

// Requests is the number of model calls the run will make at most.
func (s Settings) Requests(tasks int) int {
	return len(s.Models) * len(s.Modes) * len(s.Variants) * tasks * max(s.Runs, 1)
}

// Result is the outcome of one request.
type Result struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Mode     string `json:"mode"`
	Variant  string `json:"variant"`
	Profile  string `json:"profile,omitempty"` // "" = default profile
	Level    int    `json:"level"`
	Category string `json:"category"`
	TaskID   string `json:"task_id"`
	Run      int    `json:"run"`
	Response string `json:"response"`
	Pass     bool   `json:"pass"`
	// LenientPass is the score after forgiving format slips (see
	// EvaluateLenient); nil in runs made before it existed.
	LenientPass      *bool   `json:"lenient_pass,omitempty"`
	Reason           string  `json:"reason,omitempty"`
	Error            string  `json:"error,omitempty"`
	Skipped          bool    `json:"skipped,omitempty"`
	DoneReason       string  `json:"done_reason,omitempty"`
	Seconds          float64 `json:"seconds"`
	LoadSeconds      float64 `json:"load_seconds,omitempty"`
	EvalSeconds      float64 `json:"eval_seconds,omitempty"`
	PromptTokens     int     `json:"prompt_tokens,omitempty"`
	CompletionTokens int     `json:"completion_tokens"`
	ReasoningTokens  int     `json:"reasoning_tokens,omitempty"`
	ReasoningChars   int     `json:"reasoning_chars,omitempty"`
	TokensPerSecond  float64 `json:"tokens_per_second"`
	// TPSSource is "eval" (the server's own generation time) or "wall"
	// (end-to-end time, used when the server reports none or an impossible one).
	TPSSource string `json:"tps_source,omitempty"`
}

// Status reports progress after each result. Index is the job's position in
// the list given to RunJobs.
type Status struct {
	Done, Total, Index int
	Result             Result
}

// Job is one request: a task for one model, thinking mode, prompt and repetition.
type Job struct {
	Task    Task
	Model   string
	Mode    string
	Variant string
	Run     int
}

func jobKey(model, mode, variant, profile, taskID string, run int) string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s\x00%d", model, mode, variant, NormProfile(profile), taskID, run)
}

// Jobs lists every request of a run, in the order they are made: model by
// model (so each model is loaded once), then thinking mode, prompt, task, run.
func Jobs(s Settings, tasks []Task) []Job {
	var out []Job
	for _, m := range s.Models {
		for _, mode := range s.Modes {
			for _, variant := range s.Variants {
				for _, t := range tasks {
					for run := 1; run <= max(s.Runs, 1); run++ {
						out = append(out, Job{Task: t, Model: m, Mode: mode, Variant: variant, Run: run})
					}
				}
			}
		}
	}
	return out
}

// busyLimit is how many requests in a row may fail because the model is
// rate-limited at its provider before the rest of that model is set aside.
const busyLimit = 3

// NotRunPrefix starts the error of a request that was never sent because its
// model stayed rate-limited. Resuming the run sends it.
const NotRunPrefix = "not run: "

// Run executes every job of the settings. See RunJobs.
func Run(ctx context.Context, p provider.Provider, s Settings, tasks []Task, emit func(Status)) error {
	return RunJobs(ctx, p, s, Jobs(s, tasks), emit)
}

// RunJobs makes the requests in order and calls emit after each one.
//
//   - A model that rejects a thinking mode has the rest of that mode skipped.
//   - A model that stays rate-limited at its provider for busyLimit requests in
//     a row has its remaining requests recorded as "not run" (resumable), so a
//     busy free model does not use up the daily quota.
//   - The provider's daily limit stops the run; the error is returned and the
//     unsent requests stay pending for a later resume.
//   - Cancelling ctx stops the run.
func RunJobs(ctx context.Context, p provider.Provider, s Settings, jobs []Job, emit func(Status)) error {
	skip := map[string]string{} // model|mode -> reason
	busy := map[string]int{}    // model -> upstream rate limits in a row
	prepared := ""
	for i, j := range jobs {
		if err := ctx.Err(); err != nil {
			return err
		}
		r := Result{Provider: p.Name(), Model: j.Model, Mode: j.Mode, Variant: j.Variant, Profile: NormProfile(j.Task.Profile),
			Level: j.Task.Level, Category: j.Task.Category, TaskID: j.Task.ID, Run: j.Run}
		send := func() {
			if emit != nil {
				emit(Status{Done: i + 1, Total: len(jobs), Index: i, Result: r})
			}
		}
		if reason := skip[j.Model+"|"+j.Mode]; reason != "" {
			r.Skipped, r.Error = true, reason
			send()
			continue
		}
		if j.Variant == VariantExample && j.Task.Example == nil {
			// nothing to send (a task may be saved without an example): skipped, so
			// resuming the run doesn't send it again and fail the same way
			r.Skipped, r.Error = true, "no worked example for the example prompt"
			send()
			continue
		}
		if busy[j.Model] >= busyLimit {
			r.Error = NotRunPrefix + j.Model + " stayed rate-limited by its provider; resume the run later"
			send()
			continue
		}
		if j.Model != prepared {
			if pr, ok := p.(provider.Preparer); ok {
				// Not fatal: if unloading fails only the cold start is lost.
				_ = pr.Prepare(ctx, j.Model)
			}
			prepared = j.Model
		}
		err := runOne(ctx, p, s, j.Task, &r)
		switch {
		case err == nil:
			busy[j.Model] = 0
		case errors.Is(err, provider.ErrThinkingUnsupported), errors.Is(err, provider.ErrThinkingMandatory):
			skip[j.Model+"|"+j.Mode] = err.Error()
			r.Skipped, r.Error = true, err.Error()
		case errors.Is(err, provider.ErrDailyLimit):
			r.Error = err.Error()
			send()
			return err
		case errors.Is(err, provider.ErrUpstreamBusy):
			busy[j.Model]++
			r.Error = err.Error()
		default:
			if ctx.Err() != nil {
				return ctx.Err() // cancelled mid-request: do not record a fake error
			}
			r.Error = err.Error()
		}
		send()
	}
	return nil
}

// PendingJob is a job a run still needs. Index is the result it replaces, or
// -1 when the request was never recorded.
type PendingJob struct {
	Job
	Index int
}

// Pending lists what resuming a run would send: requests that ended in an
// error (not skips) and, for runs made by this app, requests never recorded
// because the run was stopped. find returns the current version of a task
// (profile "" = default); the returned task must have its Profile set.
func Pending(f *RunFile, find func(profile, id string) (Task, bool)) ([]PendingJob, error) {
	lookup := func(profile, id string) (Task, error) {
		t, ok := find(NormProfile(profile), id)
		if !ok {
			return Task{}, fmt.Errorf("task %q is not in the current %q task set, so this run cannot be resumed", id, ProfileName(profile))
		}
		t.Profile = NormProfile(profile)
		t.System = f.SystemPrompts[ProfileName(profile)] // the prompt the run started with
		return t, nil
	}
	var out []PendingJob
	have := map[string]int{}
	for i, r := range f.Results {
		have[jobKey(r.Model, r.Mode, r.Variant, r.Profile, r.TaskID, max(r.Run, 1))] = i
		if r.Error == "" || r.Skipped {
			continue
		}
		t, err := lookup(r.Profile, r.TaskID)
		if err != nil {
			return nil, err
		}
		out = append(out, PendingJob{Job: Job{Task: t, Model: r.Model, Mode: r.Mode, Variant: r.Variant, Run: max(r.Run, 1)}, Index: i})
	}
	if f.Imported != "" {
		return out, nil // imported runs: only retry what failed, never invent new requests
	}
	var tasks []Task
	for _, ti := range f.Tasks {
		t, err := lookup(ti.Profile, ti.ID)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	for _, j := range Jobs(f.Settings, tasks) {
		if _, ok := have[jobKey(j.Model, j.Mode, j.Variant, j.Task.Profile, j.Task.ID, j.Run)]; !ok {
			out = append(out, PendingJob{Job: j, Index: -1})
		}
	}
	return out, nil
}

// BuildPrompt returns the single user message for a task. The example variant
// writes the worked example into the same message, before the task.
func BuildPrompt(task Task, variant string) (string, error) {
	if variant != VariantExample {
		return task.Prompt, nil
	}
	if task.Example == nil {
		return "", fmt.Errorf("task %q has no example", task.ID)
	}
	return fmt.Sprintf("Example request: %s\nExample reply: %s\n\nNow the real request:\n%s",
		task.Example.Prompt, task.Example.Answer, task.Prompt), nil
}

func runOne(ctx context.Context, p provider.Provider, s Settings, task Task, r *Result) error {
	prompt, err := BuildPrompt(task, r.Variant)
	if err != nil {
		return err
	}
	temp, seed := s.Temperature, s.Seed+r.Run-1 // a new seed per repetition
	req := provider.Request{
		Model:       r.Model,
		Messages:    messages(task.System, prompt),
		MaxTokens:   s.TokenCap(r.Mode),
		Temperature: &temp,
		Seed:        &seed,
		Timeout:     time.Duration(s.TimeoutSeconds) * time.Second,
		ReplySchema: task.ReplySchema,
	}
	yes, no := true, false
	switch r.Mode {
	case ModeOn:
		req.Think = &yes
	case ModeOff:
		req.Think = &no
	}

	start := time.Now()
	resp, err := p.Chat(ctx, req)
	r.Seconds = time.Since(start).Seconds()
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("timeout after %ds", s.TimeoutSeconds)
		}
		return err
	}
	if resp.Latency > 0 {
		r.Seconds = resp.Latency.Seconds() // excludes rate-limit waits and retries
	}
	r.LoadSeconds = resp.LoadDuration.Seconds()
	r.EvalSeconds = resp.EvalDuration.Seconds()
	r.PromptTokens, r.CompletionTokens, r.ReasoningTokens = resp.PromptTokens, resp.CompletionTokens, resp.ReasoningTokens
	r.ReasoningChars = len(resp.Reasoning)
	r.DoneReason = resp.DoneReason
	r.TokensPerSecond, r.TPSSource = tokensPerSecond(r)

	answer := strings.TrimSpace(stripThinkTags(resp.Content))
	r.Response = answer
	r.Pass, r.Reason = task.Check.Evaluate(answer)
	lenient := task.Check.EvaluateLenient(answer)
	r.LenientPass = &lenient
	if !r.Pass && (resp.DoneReason == "length") {
		r.Reason = fmt.Sprintf("hit %d-token cap (%s)", s.TokenCap(r.Mode), r.Reason)
	}
	return nil
}

// CutOff reports a wrong answer that ran into the token cap: the model was
// stopped before it could finish, so it is not counted as a fail (nor as a
// pass) and is left out of every pass rate, like a request error.
func (r Result) CutOff() bool {
	return !r.Pass && !r.Skipped && r.Error == "" && (r.DoneReason == "length" || strings.Contains(r.Reason, "-token cap"))
}

// tokensPerSecond prefers the server's own generation time. Ollama sometimes
// reports one longer than the whole request, which is impossible; then, and
// for providers that report none, it falls back to end-to-end time.
func tokensPerSecond(r *Result) (float64, string) {
	if r.CompletionTokens == 0 {
		return 0, ""
	}
	if r.EvalSeconds > 0 && r.EvalSeconds <= r.Seconds {
		return float64(r.CompletionTokens) / r.EvalSeconds, "eval"
	}
	d := r.Seconds - r.LoadSeconds
	if d <= 0 {
		d = r.Seconds
	}
	if d <= 0 {
		return 0, ""
	}
	return float64(r.CompletionTokens) / d, "wall"
}

// DefaultLookup finds tasks of the default profile in byID (for runs made
// before profiles existed, and for tests).
func DefaultLookup(byID map[string]Task) func(profile, id string) (Task, bool) {
	return func(profile, id string) (Task, bool) {
		if NormProfile(profile) != "" {
			return Task{}, false
		}
		t, ok := byID[id]
		return t, ok
	}
}

// messages builds the chat: the profile's system prompt (if any), then the task.
func messages(system, prompt string) []provider.Message {
	if strings.TrimSpace(system) == "" {
		return []provider.Message{{Role: "user", Content: prompt}}
	}
	return []provider.Message{{Role: "system", Content: system}, {Role: "user", Content: prompt}}
}
