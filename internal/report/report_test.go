package report

import (
	"io/fs"
	"strings"
	"testing"
	"time"

	llmbench "llm-bench"
	"llm-bench/internal/bench"
)

func TestBuildInlinesEverythingSafely(t *testing.T) {
	run := &bench.RunFile{Version: 1, ID: "20261109-120000-abcd", Name: "t", Results: []bench.Result{
		{Model: "m", TaskID: "add", Response: `</script><script>alert(1)</script>`},
	}}
	html, err := Build(llmbench.Web(), []*bench.RunFile{run}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	if strings.Contains(s, `src="app.js"`) || strings.Contains(s, `href="app.css"`) || strings.Contains(s, `src="chart.umd.min.js"`) {
		t.Error("external references remain")
	}
	if strings.Contains(s, "<script>alert(1)") {
		t.Error("a response broke out of the data script")
	}
	// the page's own script elements plus the one data script; a response must not add any
	page, err := fs.ReadFile(llmbench.Web(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Count(string(page), "</script>") + 1
	if got := strings.Count(s, "</script>"); got != want {
		t.Errorf("expected exactly %d script elements, found %d closing tags", want, got)
	}
}
