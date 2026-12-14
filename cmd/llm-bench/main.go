// Command llm-bench benchmarks language models (local Ollama or OpenRouter)
// on fixed task levels and shows the results in an interactive dashboard.
//
//	llm-bench                       start the dashboard on http://127.0.0.1:7860
//	llm-bench run -provider ollama -models "gemma4:e4b,llama3.2:3b" -level all
//	llm-bench report -o report.html            standalone HTML for all saved runs
//	llm-bench models -provider openrouter -free
//	llm-bench import bench-20261109-094310.json
//	llm-bench resume <run-id>                  re-send failed and unsent requests
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	llmbench "llm-bench"
	"llm-bench/internal/bench"
	"llm-bench/internal/provider"
	"llm-bench/internal/report"
	"llm-bench/internal/server"
)

func main() {
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(args)
	case "run":
		err = run(args)
	case "report":
		err = reportCmd(args)
	case "models":
		err = models(args)
	case "import":
		err = importCmd(args)
	case "providers":
		providersCmd()
	case "resume":
		err = resumeCmd(args)
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `llm-bench — benchmark language models and explore the results

Commands:
  serve    start the dashboard (default)      llm-bench serve -addr 127.0.0.1:7860
  run      run a benchmark from the terminal  llm-bench run -provider ollama -models "a,b" -level all
  report   write a standalone HTML report     llm-bench report -o report.html [run-id ...]
  models   list a provider's models           llm-bench models -provider openrouter -free
  providers list the supported providers       llm-bench providers
  import   add results from another tool      llm-bench import bench-*.json
  resume   re-send a run's failed requests    llm-bench resume 20261109-171510-4cf3

Providers: ollama, openrouter, lmstudio, llamacpp, groq, google, cerebras,
mistral, github, custom (run "llm-bench providers" for keys and addresses).

Environment:
  OLLAMA_BASE_URL     default http://localhost:11434
  OPENROUTER_API_KEY  needed to run OpenRouter models
  GROQ_API_KEY, GEMINI_API_KEY, CEREBRAS_API_KEY, MISTRAL_API_KEY, GITHUB_TOKEN,
  OPENAI_COMPAT_API_KEY   keys for the other cloud providers
  <PROVIDER>_BASE_URL e.g. LMSTUDIO_BASE_URL, to change a server address

Run "llm-bench <command> -h" for the flags of a command.
`)
}

type common struct {
	results, tasks, profiles, ollama string
}

func commonFlags(fs *flag.FlagSet) *common {
	c := &common{}
	fs.StringVar(&c.results, "results", "results", "directory where runs are saved")
	fs.StringVar(&c.tasks, "tasks", "tasks", "task library: directory with level-NN.json and meta.json (built-in copy used if missing; edits in the dashboard create it)")
	fs.StringVar(&c.profiles, "profiles", "profiles", "folder with extra task profiles, one sub-folder each (created when you add one)")
	fs.StringVar(&c.ollama, "ollama", envOr("OLLAMA_BASE_URL", "http://localhost:11434"), "Ollama base URL")
	return c
}

// openProfiles loads the default profile (read-only here) and the others.
func (c *common) openProfiles() (*bench.Profiles, error) {
	return bench.OpenProfiles("", c.taskFS(), c.profiles)
}

