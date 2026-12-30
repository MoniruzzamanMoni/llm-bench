package bench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"runtime/debug"
	"sort"
	"time"

	"llm-bench/internal/provider"
)

// AppVersion identifies this build: the git commit it was built from (with
// "-dirty" for uncommitted changes), or the module version.
func AppVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	rev, dirty := "", false
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			return v
		}
		return "dev"
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if dirty {
		rev += "-dirty"
	}
	return rev
}

// TaskSetHashes fingerprints the tasks of each profile (by API name): a hash
// of the tasks sorted by id, as stored, plus the profile's system prompt. Any
// change to a prompt, check, answer, level or the system prompt changes it.
func TaskSetHashes(tasks []Task) map[string]string {
	by := map[string][]Task{}
	for _, t := range tasks {
		n := ProfileName(t.Profile)
		by[n] = append(by[n], t)
	}
	out := map[string]string{}
	for name, ts := range by {
		sort.Slice(ts, func(i, j int) bool { return ts[i].ID < ts[j].ID })
		h := sha256.New()
		for _, t := range ts {
			b, _ := json.Marshal(t)
			h.Write(b)
			h.Write([]byte{0})
		}
		h.Write([]byte("system\x00" + ts[0].System))
		if len(ts[0].ReplySchema) > 0 {
			var c bytes.Buffer
			_ = json.Compact(&c, ts[0].ReplySchema)
			h.Write([]byte("\x00schema\x00" + c.String()))
		}
		out[name] = hex.EncodeToString(h.Sum(nil))[:12]
	}
	return out
}

// RecordEnvironment fills the run's reproducibility record: the app version,
// the task sets' fingerprints (see Profiles.Fingerprints) and what the
// provider says about the models. Describing the models is best effort: a
// provider that cannot say, or a slow or failing lookup, records nothing and
// never stops the run.
func (f *RunFile) RecordEnvironment(ctx context.Context, p provider.Provider, taskSets map[string]string) {
	f.AppVersion = AppVersion()
	f.TaskSets = taskSets
	if len(taskSets) > 0 {
		f.TaskSetsScope = "bench"
	}
	d, ok := p.(provider.Describer)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	all, err := d.Describe(ctx)
	if err != nil {
		return
	}
	for _, m := range f.Settings.Models {
		if info, ok := all[m]; ok {
			if f.ModelInfo == nil {
				f.ModelInfo = map[string]provider.ModelInfo{}
			}
			f.ModelInfo[m] = info
		}
	}
}
