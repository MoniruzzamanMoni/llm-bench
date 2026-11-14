// Package report builds a self-contained HTML dashboard: the app's own page
// with its styles, scripts and the chosen runs inlined, so it opens offline
// with no server.
package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"llm-bench/internal/bench"
)

// Build returns the standalone report for runs. categories gives the labels
// and order of task categories (nil: the dashboard's defaults); profiles maps
// profile ids to display names.
func Build(web fs.FS, runs []*bench.RunFile, categories []bench.Category, profiles map[string]string, now time.Time) ([]byte, error) {
	read := func(name string) (string, error) {
		b, err := fs.ReadFile(web, name)
		if err != nil {
			return "", fmt.Errorf("report: %w", err)
		}
		return string(b), nil
	}
	page, err := read("index.html")
	if err != nil {
		return nil, err
	}
	css, err := read("app.css")
	if err != nil {
		return nil, err
	}
	chart, err := read("chart.umd.min.js")
	if err != nil {
		return nil, err
	}
	app, err := read("app.js")
	if err != nil {
		return nil, err
	}
	// json.Marshal escapes <, > and &, so the data cannot close the script tag.
	data, err := json.Marshal(map[string]any{"runs": runs, "categories": categories, "profiles": profiles, "generated": now.Format(time.RFC3339)})
	if err != nil {
		return nil, err
	}
	replace := func(tag, with string) error {
		if !strings.Contains(page, tag) {
			return fmt.Errorf("report: index.html is missing %q", tag)
		}
		page = strings.Replace(page, tag, with, 1)
		return nil
	}
	if err := replace(`<link rel="stylesheet" href="app.css">`, "<style>\n"+css+"\n</style>"); err != nil {
		return nil, err
	}
	if err := replace(`<script src="chart.umd.min.js"></script>`, "<script>\n"+safeScript(chart)+"\n</script>"); err != nil {
		return nil, err
	}
	if err := replace(`<script src="app.js"></script>`,
		"<script>window.BENCH_STATIC = "+string(data)+";</script>\n<script>\n"+safeScript(app)+"\n</script>"); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString(page)
	return buf.Bytes(), nil
}

// safeScript stops inlined code from ending its <script> element early.
func safeScript(js string) string {
	return strings.ReplaceAll(js, "</script", `<\/script`)
}
