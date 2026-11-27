package api

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"ufiweb/internal/ducky"
	"ufiweb/internal/payloads"
)

const autoConfigPath = "/etc/ufiweb/ducky-auto.json"

type autoConfig struct {
	Enabled  bool   `json:"enabled"`
	Payload  string `json:"payload"`
	DelayMS  int    `json:"delay_ms"`
	Schedule string `json:"schedule"`
}

type autoRunner struct {
	runner   *ducky.Runner
	payloads *payloads.Store
	hid      string

	mu       sync.Mutex
	cfg      autoConfig
	present  bool
	running  bool
	lastErr  string
	lastRun  int64
	lastName string
	attempts int
	retryAt  time.Time
	lastSlot string
}

func newAuto(r *ducky.Runner, p *payloads.Store, hid string) *autoRunner {
	a := &autoRunner{runner: r, payloads: p, hid: hid}
	if b, err := os.ReadFile(autoConfigPath); err == nil {
		_ = json.Unmarshal(b, &a.cfg)
	}
	return a
}

func (a *autoRunner) Loop() {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for range t.C {
		a.tick()
	}
}

func (a *autoRunner) tick() {
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	if !cfg.Enabled || cfg.Payload == "" {
		a.mu.Lock()
		a.present = false
		a.mu.Unlock()
		return
	}
	if _, err := os.Stat(a.hid); err != nil {
		a.mu.Lock()
		a.present = false
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	if a.running {
		a.mu.Unlock()
		return
	}
	cronDue := false
	if cfg.Schedule != "" {
		if spec, err := parseCron(cfg.Schedule); err == nil && spec.Match(time.Now()) {
			slot := time.Now().Format("200601021504")
			if a.lastSlot != slot {
				a.lastSlot = slot
				cronDue = true
			}
		}
	}
	if !cronDue && a.present {
		a.mu.Unlock()
		return
	}
	if time.Now().Before(a.retryAt) {
		a.mu.Unlock()
		return
	}
	a.present = true
	a.mu.Unlock()

	if a.runner.Running() {
		a.mu.Lock()
		a.present = false
		a.mu.Unlock()
		return
	}
	src, err := a.payloads.Get(cfg.Payload)
	if err != nil {
		a.mu.Lock()
		a.lastErr = err.Error()
		a.mu.Unlock()
		return
	}
	d := time.Duration(cfg.DelayMS) * time.Millisecond
	if d < 0 {
		d = 0
	}
	if d > 60*time.Second {
		d = 60 * time.Second
	}
	time.Sleep(d)
	hid, err := ducky.OpenHID(a.hid)
	if err != nil {
		a.mu.Lock()
		a.lastErr = err.Error()
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	a.running = true
	a.lastErr = ""
	a.lastName = cfg.Payload
	a.mu.Unlock()
	hooks := ducky.Hooks{OnDone: func(e error) {
		time.Sleep(150 * time.Millisecond)
		_ = hid.Close()
		a.mu.Lock()
		a.running = false
		a.lastRun = time.Now().Unix()
		if e != nil {
			a.lastErr = e.Error()
			a.attempts++
			if a.attempts <= 3 {
				a.present = false
				a.retryAt = time.Now().Add(30 * time.Second)
			}
		} else {
			a.attempts = 0
			a.retryAt = time.Time{}
		}
		a.mu.Unlock()
		appendDuckyHistory(cfg.Payload, e)
	}}
	if err := a.runner.Start(src, hid, hooks); err != nil {
		_ = hid.Close()
		a.mu.Lock()
		a.running = false
		a.lastErr = err.Error()
		a.attempts++
		if a.attempts <= 3 {
			a.present = false
			a.retryAt = time.Now().Add(30 * time.Second)
		}
		a.mu.Unlock()
		appendDuckyHistory(cfg.Payload, err)
	}
}

func (a *autoRunner) Config() autoConfig {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func (a *autoRunner) Save(c autoConfig) error {
	b, _ := json.Marshal(c)
	if err := os.MkdirAll("/etc/ufiweb", 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(autoConfigPath, b, 0o644); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = c
	a.present = false
	a.attempts = 0
	a.retryAt = time.Time{}
	a.lastSlot = ""
	a.mu.Unlock()
	return nil
}

func (a *autoRunner) Status() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := os.Stat(a.hid)
	return map[string]any{
		"config":      a.cfg,
		"hid_present": err == nil,
		"running":     a.running,
		"last_error":  a.lastErr,
		"last_run":    a.lastRun,
		"payload":     a.lastName,
		"attempts":    a.attempts,
		"next_slot":   a.lastSlot,
	}
}

func (s *Server) duckyAuto(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, s.auto.Status())
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var c autoConfig
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if c.Enabled {
		if c.Payload == "" {
			writeErr(w, http.StatusBadRequest, "payload required")
			return
		}
		if _, err := s.payloads.Get(c.Payload); err != nil {
			writeErr(w, http.StatusBadRequest, "payload not found")
			return
		}
	}
	if c.DelayMS < 0 {
		c.DelayMS = 0
	}
	if c.DelayMS > 60000 {
		c.DelayMS = 60000
	}
	if strings.TrimSpace(c.Schedule) != "" {
		if _, err := parseCron(c.Schedule); err != nil {
			writeErr(w, http.StatusBadRequest, "bad cron: "+err.Error())
			return
		}
	}
	if err := s.auto.Save(c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.auto.Status())
}
