package bench

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNewCheckTypes(t *testing.T) {
	cases := []struct {
		check Check
		reply string
		pass  bool
	}{
		{Check{Type: "contains", Contains: []string{"refund", "order 4417"}}, "We will refund Order 4417 today.", true},
		{Check{Type: "contains", Contains: []string{"refund", "order 4417"}}, "We will refund it today.", false},

		{Check{Type: "one_of", OneOf: []string{"billing", "payments"}}, "Billing.", true},
		{Check{Type: "one_of", OneOf: []string{"billing", "payments"}}, "billing issue", false},

		{Check{Type: "numeric", Expected: "1250.5"}, "1,250.50", true},
		{Check{Type: "numeric", Expected: "1250.5"}, "$1,250.50 USD", true},
		{Check{Type: "numeric", Expected: "1250.5"}, "The total is 1250.50.", true},
		{Check{Type: "numeric", Expected: "-4"}, "−4", true},
		{Check{Type: "numeric", Expected: "44"}, "44, not 45", false}, // two numbers: ambiguous
		{Check{Type: "numeric", Expected: "44"}, "forty-four", false},
		{Check{Type: "numeric", Expected: "0.33", Tolerance: 0.01}, "0.333", true},
		{Check{Type: "numeric", Expected: "0.33"}, "0.333", false},
		{Check{Type: "numeric", Expected: "125"}, "12,5", false}, // not a thousands group

		{Check{Type: "json_schema", Schema: json.RawMessage(`{"type":"object","required":["total","currency"],
			"properties":{"total":{"type":"number"},"currency":{"enum":["USD","EUR"]},"lines":{"type":"array","items":{"type":"string"},"minItems":1}},
			"additionalProperties":false}`)},
			"```json\n{\"total\": 12.5, \"currency\": \"EUR\", \"lines\": [\"a\"]}\n```", true},
		{Check{Type: "json_schema", Schema: json.RawMessage(`{"type":"object","required":["total"],"properties":{"total":{"type":"number"}}}`)},
			`{"total": "12.5"}`, false},
		{Check{Type: "json_schema", Schema: json.RawMessage(`{"type":"object","properties":{"n":{"type":"integer"}}}`)},
			`{"n": 3.5}`, false},
		{Check{Type: "json_schema", Schema: json.RawMessage(`{"type":"object","properties":{"a":{}},"additionalProperties":false}`)},
			`{"a": 1, "b": 2}`, false},
		{Check{Type: "json_schema", Schema: json.RawMessage(`{"type":"array","maxItems":2}`)}, `[1,2,3]`, false},
	}
	for _, c := range cases {
		if err := c.check.validate(); err != nil {
			t.Errorf("%s: invalid check: %v", c.check.Type, err)
			continue
		}
		if got, why := c.check.Evaluate(c.reply); got != c.pass {
			t.Errorf("%s %q: pass=%v (%s), want %v", c.check.Type, c.reply, got, why, c.pass)
		}
	}
}

func TestNewCheckValidation(t *testing.T) {
	bad := []Check{
		{Type: "contains"},
		{Type: "one_of", OneOf: []string{" "}},
		{Type: "numeric", Expected: "about 5"},
		{Type: "numeric", Expected: "5", Tolerance: -1},
		{Type: "json_schema"},
		{Type: "json_schema", Schema: json.RawMessage(`{"type":"string","format":"date"}`)}, // unsupported keyword
		{Type: "json_schema", Schema: json.RawMessage(`{"type":"string","pattern":"(unclosed"}`)},
		{Type: "json_schema", Schema: json.RawMessage(`{"type":"string","pattern":3}`)},
		{Type: "json_schema", Schema: json.RawMessage(`{"properties":{"x":{"minimum":3}}}`)},
		{Type: "json_schema", Schema: json.RawMessage(`{"type":"text"}`)},
	}
	for _, c := range bad {
		if err := c.validate(); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	err := (Check{Type: "json_schema", Schema: json.RawMessage(`{"type":"string","format":"date"}`)}).validate()
	if err == nil || !strings.Contains(err.Error(), "format") || !strings.Contains(err.Error(), "required") {
		t.Errorf("unsupported keyword message = %v", err)
	}
}

func TestNewChecksRoundTripInTaskFiles(t *testing.T) {
	task := Task{ID: "s1", Category: "json", Prompt: "Give the total as JSON.", Gold: `{"total": 3}`,
		Check: Check{Type: "json_schema", Schema: json.RawMessage(`{"type":"object","required":["total"]}`)}}
	data, err := encodeLevel([]Task{task})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"schema": {"type": "object", "required": ["total"]}`) {
		t.Errorf("encoded: %s", data)
	}
	var back []Task
	if err := json.Unmarshal(data, &back); err != nil || back[0].Check.validate() != nil {
		t.Fatalf("decode: %v %+v", err, back)
	}
	if ok, why := back[0].Check.Evaluate(back[0].Gold); !ok {
		t.Error(why)
	}
}

func TestSchemaPatternScopesToField(t *testing.T) {
	c := Check{Type: "json_schema", Schema: json.RawMessage(`{"type":"object","required":["action"],
		"properties":{"action":{"type":"object","required":["task"],"properties":{"task":{"type":"string","pattern":"(?i)\\bapprove"}}}}}`)}
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]bool{
		`{"action":{"task":"Approve Rafi's leave","due":"2026-12-15"}}`: true,
		`{"action":{"task":"send report"}}`:                             false,
		`{"action":{"tasks":[{"task":"Approve leave"}]}}`:               false, // a list instead of one task
		`{"action":null}`: false,
		`{"action":{"task":"Send report"},"note":{"task":"approve leave"}}`: false, // the word elsewhere
		`{"action":{"task":["approve leave"]}}`:                             false,
	}
	for resp, want := range cases {
		if got, why := c.Evaluate(resp); got != want {
			t.Errorf("%s: pass=%v (%s), want %v", resp, got, why, want)
		}
	}
}
