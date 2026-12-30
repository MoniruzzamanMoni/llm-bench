package bench

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Helpers for the contains, numeric and json_schema checks.

func nonEmpty(list []string) []string {
	var out []string
	for _, s := range list {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func quoteAll(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range nonEmpty(list) {
		out = append(out, strconv.Quote(s))
	}
	return out
}

func evalContains(response string, want []string) (bool, string) {
	low := strings.ToLower(response)
	var missing []string
	for _, w := range nonEmpty(want) {
		if !strings.Contains(low, strings.ToLower(strings.TrimSpace(w))) {
			missing = append(missing, w)
		}
	}
	if len(missing) > 0 {
		return false, "missing " + strings.Join(quoteAll(missing), ", ")
	}
	return true, ""
}

func evalExcludes(response string, bad []string) (bool, string) {
	low := strings.ToLower(response)
	var found []string
	for _, w := range nonEmpty(bad) {
		if strings.Contains(low, strings.ToLower(strings.TrimSpace(w))) {
			found = append(found, w)
		}
	}
	if len(found) > 0 {
		return false, "should not contain " + strings.Join(quoteAll(found), ", ")
	}
	return true, ""
}

// numberPattern finds numbers like -4, 3.5, 1,250.75 or .5 (thousands
// separators must come in groups of three).
var numberPattern = regexp.MustCompile(`[-−]?(?:\d{1,3}(?:,\d{3})+|\d+)?(?:\.\d+)?`)

// numbersIn returns every number written in s.
func numbersIn(s string) []float64 {
	var out []float64
	for _, m := range numberPattern.FindAllString(s, -1) {
		if m == "" || m == "-" || m == "−" || m == "." {
			continue
		}
		if v, err := parseNumber(m); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// parseNumber reads one number, allowing thousands separators and a Unicode minus.
func parseNumber(s string) (float64, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "−", "-")
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0, errors.New("empty")
	}
	return strconv.ParseFloat(s, 64)
}

func evalNumeric(response, expected string, tol float64) (bool, string) {
	want, err := parseNumber(expected)
	if err != nil {
		return false, "bad expected number"
	}
	nums := numbersIn(response)
	switch {
	case len(nums) == 0:
		return false, "no number in the answer"
	case len(nums) > 1:
		return false, fmt.Sprintf("%d numbers in the answer, want exactly one", len(nums))
	}
	if math.Abs(nums[0]-want) > tol+1e-9 {
		if tol > 0 {
			return false, fmt.Sprintf("got %v, want %v ± %v", nums[0], want, tol)
		}
		return false, fmt.Sprintf("got %v, want %v", nums[0], want)
	}
	return true, ""
}

// The json_schema check supports this subset of JSON Schema. Any other
// keyword is rejected when the task is saved, so a schema that relies on an
// unsupported rule (minimum, format, …) never passes answers silently.
// pattern uses Go regexp syntax (RE2); add (?i) for case-insensitive matching.
var schemaKeywords = map[string]bool{
	"type": true, "properties": true, "required": true, "items": true, "enum": true,
	"const": true, "additionalProperties": true, "minItems": true, "maxItems": true, "pattern": true,
	// annotations, ignored
	"$schema": true, "title": true, "description": true,
}

var schemaTypes = map[string]bool{"object": true, "array": true, "string": true, "number": true, "integer": true, "boolean": true, "null": true}

// SupportedSchemaKeywords lists the json_schema keywords, sorted.
func SupportedSchemaKeywords() []string {
	var out []string
	for k := range schemaKeywords {
		if !strings.HasPrefix(k, "$") && k != "title" && k != "description" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func validateSchema(raw json.RawMessage) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return errors.New("schema is required")
	}
	var s any
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("schema is not valid JSON: %w", err)
	}
	return checkSchemaNode(s, "schema")
}

func checkSchemaNode(node any, path string) error {
	m, ok := node.(map[string]any)
	if !ok {
		return fmt.Errorf("%s must be an object", path)
	}
	for k, v := range m {
		if !schemaKeywords[k] {
			return fmt.Errorf("%s: keyword %q is not supported (use %s)", path, k, strings.Join(SupportedSchemaKeywords(), ", "))
		}
		switch k {
		case "type":
			for _, t := range typeList(v) {
				if !schemaTypes[t] {
					return fmt.Errorf("%s: unknown type %q", path, t)
				}
			}
			if len(typeList(v)) == 0 {
				return fmt.Errorf("%s: type must be a string or a list of strings", path)
			}
		case "properties":
			props, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("%s.properties must be an object", path)
			}
			for name, sub := range props {
				if err := checkSchemaNode(sub, path+"."+name); err != nil {
					return err
				}
			}
		case "items":
			if err := checkSchemaNode(v, path+"[]"); err != nil {
				return err
			}
		case "required":
			list, ok := v.([]any)
			if !ok {
				return fmt.Errorf("%s.required must be a list of names", path)
			}
			for _, x := range list {
				if _, ok := x.(string); !ok {
					return fmt.Errorf("%s.required must be a list of names", path)
				}
			}
		case "enum":
			if _, ok := v.([]any); !ok {
				return fmt.Errorf("%s.enum must be a list", path)
			}
		case "additionalProperties":
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("%s.additionalProperties must be true or false", path)
			}
		case "minItems", "maxItems":
			if f, ok := v.(float64); !ok || f < 0 || f != math.Trunc(f) {
				return fmt.Errorf("%s.%s must be a whole number", path, k)
			}
		case "pattern":
			str, ok := v.(string)
			if !ok {
				return fmt.Errorf("%s.pattern must be a string", path)
			}
			if _, err := regexp.Compile(str); err != nil {
				return fmt.Errorf("%s.pattern is not a valid regular expression: %v", path, err)
			}
		}
	}
	return nil
}

