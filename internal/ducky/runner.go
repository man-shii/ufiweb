package ducky

import (
	"errors"
	"io"
	"sync"
	"time"
)

type Stats struct {
	Keys        int      `json:"keys"`
	Mouse       int      `json:"mouse"`
	DurationMS  int64    `json:"duration_ms"`
	AttackModes []string `json:"attack_modes"`
	LEDs        []string `json:"leds"`
}

// Analyze 干跑并统计按键数/耗时，不产生任何真实输入。
func Analyze(src string) (Stats, error) {
	nodes, funcs, err := Parse(src)
	if err != nil {
		return Stats{}, err
	}
	rec := &Recorder{}
	e := New(rec)
	e.SetFunctions(funcs)
	var total time.Duration
	e.Sleep = func(d time.Duration) { total += d }
	var st Stats
	e.OnAttackMode = func(m string) { st.AttackModes = append(st.AttackModes, m) }
	e.OnLED = func(l string) { st.LEDs = append(st.LEDs, l) }
	if err := e.Run(nodes); err != nil {
		return Stats{}, err
	}
	for _, ev := range rec.Events {
		switch ev.Kind {
		case "press", "down", "up":
			st.Keys++
		case "mouse":
			st.Mouse++
		}
	}
	st.DurationMS = total.Milliseconds()
	return st, nil
}

type Hooks struct {
	OnAttackMode func(string)
	OnLED        func(string)
	OnDone       func(error)
	OnButtonWait func() bool
	OnLog        func(string)
	Exfil        io.Writer
}

type Runner struct {
	mu      sync.Mutex
	exec    *Exec
	running bool
	lastErr error
}

func NewRunner() *Runner { return &Runner{} }

func (r *Runner) Start(src string, w Writer, hooks Hooks) error {
	nodes, funcs, err := Parse(src)
	if err != nil {
		return err
	}
	e := New(w)
	e.SetFunctions(funcs)
	e.OnAttackMode = hooks.OnAttackMode
	e.OnLED = hooks.OnLED
	e.OnButtonWait = hooks.OnButtonWait
	e.OnLog = hooks.OnLog
	e.Exfil = hooks.Exfil

	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return errors.New("busy")
	}
	r.exec = e
	r.running = true
	r.lastErr = nil
	r.mu.Unlock()

	go func() {
		err := e.Run(nodes)
		r.mu.Lock()
		r.running = false
		r.lastErr = err
		r.mu.Unlock()
		if hooks.OnDone != nil {
			hooks.OnDone(err)
		}
	}()
	return nil
}

func (r *Runner) Stop() bool {
	r.mu.Lock()
	e := r.exec
	running := r.running
	r.mu.Unlock()
	if e != nil && running {
		e.StopExec()
		return true
	}
	return false
}

func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

func (r *Runner) LastError() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lastErr == nil {
		return ""
	}
	return r.lastErr.Error()
}