func (c *common) taskFS() fs.FS {
	fsys, _ := server.DirFS(c.tasks, llmbench.Tasks())
	return fsys
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func serve(args []string) error {
	fset := flag.NewFlagSet("serve", flag.ExitOnError)
	c := commonFlags(fset)
	addr := fset.String("addr", "127.0.0.1:7860", "listen address (keep 127.0.0.1 unless you trust your network)")
	webDir := fset.String("web", "", "serve dashboard files from this directory instead of the built-in copy (for UI development)")
	_ = fset.Parse(args)

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	store, err := bench.NewStore(c.results)
	if err != nil {
		return err
	}
	web := llmbench.Web()
	if *webDir != "" {
		web, _ = server.DirFS(*webDir, web)
	}
	tasks, fromDisk := server.DirFS(c.tasks, llmbench.Tasks())
	srv, err := server.New(server.Config{Store: store, Tasks: tasks, TasksDir: c.tasks, ProfilesDir: c.profiles, Web: web, OllamaURL: c.ollama,
		OpenRouterKey: os.Getenv("OPENROUTER_API_KEY"), Log: log})
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		srv.Shutdown()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}()
	src := "built-in"
	if fromDisk {
		src = c.tasks
	}
	log.Info("dashboard ready", "url", "http://"+ln.Addr().String(), "results", c.results, "tasks", src,
		"openrouter_key", os.Getenv("OPENROUTER_API_KEY") != "")
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

type pacing struct {
	interval time.Duration
	retries  int
	baseURL  string
}

func pacingFlags(fs *flag.FlagSet) *pacing {
	p := &pacing{}
	fs.DurationVar(&p.interval, "interval", 0, "cloud providers: time between requests (default: the provider's, e.g. 3.2s for OpenRouter)")
	fs.IntVar(&p.retries, "retries", 3, "cloud providers: retries on rate limits and server errors (0 = none)")
	fs.StringVar(&p.baseURL, "base-url", "", "OpenAI-compatible providers: server address (e.g. http://localhost:1234/v1)")
	return p
}

func providersCmd() {
	fmt.Printf("%-12s %-33s %s\n", "ollama", "Ollama (local)", envOr("OLLAMA_BASE_URL", "http://localhost:11434"))
	fmt.Printf("%-12s %-33s %s  key OPENROUTER_API_KEY %s\n", "openrouter", "OpenRouter", "https://openrouter.ai/api/v1", keyState("OPENROUTER_API_KEY"))
	for _, p := range provider.Presets {
		addr := envOr(p.EnvBaseURL(), p.BaseURL)
		if addr == "" {
			addr = "(set -base-url or " + p.EnvBaseURL() + ")"
		}
		key := ""
		if p.NeedsKey || p.KeyEnv != "" {
			key = "key " + p.KeyEnv + " " + keyState(p.KeyEnv)
		}
		fmt.Printf("%-12s %-33s %s  %s\n", p.Name, p.Label, addr, key)
	}
}

func keyState(env string) string {
	if os.Getenv(env) != "" {
		return "(set)"
	}
	return "(not set)"
}

func newProvider(name, ollamaURL string, pc *pacing) (provider.Provider, error) {
	if pc == nil {
		pc = &pacing{retries: 3}
	}
	retries := pc.retries
	if retries == 0 {
		retries = -1 // explicit "no retries"
	}
	switch name {
	case "ollama":
		return provider.NewOllama(ollamaURL), nil
	case "openrouter":
		key := os.Getenv("OPENROUTER_API_KEY")
		if key == "" {
			return nil, errors.New("set OPENROUTER_API_KEY to use OpenRouter")
		}
		return provider.NewOpenRouter(provider.OpenRouterOptions{APIKey: key, BaseURL: os.Getenv("OPENROUTER_BASE_URL"),
			MinInterval: pc.interval, MaxRetries: retries}), nil
	}
	preset, ok := provider.LookupPreset(name)
	if !ok {
		return nil, fmt.Errorf("unknown provider %q (run \"llm-bench providers\")", name)
	}
	p, err := provider.NewOpenAI(provider.OpenAIOptions{Preset: preset, BaseURL: pc.baseURL, APIKey: os.Getenv(preset.KeyEnv),
		MinInterval: pc.interval, MaxRetries: retries})
	if err != nil {
		return nil, err
	}
	if !p.HasKey() {
		return nil, fmt.Errorf("set %s to use %s", preset.KeyEnv, preset.Label)
	}
	return p, nil
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func run(args []string) error {
	fset := flag.NewFlagSet("run", flag.ExitOnError)
	c := commonFlags(fset)
	prov := fset.String("provider", "ollama", "provider name (see \"llm-bench providers\")")
	modelsFlag := fset.String("models", "", "comma-separated model IDs (required)")
	level := fset.String("level", "1", "levels: 1, 1,3,5, 2-4 or all")
	profileFlag := fset.String("profile", "default", "task profiles to run, comma-separated (see the dashboard's Tasks tab)")
	think := fset.String("think", "off", "thinking modes: off, on, default (comma-separated)")
	prompts := fset.String("prompts", "plain", "prompt variants: plain, example (comma-separated)")
	runs := fset.Int("runs", 1, "repetitions per task (each uses a new seed)")
	maxTokens := fset.Int("max-tokens", 2048, "generation cap per request without thinking")
	thinkMaxTokens := fset.Int("think-max-tokens", bench.DefaultThinkMaxTokens, "generation cap per thinking request (modes on and default), reasoning included")
	temp := fset.Float64("temperature", 0, "sampling temperature")
	seed := fset.Int("seed", 42, "base seed")
	timeout := fset.Duration("timeout", 5*time.Minute, "timeout per request")
	name := fset.String("name", "", "name shown in the dashboard")
	pc := pacingFlags(fset)
	_ = fset.Parse(args)

	p, err := newProvider(*prov, c.ollama, pc)
	if err != nil {
		return err
	}
	levels, err := bench.ParseLevels(*level)
	if err != nil {
		return err
	}
	s := bench.Settings{Models: split(*modelsFlag), Levels: levels, Modes: split(*think), Variants: split(*prompts),
		Runs: *runs, MaxTokens: *maxTokens, ThinkMaxTokens: *thinkMaxTokens, Temperature: *temp, Seed: *seed, TimeoutSeconds: int(timeout.Seconds())}
	if err := s.Validate(); err != nil {
		return err
	}
	profiles, err := c.openProfiles()
	if err != nil {
		return err
	}
	tasks, err := profiles.Load(split(*profileFlag), levels)
	if err != nil {
		return err
	}
	s.Levels = bench.LevelsOf(tasks)     // "all" records only the levels that have tasks
	s.Profiles = bench.ProfilesOf(tasks) // the benches that sent tasks, as the dashboard records them
	store, err := bench.NewStore(c.results)
	if err != nil {
		return err
	}
	now := time.Now()
	f := &bench.RunFile{Version: 1, ID: bench.NewID(now), Name: *name, Created: now, Status: bench.StatusRunning,
		Provider: p.Name(), Settings: s, Total: s.Requests(len(tasks)), Tasks: bench.TaskInfos(tasks),
		SystemPrompts: bench.SystemPromptsOf(tasks)}
	f.RecordEnvironment(context.Background(), p, profiles.Fingerprints(tasks))
	if f.Name == "" {
		f.Name = p.Name() + " · " + now.Format("Jan 2 15:04")
	}
	if bu, ok := p.(interface{ BaseURL() string }); ok {
		f.ProviderURL = bu.BaseURL()
	}
	if *prov == "openrouter" && f.Total > 50 {
		fmt.Fprintf(os.Stderr, "note: this run makes up to %d requests; OpenRouter free models allow 50 a day "+
			"(1,000 after a one-time $10 credit purchase) and 20 a minute.\n", f.Total)
	}
	if err := store.Save(f); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runErr := bench.Run(ctx, p, s, tasks, func(st bench.Status) {
		f.Results = append(f.Results, st.Result)
		_ = store.Save(f)
		printStatus(st)
	})
	return finish(store, f, runErr, c.results)
}

func printStatus(st bench.Status) {
	r := st.Result
	status := "PASS"
	switch {
	case r.Skipped:
		status = "SKIP"
	case r.Error != "":
		status = "ERR "
	case r.CutOff():
		status = "CUT "
	case !r.Pass:
		status = "FAIL"
	}
	line := fmt.Sprintf("[%4d/%d] %-28s think=%-7s %-8s L%-2d %-16s %s %6.1fs %5d tok",
		st.Done, st.Total, r.Model, r.Mode, r.Variant, r.Level, r.TaskID, status, r.Seconds, r.CompletionTokens)
	if r.Error != "" && !r.Skipped {
		line += "  " + r.Error
	}
	fmt.Fprintln(os.Stderr, line)
}

func finish(store *bench.Store, f *bench.RunFile, runErr error, dir string) error {
	end := time.Now()
	f.Finished = &end
	switch {
	case runErr == nil:
		f.Status = bench.StatusDone
	case errors.Is(runErr, context.Canceled):
		f.Status = bench.StatusCancelled
	default:
		f.Status, f.Error = bench.StatusFailed, runErr.Error()
	}
	if err := store.Save(f); err != nil {
		return err
	}
	m := f.Meta()
	fmt.Fprintf(os.Stderr, "\n%s: %d/%d passed", f.Status, m.Passed, m.Scored)
	if m.Errors > 0 {
		fmt.Fprintf(os.Stderr, ", %d errors (not counted as wrong answers)", m.Errors)
	}
	if m.CutOff > 0 {
		fmt.Fprintf(os.Stderr, ", %d cut off by the token cap (not counted; raise -think-max-tokens or -max-tokens)", m.CutOff)
	}
	fmt.Fprintf(os.Stderr, ". Saved %s\n", filepath.Join(dir, f.ID+".json"))
	if m.Resumable > 0 {
		fmt.Fprintf(os.Stderr, "%d requests can be re-sent later with: llm-bench resume %s\n", m.Resumable, f.ID)
	}
	fmt.Fprintln(os.Stderr, "Open the dashboard with: llm-bench serve")
	if f.Status == bench.StatusFailed {
		return runErr
	}
	return nil
}

func resumeCmd(args []string) error {
	fset := flag.NewFlagSet("resume", flag.ExitOnError)
	c := commonFlags(fset)
	pc := pacingFlags(fset)
	_ = fset.Parse(args)
	if fset.NArg() != 1 {
		return errors.New("give one run ID (see the dashboard's Saved runs, or the file names in the results folder)")
	}
	store, err := bench.NewStore(c.results)
	if err != nil {
		return err
	}
	f, err := store.Load(strings.TrimSuffix(filepath.Base(fset.Arg(0)), ".json"))
	if err != nil {
		return err
	}
	profiles, err := c.openProfiles()
	if err != nil {
		return err
	}
	pending, err := bench.Pending(f, profiles.Find)
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		fmt.Fprintln(os.Stderr, "nothing to resume: no errors or unsent requests")
		return nil
	}
	if pc.baseURL == "" {
		pc.baseURL = f.ProviderURL // resume against the same server
	}
	p, err := newProvider(f.Provider, c.ollama, pc)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "re-sending %d requests of %q\n", len(pending), f.Name)
	jobs := make([]bench.Job, len(pending))
	for i, pj := range pending {
		jobs[i] = pj.Job
	}
	f.Status, f.Error, f.Finished = bench.StatusRunning, "", nil
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runErr := bench.RunJobs(ctx, p, f.Settings, jobs, func(st bench.Status) {
		if i := pending[st.Index].Index; i >= 0 {
			f.Results[i] = st.Result
		} else {
			f.Results = append(f.Results, st.Result)
		}
		_ = store.Save(f)
		printStatus(st)
	})
	return finish(store, f, runErr, c.results)
}