func typeList(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, x := range t {
			s, ok := x.(string)
			if !ok {
				return nil
			}
			out = append(out, s)
		}
		return out
	}
	return nil
}

func evalSchema(response string, raw json.RawMessage) (bool, string) {
	var schema any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return false, "bad schema"
	}
	dec := json.NewDecoder(strings.NewReader(stripFences(response)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return false, "not valid JSON"
	}
	if dec.More() {
		return false, "more than one JSON value"
	}
	if err := matchSchema(v, schema, "$"); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func jsonType(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case json.Number:
		if _, err := t.Int64(); err == nil && !strings.ContainsAny(t.String(), ".eE") {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}

func matchSchema(v any, node any, path string) error {
	m, _ := node.(map[string]any)
	if types := typeList(m["type"]); len(types) > 0 {
		got, ok := jsonType(v), false
		for _, t := range types {
			if t == got || (t == "number" && got == "integer") {
				ok = true
			}
		}
		if !ok {
			return fmt.Errorf("%s is %s, want %s", path, got, strings.Join(types, " or "))
		}
	}
	if c, has := m["const"]; has && !sameJSON(v, c) {
		return fmt.Errorf("%s must be %v", path, c)
	}
	if e, has := m["enum"].([]any); has {
		found := false
		for _, x := range e {
			if sameJSON(v, x) {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%s is not one of %v", path, e)
		}
	}
	if p, has := m["pattern"].(string); has {
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s is %s, want a string matching %s", path, jsonType(v), p)
		}
		re, err := regexp.Compile(p)
		if err != nil {
			return fmt.Errorf("%s: bad pattern", path)
		}
		if !re.MatchString(str) {
			return fmt.Errorf("%s %q does not match %s", path, str, p)
		}
	}
	if obj, ok := v.(map[string]any); ok {
		for _, r := range asStrings(m["required"]) {
			if _, has := obj[r]; !has {
				return fmt.Errorf("%s is missing %q", path, r)
			}
		}
		props, _ := m["properties"].(map[string]any)
		for k, sub := range props {
			if x, has := obj[k]; has {
				if err := matchSchema(x, sub, path+"."+k); err != nil {
					return err
				}
			}
		}
		if ap, has := m["additionalProperties"].(bool); has && !ap {
			for k := range obj {
				if _, known := props[k]; !known {
					return fmt.Errorf("%s has unexpected key %q", path, k)
				}
			}
		}
	}
	if arr, ok := v.([]any); ok {
		if f, has := m["minItems"].(float64); has && float64(len(arr)) < f {
			return fmt.Errorf("%s has %d items, want at least %v", path, len(arr), f)
		}
		if f, has := m["maxItems"].(float64); has && float64(len(arr)) > f {
			return fmt.Errorf("%s has %d items, want at most %v", path, len(arr), f)
		}
		if items, has := m["items"]; has {
			for i, x := range arr {
				if err := matchSchema(x, items, fmt.Sprintf("%s[%d]", path, i)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func asStrings(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// sameJSON compares a decoded answer value (numbers as json.Number) with a
// schema value (numbers as float64). Strings compare case-sensitively.
func sameJSON(a, b any) bool {
	if n, ok := a.(json.Number); ok {
		f, err := n.Float64()
		bf, ok2 := b.(float64)
		return err == nil && ok2 && f == bf
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}
