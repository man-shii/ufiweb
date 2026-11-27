package api

import (
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"time"
)

const subAutoPath = "/etc/ufiweb/subscription.json"

type subAutoConfig struct {
	Enabled   bool   `json:"enabled"`
	URL       string `json:"url"`
	Hours     int    `json:"hours"`
	LastOK    int64  `json:"last_ok"`
	LastError string `json:"last_error"`
}

var subAutoMu sync.Mutex

func loadSubAuto() subAutoConfig {
	c := subAutoConfig{Hours: 6}
	if b, err := os.ReadFile(subAutoPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Hours < 1 {
		c.Hours = 6
	}
	return c
}

func saveSubAuto(c subAutoConfig) {
	b, _ := json.MarshalIndent(c, "", "  ")
	_ = os.WriteFile(subAutoPath, b, 0o600)
}

func refreshSubscription(c subAutoConfig) subAutoConfig {
	if !c.Enabled || c.URL == "" {
		return c
	}
	subAutoMu.Lock()
	defer subAutoMu.Unlock()
	if _, err := fetchSubscription(c.URL); err != nil {
		c.LastError = err.Error()
	} else {
		c.LastError = ""
		c.LastOK = time.Now().Unix()
	}
	saveSubAuto(c)
	return c
}

func SubscriptionAutoLoop() {
	for {
		c := loadSubAuto()
		if c.Enabled && c.URL != "" && time.Since(time.Unix(c.LastOK, 0)) >= time.Duration(c.Hours)*time.Hour {
			refreshSubscription(c)
		}
		time.Sleep(5 * time.Minute)
	}
}

func (s *Server) subscriptionAutoHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, loadSubAuto())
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
	var c subAutoConfig
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if c.Hours < 1 {
		c.Hours = 6
	}
	c.LastError = ""
	saveSubAuto(c)
	if c.Enabled && c.URL != "" {
		c = refreshSubscription(c)
	}
	writeJSON(w, http.StatusOK, c)
}