func reportCmd(args []string) error {
	fset := flag.NewFlagSet("report", flag.ExitOnError)
	c := commonFlags(fset)
	out := fset.String("o", "llm-bench-report.html", "output file")
	_ = fset.Parse(args)
	store, err := bench.NewStore(c.results)
	if err != nil {
		return err
	}
	ids := fset.Args()
	if len(ids) == 0 {
		list, err := store.List()
		if err != nil {
			return err
		}
		for _, m := range list {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return fmt.Errorf("no runs in %s", c.results)
	}
	var runs []*bench.RunFile
	for _, id := range ids {
		f, err := store.Load(strings.TrimSuffix(filepath.Base(id), ".json"))
		if err != nil {
			return fmt.Errorf("run %s: %w", id, err)
		}
		runs = append(runs, f)
	}
	var cats []bench.Category
	var names map[string]string
	if profiles, err := c.openProfiles(); err == nil {
		cats, names = profiles.AllCategories(), profiles.Names()
	}
	html, err := report.Build(llmbench.Web(), runs, cats, names, time.Now())
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, html, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d runs, %d KB) — open it in any browser, no server needed\n", *out, len(runs), len(html)/1024)
	return nil
}

func models(args []string) error {
	fset := flag.NewFlagSet("models", flag.ExitOnError)
	c := commonFlags(fset)
	prov := fset.String("provider", "ollama", "provider name (see \"llm-bench providers\")")
	free := fset.Bool("free", false, "only free models (OpenRouter)")
	baseURL := fset.String("base-url", "", "OpenAI-compatible providers: server address")
	_ = fset.Parse(args)
	var p provider.Provider
	switch *prov {
	case "ollama":
		p = provider.NewOllama(c.ollama)
	case "openrouter":
		p = provider.NewOpenRouter(provider.OpenRouterOptions{APIKey: os.Getenv("OPENROUTER_API_KEY"), BaseURL: os.Getenv("OPENROUTER_BASE_URL")})
	default:
		preset, ok := provider.LookupPreset(*prov)
		if !ok {
			return fmt.Errorf("unknown provider %q (run \"llm-bench providers\")", *prov)
		}
		op, err := provider.NewOpenAI(provider.OpenAIOptions{Preset: preset, BaseURL: *baseURL, APIKey: os.Getenv(preset.KeyEnv)})
		if err != nil {
			return err
		}
		p = op
	}
	list, err := p.Models(context.Background())
	if err != nil {
		return err
	}
	n := 0
	for _, m := range list {
		if *free && !m.Free {
			continue
		}
		n++
		fmt.Printf("%-50s thinking=%-9s ctx=%d\n", m.ID, m.Reasoning, m.ContextLength)
	}
	fmt.Fprintf(os.Stderr, "%d models\n", n)
	return nil
}

func importCmd(args []string) error {
	fset := flag.NewFlagSet("import", flag.ExitOnError)
	c := commonFlags(fset)
	_ = fset.Parse(args)
	if fset.NArg() == 0 {
		return errors.New("give one or more JSON files to import")
	}
	levels, _ := bench.ParseLevels("all")
	all, err := bench.LoadLevels(c.taskFS(), levels)
	if err != nil {
		return err
	}
	byID := map[string]bench.Task{}
	for _, t := range all {
		byID[t.ID] = t
	}
	store, err := bench.NewStore(c.results)
	if err != nil {
		return err
	}
	for _, path := range fset.Args() {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		f, err := bench.Import(data, name, byID, time.Now())
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		time.Sleep(time.Millisecond) // keep IDs distinct when importing many files at once
		if err := store.Save(f); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "imported %s → %s (%d results)\n", path, f.ID, len(f.Results))
	}
	return nil
}
