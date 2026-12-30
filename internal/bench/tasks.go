// Package bench runs fixed task sets against models and scores them
// automatically, so models and settings can be compared on equal terms.
package bench

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// MaxLevel is the highest level number a task set may use. The built-in set
// fills levels 1-10; the task library can add levels up to this number.
const MaxLevel = 20

// ParseLevels turns "1", "1,3,5", "2-4" or "all" into a sorted list of levels.
// "all" means every level number; LoadLevels skips the ones without tasks.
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

// Categories lists the built-in task categories in display order. The task
// library can add more (see Library).
var Categories = []string{"count", "reverse", "math", "sort", "logic", "json", "tool", "extract", "format", "convert"}

// DefaultProfile is the API name of the default task set (the tasks/ folder,
// or the built-in tasks). Run files store it as "" so older runs need no change.
const DefaultProfile = "default"

// NormProfile maps a profile name to its stored form: "" for the default.
func NormProfile(p string) string {
	p = strings.TrimSpace(p)
	if p == DefaultProfile {
		return ""
	}
	return p
}

// ProfileName maps a stored profile to its API name: "default" for "".
func ProfileName(p string) string {
	if p = NormProfile(p); p == "" {
		return DefaultProfile
	}
	return p
}

// TaskKey identifies a task across profiles: the bare ID for the default
// profile, "profile/id" otherwise.
func TaskKey(profile, id string) string {
	if p := NormProfile(profile); p != "" {
		return p + "/" + id
	}
	return id
}

// ErrNoTasks is returned when the chosen levels hold no tasks.
var ErrNoTasks = errors.New("no tasks")

// LevelsOf returns the sorted levels that tasks belong to.
func LevelsOf(tasks []Task) []int {
	seen := map[int]bool{}
	for _, t := range tasks {
		seen[t.Level] = true
	}
	return sortedKeys(seen)
}

// LevelFile is the file name that holds one level's tasks.
func LevelFile(level int) string { return fmt.Sprintf("level-%02d.json", level) }

