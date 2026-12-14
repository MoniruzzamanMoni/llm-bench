package bench

import (
	"strings"
	"testing"
)

func TestRefinePromptListsFailuresAgainstTheBench(t *testing.T) {
	lib, err := OpenLibrary(copyTasks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	p := lib.RefinePrompt(RefineOptions{
		Runs:   []string{"Inbox v1"},
		Models: []string{"m1", "m2"},
		Answers: []RefineAnswer{
			{TaskID: "hello-5", Model: "m1", Mode: "off", Variant: "plain", Response: "Hi", Reason: "1 words, want 5"},
			{TaskID: "hello-5", Model: "m2", Mode: "on", Variant: "example", Response: " Hi ", Reason: "1 words, want 5"},
			{TaskID: "no-such-task", Model: "m1", Response: "x"},
		},
		Stats: map[string]RefineStat{"hello-5": {Answered: 4, Passed: 2}},
		Notes: "keep it strict",
	})
	for _, want := range []string{"### hello-5 · level 1", "2 of 4 answers passed", `"id":"hello-5"`, "m1 (off thinking), m2 (on thinking, worked example)",
		"1 words, want 5", "keep it strict", "Inbox v1", `"tasks": [`, "model wrong", "## Check types"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
	if strings.Contains(p, "no-such-task") {
		t.Error("answers for tasks not in the bench must be left out")
	}
	if strings.Count(p, "```\n  Hi\n  ```") != 1 {
		t.Error("identical answers (ignoring spaces) should be merged into one entry")
	}
}

func TestImportReplacesSystemPromptFromProfile(t *testing.T) {
	lib, err := OpenLibrary(copyTasks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	reply := "Review: hello-5: model wrong.\n```json\n{\"profile\": {\"system_prompt\": \"Answer briefly.\"}, \"tasks\": []}\n```"
	rep, err := lib.Import([]byte(reply), ImportOptions{DryRun: true})
	if err != nil || !rep.SystemPrompt || rep.Applied {
		t.Fatalf("dry run: %+v %v", rep, err)
	}
	if lib.SystemPrompt() == "Answer briefly." {
		t.Fatal("a dry run must not change the system prompt")
	}
	if rep, err = lib.Import([]byte(reply), ImportOptions{}); err != nil || !rep.Applied {
		t.Fatalf("import: %+v %v", rep, err)
	}
	if lib.SystemPrompt() != "Answer briefly." {
		t.Fatalf("system prompt = %q", lib.SystemPrompt())
	}
	if rep, _ = lib.Import([]byte(reply), ImportOptions{DryRun: true}); rep.SystemPrompt {
		t.Error("the same system prompt again is not a change")
	}
}

func TestCutOffAndThinkingCap(t *testing.T) {
	for _, c := range []struct {
		r    Result
		want bool
	}{
		{Result{DoneReason: "length"}, true},
		{Result{Reason: "hit 2048-token cap (not a JSON object)"}, true},
		{Result{DoneReason: "length", Pass: true}, false},
		{Result{DoneReason: "length", Error: "timeout"}, false},
		{Result{DoneReason: "stop"}, false},
	} {
		if got := c.r.CutOff(); got != c.want {
			t.Errorf("%+v: CutOff = %v", c.r, got)
		}
	}
	s := Settings{Models: []string{"m"}, Levels: []int{1}}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if s.TokenCap(ModeOff) != 2048 || s.TokenCap(ModeOn) != DefaultThinkMaxTokens || s.TokenCap(ModeDefault) != DefaultThinkMaxTokens {
		t.Fatalf("caps: off %d on %d default %d", s.TokenCap(ModeOff), s.TokenCap(ModeOn), s.TokenCap(ModeDefault))
	}
}
