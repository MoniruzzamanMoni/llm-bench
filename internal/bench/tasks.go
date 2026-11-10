// Package bench runs fixed task sets against models and scores them
// automatically, so models and settings can be compared on equal terms.
package bench

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// MaxLevel is the hardest difficulty level.
const MaxLevel = 10

// ParseLevels turns "1", "1,3,5", "2-4" or "all" into a sorted list of levels.
func ParseLevels(spec string) ([]int, error) {
	spec = strings.ToLower(strings.TrimSpace(spec))
	if spec == "" {
		return nil, fmt.Errorf("no level given")
	}
	seen := map[int]bool{}
	add := func(n int) error {
		if n < 1 || n > MaxLevel {
			return fmt.Errorf("level %d is out of range 1-%d", n, MaxLevel)
		}
		seen[n] = true
		return nil
	}
	if spec == "all" {
		for n := 1; n <= MaxLevel; n++ {
			seen[n] = true
		}
	} else {
		for _, part := range strings.Split(spec, ",") {
			part = strings.TrimSpace(part)
			if lo, hi, isRange := strings.Cut(part, "-"); isRange {
				a, err1 := strconv.Atoi(strings.TrimSpace(lo))
				b, err2 := strconv.Atoi(strings.TrimSpace(hi))
				if err1 != nil || err2 != nil || a > b {
					return nil, fmt.Errorf("bad level range %q", part)
				}
				for n := a; n <= b; n++ {
					if err := add(n); err != nil {
						return nil, err
					}
				}
				continue
			}
			n, err := strconv.Atoi(part)
			if err != nil {
				return nil, fmt.Errorf("bad level %q", part)
			}
			if err := add(n); err != nil {
				return nil, err
			}
		}
	}
	out := make([]int, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Ints(out)
	return out, nil
}

// Categories lists the ten task categories in display order.
var Categories = []string{"count", "reverse", "math", "sort", "logic", "json", "tool", "extract", "format", "convert"}

// LoadLevels loads level-NN.json from fsys for each level, tagging tasks with
// their level. Task IDs must be unique across all loaded levels.
func LoadLevels(fsys fs.FS, levels []int) ([]Task, error) {
	var all []Task
	seen := map[string]int{}
	for _, lv := range levels {
		tasks, err := LoadTasks(fsys, path.Join(".", fmt.Sprintf("level-%02d.json", lv)))
		if err != nil {
			return nil, err
		}
		for i := range tasks {
			if prev, dup := seen[tasks[i].ID]; dup {
				return nil, fmt.Errorf("task id %q appears in level %d and level %d", tasks[i].ID, prev, lv)
			}
			seen[tasks[i].ID] = lv
			tasks[i].Level = lv
		}
		all = append(all, tasks...)
	}
	return all, nil
}

// Task is one prompt with an automatic pass/fail check.
type Task struct {
	ID string `json:"id"`
	// Category is one of Categories; the dashboard groups results by it.
	Category string `json:"category"`
	Prompt   string `json:"prompt"`
	Check    Check  `json:"check"`
	// Gold is a known-correct reply. It is used only by the test suite to prove
	// that the check accepts a right answer.
	Gold string `json:"gold,omitempty"`
	// Level (1-10) is set when tasks are loaded from a level file.
	Level int `json:"level,omitempty"`
	// Example is an optional worked example for the "example" prompt variant.
	// It must be a different item from the test, so the model cannot copy the answer.
	Example *Example `json:"example,omitempty"`
}

// Example is a worked example (a different item and answer) written into the
// prompt for the "example" variant.
type Example struct {
	Prompt string `json:"prompt"`
	Answer string `json:"answer"`
}

// Check describes how a response is scored.
//
//	words     exactly Words whitespace-separated words; optional AnyWord requires at least
//	          one of the listed words to appear (case-insensitive, punctuation ignored)
//	equals    answer equals Expected (case-insensitive, ignoring surrounding quotes/punctuation)
//	regex     answer matches Pattern
//	json_keys answer is a JSON object (code fences tolerated) containing every key in Keys;
//	          optional Values also requires those keys to hold those values (case-insensitive)
type Check struct {
	Type     string            `json:"type"`
	Words    int               `json:"words,omitempty"`
	Expected string            `json:"expected,omitempty"`
	Pattern  string            `json:"pattern,omitempty"`
	Keys     []string          `json:"keys,omitempty"`
	AnyWord  []string          `json:"any_word,omitempty"`
	Values   map[string]string `json:"values,omitempty"`
}

// LoadTasks reads and validates one task file from fsys.
func LoadTasks(fsys fs.FS, path string) ([]Task, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, fmt.Errorf("read tasks: %w", err)
	}
	var tasks []Task
	if err := json.Unmarshal(data, &tasks); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(tasks) == 0 {
		return nil, fmt.Errorf("%s contains no tasks", path)
	}
	seen := map[string]bool{}
	for _, t := range tasks {
		if t.ID == "" || t.Prompt == "" {
			return nil, fmt.Errorf("task needs id and prompt: %+v", t)
		}
		if t.Category == "" {
			return nil, fmt.Errorf("task %q: category is required", t.ID)
		}
		if seen[t.ID] {
			return nil, fmt.Errorf("duplicate task id %q", t.ID)
		}
		seen[t.ID] = true
		if e := t.Example; e != nil {
			if e.Prompt == "" || e.Answer == "" {
				return nil, fmt.Errorf("task %q: example needs prompt and answer", t.ID)
			}
			if e.Prompt == t.Prompt {
				return nil, fmt.Errorf("task %q: example prompt must differ from the task prompt", t.ID)
			}
		}
		if err := t.Check.validate(); err != nil {
			return nil, fmt.Errorf("task %q: %w", t.ID, err)
		}
	}
	return tasks, nil
}