// LoadLevels loads level-NN.json from fsys for each level, tagging tasks with
// their level. Levels whose file is missing or empty are skipped, so "all"
// works for any task set; it is an error only when no level has tasks.
// Task IDs must be unique across all loaded levels.
func LoadLevels(fsys fs.FS, levels []int) ([]Task, error) {
	var all []Task
	seen := map[string]int{}
	for _, lv := range levels {
		tasks, err := LoadTasks(fsys, path.Join(".", LevelFile(lv)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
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
	if len(all) == 0 {
		return nil, fmt.Errorf("%w in level(s) %v", ErrNoTasks, levels)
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
	// Level (1-MaxLevel) is set when tasks are loaded from a level file.
	Level int `json:"level,omitempty"`
	// Profile is the task set the task came from ("" = the default profile).
	// It is set when tasks are handed out for a run, never stored in task files.
	Profile string `json:"-"`
	// System is the profile's system prompt, set together with Profile.
	System string `json:"-"`
	// ReplySchema is the JSON schema the app forces replies into (ToolInfo),
	// set together with System. Only Ollama gets it.
	ReplySchema json.RawMessage `json:"-"`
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
//	contains  answer contains every string in Contains (case-insensitive)
//	one_of    answer equals one of OneOf (compared like equals)
//	numeric   answer holds exactly one number, within Tolerance of Expected; thousands
//	          separators, currency signs and units around it are ignored
//	json_schema answer is JSON that matches Schema (a subset of JSON Schema, see checks.go)
type Check struct {
	Type     string   `json:"type"`
	Words    int      `json:"words,omitempty"`
	Expected string   `json:"expected,omitempty"`
	Pattern  string   `json:"pattern,omitempty"`
	Keys     []string `json:"keys,omitempty"`
	AnyWord  []string `json:"any_word,omitempty"`
	Contains []string `json:"contains,omitempty"`
	// Excludes are strings a contains check does not accept in the reply.
	Excludes  []string          `json:"excludes,omitempty"`
	OneOf     []string          `json:"one_of,omitempty"`
	Tolerance float64           `json:"tolerance,omitempty"`
	Schema    json.RawMessage   `json:"schema,omitempty"`
	Values    map[string]string `json:"values,omitempty"`
}

// LoadTasks reads and validates one task file from fsys. An empty file (or
// "[]") gives no tasks and no error.
func LoadTasks(fsys fs.FS, path string) ([]Task, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, fmt.Errorf("read tasks: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, nil
	}
	var tasks []Task
	if err := json.Unmarshal(data, &tasks); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	seen := map[string]bool{}
	for _, t := range tasks {
		if err := t.validateBasic(); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if seen[t.ID] {
			return nil, fmt.Errorf("duplicate task id %q", t.ID)
		}
		seen[t.ID] = true
	}
	return tasks, nil
}

// validateBasic checks what every task needs to be runnable.
func (t Task) validateBasic() error {
	if t.ID == "" || t.Prompt == "" {
		return fmt.Errorf("task needs id and prompt (id %q)", t.ID)
	}
	if t.Category == "" {
		return fmt.Errorf("task %q: category is required", t.ID)
	}
	if e := t.Example; e != nil {
		if e.Prompt == "" || e.Answer == "" {
			return fmt.Errorf("task %q: example needs prompt and answer", t.ID)
		}
		if e.Prompt == t.Prompt {
			return fmt.Errorf("task %q: example prompt must differ from the task prompt", t.ID)
		}
	}
	if err := t.Check.validate(); err != nil {
		return fmt.Errorf("task %q: %w", t.ID, err)
	}
	return nil
}

// marshalRaw is json.Marshal without HTML escaping, so <, > and & in checks
// stay readable in saved files (the file writer turns escaping off too, but
// it keeps escapes a MarshalJSON method already wrote).
func marshalRaw(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// MarshalJSON writes Values in the order of Keys (then any others sorted),
// so saved files read the way they were written instead of alphabetically.
func (c Check) MarshalJSON() ([]byte, error) {
	type plain Check
	p := plain(c)
	p.Values = nil
	data, err := marshalRaw(p)
	if err != nil || len(c.Values) == 0 {
		return data, err
	}
	var order []string
	done := map[string]bool{}
	for _, k := range c.Keys {
		if _, ok := c.Values[k]; ok && !done[k] {
			order, done[k] = append(order, k), true
		}
	}
	var rest []string
	for k := range c.Values {
		if !done[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	order = append(order, rest...)
	var b strings.Builder
	b.Write(data[:len(data)-1])
	b.WriteString(`,"values":{`)
	for i, k := range order {
		if i > 0 {
			b.WriteByte(',')
		}
		kj, _ := marshalRaw(k)
		vj, _ := marshalRaw(c.Values[k])
		b.Write(kj)
		b.WriteByte(':')
		b.Write(vj)
	}
	b.WriteString("}}")
	return []byte(b.String()), nil
}

// Validate reports whether the check is complete and supported.
func (c Check) Validate() error { return c.validate() }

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
	case "contains":
		if len(nonEmpty(c.Contains)) == 0 && len(nonEmpty(c.Excludes)) == 0 {
			return fmt.Errorf("contains check needs at least one string in contains or excludes")
		}
	case "one_of":
		if len(nonEmpty(c.OneOf)) == 0 {
			return fmt.Errorf("one_of check needs at least one answer in one_of")
		}
	case "numeric":
		if _, err := parseNumber(c.Expected); err != nil {
			return fmt.Errorf("numeric check needs expected to be a number (got %q)", c.Expected)
		}
		if c.Tolerance < 0 {
			return fmt.Errorf("numeric check: tolerance must be 0 or more")
		}
	case "json_schema":
		if err := validateSchema(c.Schema); err != nil {
			return fmt.Errorf("json_schema check: %w", err)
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
	case "contains":
		if ok, why := evalContains(response, c.Contains); !ok {
			return false, why
		}
		return evalExcludes(response, c.Excludes)
	case "one_of":
		for _, want := range c.OneOf {
			if strings.TrimSpace(want) != "" && normalize(response) == normalize(want) {
				return true, ""
			}
		}
		return false, "want one of " + strings.Join(quoteAll(c.OneOf), ", ")
	case "numeric":
		return evalNumeric(response, c.Expected, c.Tolerance)
	case "json_schema":
		return evalSchema(response, c.Schema)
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
