package server

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"llm-bench/internal/bench"
	"llm-bench/internal/provider"
)

// Event is pushed to dashboard clients while a run progresses.
type Event struct {
	Type   string        `json:"type"` // "progress" or "status"
	RunID  string        `json:"run_id"`
	Done   int           `json:"done"`
	Total  int           `json:"total"`
	Status string        `json:"status"`
	Error  string        `json:"error,omitempty"`
	Result *bench.Result `json:"result,omitempty"`
	// On "status" events: errors in the run and requests a resume would send.
	Errors    int `json:"errors,omitempty"`
	Resumable int `json:"resumable,omitempty"`
}

// Manager runs one benchmark at a time (a local GPU runs one model at a time anyway).
type Manager struct {
	store *bench.Store
	log   *slog.Logger

	mu     sync.Mutex
	active *activeRun
	subs   map[chan Event]bool
}

type activeRun struct {
	file   *bench.RunFile
	cancel context.CancelFunc
	done   chan struct{}
}

// ErrBusy is returned when a run is already in progress.
var ErrBusy = errors.New("a benchmark is already running")

// NewManager returns a Manager saving into store.
func NewManager(store *bench.Store, log *slog.Logger) *Manager {
	return &Manager{store: store, log: log, subs: map[chan Event]bool{}}
}

// Start begins a new run in the background and returns its file.
// taskSets are the fingerprints of the task sets used (Profiles.Fingerprints).
func (m *Manager) Start(p provider.Provider, name string, s bench.Settings, tasks []bench.Task, taskSets map[string]string) (*bench.RunFile, error) {
	m.mu.Lock()
	busy := m.active != nil
	m.mu.Unlock()
	if busy { // say so before the model lookup below, which can take seconds (launch checks again)
		return nil, ErrBusy
	}
	now := time.Now()
	f := &bench.RunFile{Version: 1, ID: bench.NewID(now), Name: name, Created: now, Status: bench.StatusRunning,
		Provider: p.Name(), Settings: s, Total: s.Requests(len(tasks)), Tasks: bench.TaskInfos(tasks), Results: []bench.Result{},
		SystemPrompts: bench.SystemPromptsOf(tasks)}
	if f.Name == "" {
		f.Name = p.Name() + " · " + now.Format("Jan 2 15:04")
	}
	f.RecordEnvironment(context.Background(), p, taskSets)
	if bu, ok := p.(interface{ BaseURL() string }); ok {
		f.ProviderURL = bu.BaseURL()
	}
	jobs := bench.Jobs(s, tasks)
	return m.launch(p, f, jobs, func(_ int, r bench.Result) { f.Results = append(f.Results, r) })
}

// Resume re-sends a saved run's failed and unsent requests, updating the same
// run file: failed results are replaced, unsent ones added.
func (m *Manager) Resume(p provider.Provider, f *bench.RunFile, pending []bench.PendingJob) (*bench.RunFile, error) {
	jobs := make([]bench.Job, len(pending))
	for i, pj := range pending {
		jobs[i] = pj.Job
	}
	f.Status, f.Error, f.Finished = bench.StatusRunning, "", nil
	return m.launch(p, f, jobs, func(i int, r bench.Result) {
		if pending[i].Index >= 0 && pending[i].Index < len(f.Results) {
			f.Results[pending[i].Index] = r
			return
		}
		f.Results = append(f.Results, r)
		pending[i].Index = len(f.Results) - 1
	})
}

// launch saves f, then runs jobs in the background; place stores each result
// (called with the manager lock held).
func (m *Manager) launch(p provider.Provider, f *bench.RunFile, jobs []bench.Job, place func(i int, r bench.Result)) (*bench.RunFile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != nil {
		return nil, ErrBusy
	}
	if err := m.store.Save(f); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	ar := &activeRun{file: f, cancel: cancel, done: make(chan struct{})}
	m.active = ar
	go m.run(ctx, ar, p, jobs, place)
	return snapshot(f), nil
}

func (m *Manager) run(ctx context.Context, ar *activeRun, p provider.Provider, jobs []bench.Job, place func(int, bench.Result)) {
	defer close(ar.done)
	err := bench.RunJobs(ctx, p, ar.file.Settings, jobs, func(st bench.Status) {
		m.mu.Lock()
		place(st.Index, st.Result)
		if err := m.store.Save(ar.file); err != nil {
			m.log.Error("saving run", "error", err)
		}
		r := st.Result
		ev := Event{Type: "progress", RunID: ar.file.ID, Done: st.Done, Total: st.Total, Status: bench.StatusRunning, Result: &r}
		m.mu.Unlock()
		m.broadcast(ev)
	})

	m.mu.Lock()
	now := time.Now()
	f := ar.file
	f.Finished = &now
	switch {
	case err == nil:
		f.Status = bench.StatusDone
	case errors.Is(err, context.Canceled):
		f.Status = bench.StatusCancelled
	default:
		f.Status, f.Error = bench.StatusFailed, err.Error()
	}
	if serr := m.store.Save(f); serr != nil {
		m.log.Error("saving run", "error", serr)
	}
	meta := f.Meta()
	ev := Event{Type: "status", RunID: f.ID, Done: len(f.Results), Total: f.Total, Status: f.Status, Error: f.Error,
		Errors: meta.Errors, Resumable: meta.Resumable}
	m.active = nil
	m.mu.Unlock()
	m.broadcast(ev)
	m.log.Info("run finished", "id", f.ID, "status", f.Status, "results", len(f.Results), "errors", meta.Errors)
}

// Cancel stops the active run if its ID matches.
func (m *Manager) Cancel(id string) bool {
	m.mu.Lock()
	ar := m.active
	m.mu.Unlock()
	if ar == nil || ar.file.ID != id {
		return false
	}
	ar.cancel()
	<-ar.done
	return true
}

// Active returns a copy of the running run, or nil.
func (m *Manager) Active() *bench.RunFile {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil {
		return nil
	}
	return snapshot(m.active.file)
}

// Shutdown cancels any active run and waits for it to be saved.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	ar := m.active
	m.mu.Unlock()
	if ar != nil {
		ar.cancel()
		<-ar.done
	}
}

func snapshot(f *bench.RunFile) *bench.RunFile {
	c := *f
	c.Results = append([]bench.Result(nil), f.Results...)
	return &c
}

func (m *Manager) subscribe() chan Event {
	ch := make(chan Event, 256)
	m.mu.Lock()
	m.subs[ch] = true
	m.mu.Unlock()
	return ch
}

func (m *Manager) unsubscribe(ch chan Event) {
	m.mu.Lock()
	delete(m.subs, ch)
	m.mu.Unlock()
}

func (m *Manager) broadcast(ev Event) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for ch := range m.subs {
		select {
		case ch <- ev:
		default: // slow client: drop; it re-syncs from /api/runs
		}
	}
}
