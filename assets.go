// Package llmbench holds the files compiled into the binary: the default task
// levels and the web dashboard. Both can be overridden at run time.
package llmbench

import (
	"embed"
	"io/fs"
)

//go:embed tasks/*.json
var embeddedTasks embed.FS

//go:embed web
var embeddedWeb embed.FS

// Tasks returns the built-in task levels (level-01.json … level-10.json).
func Tasks() fs.FS {
	sub, err := fs.Sub(embeddedTasks, "tasks")
	if err != nil {
		panic(err)
	}
	return sub
}

// Web returns the built-in dashboard files.
func Web() fs.FS {
	sub, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		panic(err)
	}
	return sub
}
