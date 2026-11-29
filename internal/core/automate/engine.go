package automate

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pallab-js/lantern/internal/core/rawhttp"
	"github.com/pallab-js/lantern/internal/core/store"
)

// ErrCancelled is returned by Wait when the run was cancelled.
var ErrCancelled = errors.New("automate: cancelled")

// Strategy names.
const (
	StrategySequential = "sequential"
	StrategyParallel   = "parallel"
	StrategyMatrix     = "matrix"
)

// Config is a fuzzer run configuration.
type Config struct {
	Host        string
	Port        string
	TLS         bool
	Template    []byte
	Strategy    string
	Payload     PayloadConfig
	Concurrency int
	DelayMs     int
	MatchRegex  string
}

// Progress is reported after each completed request.
type Progress struct {
	TaskID int64 `json:"taskId"`
	Done   int   `json:"done"`
	Total  int   `json:"total"`
}

// Result is the final outcome of a run.
type Result struct {
	TaskID int64 `json:"taskId"`
	Total  int   `json:"total"`
	Done   int   `json:"done"`
}

// Engine builds and starts automate runs.
type Engine struct{}

type control struct {
	mu        sync.Mutex
	cond      *sync.Cond
	paused    bool
	cancelled bool
}

func newControl() *control {
	c := &control{}
	c.cond = sync.NewCond(&c.mu)
	return c
}

func (c *control) Pause() {
	c.mu.Lock()
	c.paused = true
	c.mu.Unlock()
}

func (c *control) Resume() {
	c.mu.Lock()
	c.paused = false
	c.cond.Broadcast()
	c.mu.Unlock()
}

func (c *control) Cancel() {
	c.mu.Lock()
	c.cancelled = true
	c.paused = false
	c.cond.Broadcast()
	c.mu.Unlock()
}

func (c *control) wait() error {
	c.mu.Lock()
	for c.paused && !c.cancelled {
		c.cond.Wait()
	}
	cancelled := c.cancelled
	c.mu.Unlock()
	if cancelled {
		return ErrCancelled
	}
	return nil
}

// Runner is a live automate run.
type Runner struct {
	engine  *Engine
	store   *store.Store
	cfg     Config
	ctrl    *control
	taskID  int64
	total   int
	done    int64
	onProg  func(Progress)
	wg      sync.WaitGroup
	err     error
	started bool
}

// Start creates a task and launches the worker pool. It returns immediately;
// call Wait to block until completion.
func (e *Engine) Start(ctx context.Context, st *store.Store, cfg Config, onProgress func(Progress)) (*Runner, error) {
	names := Placeholders(cfg.Template)
	cases, err := cfg.Payload.Cases(names)
	if err != nil {
		return nil, err
	}
	taskID, err := st.CreateAutomateTask(0)
	if err != nil {
		return nil, err
	}
	r := &Runner{
		engine: e, store: st, cfg: cfg, ctrl: newControl(),
		taskID: taskID, total: len(cases), onProg: onProgress,
	}
	r.started = true

	workers := cfg.Concurrency
	if workers <= 0 || cfg.Strategy == StrategySequential {
		workers = 1
	}

	jobs := make(chan map[string]string)
	var match *regexp.Regexp
	if cfg.MatchRegex != "" {
		match, _ = regexp.Compile(cfg.MatchRegex)
	}

	for i := 0; i < workers; i++ {
		r.wg.Add(1)
		go r.worker(ctx, jobs, match)
	}

	go func() {
		defer close(jobs)
		for _, c := range cases {
			if ctx.Err() != nil {
				r.ctrl.Cancel()
				return
			}
			select {
			case jobs <- c:
			case <-ctx.Done():
				r.ctrl.Cancel()
				return
			}
		}
	}()

	return r, nil
}

func (r *Runner) worker(ctx context.Context, jobs <-chan map[string]string, match *regexp.Regexp) {
	defer r.wg.Done()
	for c := range jobs {
		if err := r.ctrl.wait(); err != nil {
			return
		}
		if r.cfg.DelayMs > 0 {
			select {
			case <-time.After(time.Duration(r.cfg.DelayMs) * time.Millisecond):
			case <-ctx.Done():
				return
			}
		}
		raw := Render(r.cfg.Template, c)
		res, err := rawhttp.Send(ctx, rawhttp.Target{
			Host: r.cfg.Host, Port: r.cfg.Port, TLS: r.cfg.TLS,
		}, raw, rawhttp.Options{AutoContentLength: true, Timeout: 30 * time.Second})
		if err != nil {
			continue
		}
		method, path := requestLine(raw)
		now := time.Now().UnixMilli()
		reqID, err := r.store.InsertRequest(store.NewRequest{
			Source: "automate", TLS: r.cfg.TLS, Host: r.cfg.Host,
			Port: atoiOr(r.cfg.Port, 80), Method: method, Path: path,
			HTTPVer: "HTTP/1.1", Raw: raw, CreatedMs: now,
		})
		if err != nil {
			continue
		}
		_ = r.store.InsertResponse(store.NewResponse{
			RequestID: reqID, Code: statusCode(res.RespRaw), Raw: res.RespRaw,
			RoundtripMs: int(res.Roundtrip.Milliseconds()), CreatedMs: time.Now().UnixMilli(),
		})
		payloads, _ := json.Marshal(c)
		_ = r.store.InsertAutomateResult(store.AutomateResult{
			TaskID: r.taskID, RequestID: reqID, Payloads: string(payloads),
			Code: statusCode(res.RespRaw), Length: len(res.RespRaw),
			RoundtripMs: int(res.Roundtrip.Milliseconds()),
			Matched:     match != nil && match.Match(res.RespRaw),
		})
		n := int(atomic.AddInt64(&r.done, 1))
		if r.onProg != nil {
			r.onProg(Progress{TaskID: r.taskID, Done: n, Total: r.total})
		}
	}
}

// Wait blocks until all workers finish and finalizes the task.
func (r *Runner) Wait() error {
	r.wg.Wait()
	state := "finished"
	if r.ctrl.cancelledNow() {
		state = "cancelled"
		r.err = ErrCancelled
	}
	_ = r.store.FinishAutomateTask(r.taskID, state)
	return r.err
}

func (r *Runner) Pause()  { r.ctrl.Pause() }
func (r *Runner) Resume() { r.ctrl.Resume() }
func (r *Runner) Cancel() { r.ctrl.Cancel() }
func (r *Runner) TaskID() int64 { return r.taskID }

func (c *control) cancelledNow() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cancelled
}

func statusCode(resp []byte) int {
	line := resp
	if i := strings.IndexByte(string(resp), '\n'); i >= 0 {
		line = resp[:i]
	}
	parts := strings.SplitN(strings.TrimRight(string(line), "\r"), " ", 3)
	if len(parts) < 2 {
		return 0
	}
	var code int
	for _, ch := range parts[1] {
		if ch < '0' || ch > '9' {
			return 0
		}
		code = code*10 + int(ch-'0')
	}
	return code
}

func requestLine(raw []byte) (method, path string) {
	line := raw
	if i := strings.IndexByte(string(raw), '\n'); i >= 0 {
		line = raw[:i]
	}
	parts := strings.SplitN(strings.TrimRight(string(line), "\r"), " ", 3)
	if len(parts) >= 2 {
		return parts[0], parts[1]
	}
	return "GET", "/"
}

func atoiOr(s string, def int) int {
	n := 0
	if s == "" {
		return def
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return def
		}
		n = n*10 + int(ch-'0')
	}
	return n
}