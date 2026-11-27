package api

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"time"
)

var hostRe = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,253}$`)

func (s *Server) toolsHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	var b struct {
		Action string `json:"action"`
		Host   string `json:"host"`
		Count  int    `json:"count"`
	}
	if err := decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if b.Action != "speedtest" && !hostRe.MatchString(b.Host) {
		writeErr(w, http.StatusBadRequest, "bad host")
		return
	}
	run := func(timeout time.Duration, name string, args ...string) string {
		cmd := exec.Command(name, args...)
		done := make(chan struct{})
		var out []byte
		var err error
		go func() {
			out, err = cmd.CombinedOutput()
			close(done)
		}()
		select {
		case <-done:
			if err != nil && len(out) == 0 {
				return "error: " + err.Error()
			}
			return string(out)
		case <-time.After(timeout):
			_ = cmd.Process.Kill()
			return "timeout"
		}
	}
	switch b.Action {
	case "ping":
		if b.Count < 1 || b.Count > 10 {
			b.Count = 4
		}
		writeJSON(w, http.StatusOK, map[string]string{"output": run(20*time.Second, "ping", "-c", itoa(b.Count), "-W", "2", b.Host)})
	case "traceroute":
		writeJSON(w, http.StatusOK, map[string]string{"output": run(30*time.Second, "traceroute", "-n", "-m", "12", b.Host)})
	case "speedtest":
		start := time.Now()
		client := &http.Client{Timeout: 30 * time.Second}
		resp, err := client.Get("https://speed.cloudflare.com/__down?bytes=5000000")
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		defer resp.Body.Close()
		n, _ := io.Copy(io.Discard, resp.Body)
		sec := time.Since(start).Seconds()
		mbps := 0.0
		if sec > 0 {
			mbps = float64(n) * 8 / sec / 1e6
		}
		writeJSON(w, http.StatusOK, map[string]any{"bytes": n, "seconds": sec, "mbps": mbps})
	default:
		writeErr(w, http.StatusBadRequest, "unknown action")
	}
}

func jsonMarshalIndent(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return string(b), err
}

var _ = net.IPv4len
