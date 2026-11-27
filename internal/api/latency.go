package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"ufiweb/internal/proxy"
)

const latencyPath = "/var/lib/ufiweb/latency.json"

type latencyPoint struct {
	T     int64  `json:"t"`
	Name  string `json:"name"`
	Delay int    `json:"delay_ms"`
	Error string `json:"error"`
}

type latencyFile struct {
	Items []latencyPoint `json:"items"`
}

var latencyMu sync.Mutex

func loadLatency() latencyFile {
	var f latencyFile
	if b, err := os.ReadFile(latencyPath); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	return f
}

func saveLatency(f latencyFile) {
	if len(f.Items) > 1000 {
		f.Items = f.Items[len(f.Items)-1000:]
	}
	b, _ := json.MarshalIndent(f, "", "  ")
	_ = os.WriteFile(latencyPath, b, 0o600)
}

func testLatencies() []latencyPoint {
	c := proxy.NewClient()
	raw, err := c.Get("/proxies")
	if err != nil {
		return []latencyPoint{{T: time.Now().Unix(), Error: err.Error()}}
	}
	var data struct {
		Proxies map[string]struct {
			Type string `json:"type"`
		} `json:"proxies"`
	}
	_ = json.Unmarshal(raw, &data)
	out := []latencyPoint{}
	for name, p := range data.Proxies {
		if p.Type == "Selector" || p.Type == "URLTest" || p.Type == "Fallback" || p.Type == "LoadBalance" || p.Type == "Direct" || p.Type == "Reject" || p.Type == "Compatible" {
			continue
		}
		path := "/proxies/" + url.PathEscape(name) + "/delay?timeout=3000&url=" + url.QueryEscape("http://www.gstatic.com/generate_204")
		start := time.Now()
		b, err := c.Get(path)
		pt := latencyPoint{T: time.Now().Unix(), Name: name}
		if err != nil {
			pt.Error = err.Error()
		} else {
			var d struct {
				Delay int `json:"delay"`
			}
			_ = json.Unmarshal(b, &d)
			pt.Delay = d.Delay
			if d.Delay == 0 {
				pt.Delay = int(time.Since(start).Milliseconds())
			}
		}
		out = append(out, pt)
		if len(out) >= 30 {
			break
		}
	}
	return out
}

func (s *Server) latencyHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, loadLatency())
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
	pts := testLatencies()
	latencyMu.Lock()
	f := loadLatency()
	f.Items = append(f.Items, pts...)
	saveLatency(f)
	latencyMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"items": pts})
}
