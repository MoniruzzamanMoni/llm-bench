package bench

import (
	"regexp"
	"strings"
)

// Lenient scoring forgives format slips ("**44**", "The answer is 44.",
// "17 + 26 = 43", a JSON object inside a sentence) but never guesses: it
// extracts at most one candidate answer, and when the reply is ambiguous
// (several lines without an answer marker, several JSON objects) it fails.
// The strict result is never changed; lenient is reported next to it.

var (
	answerMarker  = regexp.MustCompile(`(?i)(?:final\s+answer\s*(?:is\b|:)?|the\s+answer\s+is\b\s*:?|answer\s*:|result\s*:|output\s*:)\s*`)
	markdownMarks = regexp.MustCompile("\\*\\*|__|`")
	trailingParen = regexp.MustCompile(`\s*\([^()]*\)\s*\.?$`)
)

// EvaluateLenient scores response like Evaluate, after extracting a single
// candidate answer. It returns true whenever the strict check passes.
func (c Check) EvaluateLenient(response string) bool {
	if ok, _ := c.Evaluate(response); ok {
		return true
	}
	switch c.Type {
	case "json_keys", "json_schema":
		obj, ok := singleJSONObject(response)
		if !ok {
			return false
		}
		pass, _ := c.Evaluate(obj)
		return pass
	case "contains", "numeric":
		return false // already tolerant of surrounding text
	}
	for _, cand := range lenientCandidates(response) {
		if pass, _ := c.Evaluate(cand); pass {
			return true
		}
	}
	return false
}

// lenientCandidates returns the answer a reader would take from response:
// the marked or only line, and, when it holds working such as
// "17 + 26 = 43", also the part after the last "=". Both are tried, so an
// expected answer that itself contains "=" (such as "x=5") still passes.
func lenientCandidates(response string) []string {
	s := strings.TrimSpace(markdownMarks.ReplaceAllString(response, ""))
	if s == "" {
		return nil
	}
	if locs := answerMarker.FindAllStringIndex(s, -1); len(locs) > 0 {
		s = s[locs[len(locs)-1][1]:] // after the last marker, to the end of its line
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = s[:i]
		}
	} else {
		var lines []string
		for _, l := range strings.Split(s, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				lines = append(lines, l)
			}
		}
		if len(lines) != 1 {
			return nil // several lines and no marker: ambiguous
		}
		s = lines[0]
	}
	s = strings.TrimSpace(trailingParen.ReplaceAllString(s, ""))
	trim := func(x string) string { return strings.Trim(strings.TrimSpace(x), ".!\"'`*") }
	var out []string
	if c := trim(s); c != "" {
		out = append(out, c)
	}
	if i := strings.LastIndex(s, "="); i >= 0 && i < len(s)-1 {
		if c := trim(s[i+1:]); c != "" {
			out = append(out, c) // "17 + 26 = 43" -> "43"
		}
	}
	return out
}

// singleJSONObject finds the only top-level {...} block in s.
func singleJSONObject(s string) (string, bool) {
	var found []string
	depth, start, inStr, esc := 0, -1, false, false
	for i, r := range s {
		switch {
		case esc:
			esc = false
		case inStr && r == '\\':
			esc = true
		case r == '"' && depth > 0:
			inStr = !inStr
		case inStr:
		case r == '{':
			if depth == 0 {
				start = i
			}
			depth++
		case r == '}' && depth > 0:
			depth--
			if depth == 0 {
				found = append(found, s[start:i+1])
			}
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}