func (c Check) validate() error {
	switch c.Type {
	case "words":
		if c.Words < 1 {
			return fmt.Errorf("words check needs words >= 1")
		}
	case "equals":
		if c.Expected == "" {
			return fmt.Errorf("equals check needs expected")
		}
	case "regex":
		if _, err := regexp.Compile(c.Pattern); err != nil {
			return fmt.Errorf("bad pattern: %w", err)
		}
	case "json_keys":
		if len(c.Keys) == 0 {
			return fmt.Errorf("json_keys check needs keys")
		}
	default:
		return fmt.Errorf("unknown check type %q", c.Type)
	}
	return nil
}

// Evaluate scores a response. reason explains a failure.
func (c Check) Evaluate(response string) (pass bool, reason string) {
	response = strings.TrimSpace(response)
	if response == "" {
		return false, "empty answer"
	}
	switch c.Type {
	case "words":
		n := len(strings.Fields(response))
		if n != c.Words {
			return false, fmt.Sprintf("%d words, want %d", n, c.Words)
		}
		if len(c.AnyWord) > 0 && !hasAnyWord(response, c.AnyWord) {
			return false, "missing a required word (" + strings.Join(c.AnyWord, "/") + ")"
		}
		return true, ""
	case "equals":
		if normalize(response) != normalize(c.Expected) {
			return false, fmt.Sprintf("want %q", c.Expected)
		}
		return true, ""
	case "regex":
		re, err := regexp.Compile(c.Pattern)
		if err != nil {
			return false, "bad pattern"
		}
		if !re.MatchString(response) {
			return false, "pattern did not match"
		}
		return true, ""
	case "json_keys":
		var obj map[string]any
		if err := json.Unmarshal([]byte(stripFences(response)), &obj); err != nil {
			return false, "not a JSON object"
		}
		for _, k := range c.Keys {
			if _, ok := obj[k]; !ok {
				return false, fmt.Sprintf("missing key %q", k)
			}
		}
		for k, want := range c.Values {
			if got := fmt.Sprint(obj[k]); normalize(got) != normalize(want) {
				return false, fmt.Sprintf("key %q is %q, want %q", k, got, want)
			}
		}
		return true, ""
	}
	return false, "unknown check type"
}

func hasAnyWord(response string, words []string) bool {
	for _, w := range strings.Fields(strings.ToLower(response)) {
		w = strings.Trim(w, ".,!?;:\"'`*()")
		for _, want := range words {
			if w == strings.ToLower(want) {
				return true
			}
		}
	}
	return false
}

func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.Trim(s, " \t\r\n.!\"'`*")
}

func stripFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:] // drop the language tag line
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}

// stripThinkTags removes <think>…</think> blocks that some models emit inline.
// An unterminated block (truncated generation) removes everything after it.
func stripThinkTags(s string) string {
	for {
		i := strings.Index(s, "<think>")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], "</think>")
		if j < 0 {
			return s[:i]
		}
		s = s[:i] + s[i+j+len("</think>"):]
	}
}
