package bench

import "testing"

func TestLenientScoring(t *testing.T) {
	eq := Check{Type: "equals", Expected: "44"}
	yes := Check{Type: "equals", Expected: "yes"}
	js := Check{Type: "json_keys", Keys: []string{"x", "y"}, Values: map[string]string{"x": "3"}}
	cases := []struct {
		name  string
		check Check
		reply string
		want  bool
	}{
		{"strict pass stays a pass", eq, "44", true},
		{"answer marker", eq, "The answer is 44.", true},
		{"final answer after reasoning", eq, "26 + 18 is 44 because...\nwait, check again\nFinal answer: 44", true},
		{"equation", Check{Type: "equals", Expected: "43"}, "17 + 26 = 43", true},
		{"expected answer holds an equals sign", Check{Type: "equals", Expected: "x=5"}, "The answer is x=5", true},
		{"bold inside a sentence", eq, "Answer: **44**", true},
		{"trailing explanation in brackets", Check{Type: "equals", Expected: "maerts"}, "maerts (the word reversed)", true},
		{"json in a sentence", js, `Sure! Here it is: {"x": 3, "y": -4} Let me know.`, true},

		// never guess
		{"two numbers", eq, "44, not 45", false},
		{"marker with alternatives", eq, "The answer is 45, not 44", false},
		{"several lines, no marker", eq, "45\n44", false},
		{"answer buried in prose", yes, "Yes, 144 is even.", false},
		{"two json objects", js, `{"x": 3, "y": 1} or {"x": 4, "y": 1}`, false},
		{"wrong after marker", eq, "I think it's 44. Final answer: 45", false},
		{"empty", eq, "", false},
	}
	for _, c := range cases {
		if got := c.check.EvaluateLenient(c.reply); got != c.want {
			t.Errorf("%s: %q → %v, want %v", c.name, c.reply, got, c.want)
		}
	}
}
