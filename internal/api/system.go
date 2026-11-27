package api

import (
	"os/exec"
	"strconv"
	"strings"
	"time"

	"net/http"

	"ufiweb/internal/status"
)

func (s *Server) systemInfo(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	st := status.Gather(s.version, s.cfg.AdminPassword != "")
	writeJSON(w, http.StatusOK, map[string]any{
		"host":    st.Host,
		"gadget":  st.Gadget,
		"version": st.Version,
		"time":    st.Time,
	})
}

func (s *Server) systemLogs(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	unit := r.URL.Query().Get("unit")
	if unit == "" {
		unit = "ufiweb"
	}
	lines := 200
	if v, err := strconv.Atoi(r.URL.Query().Get("lines")); err == nil && v > 0 && v <= 2000 {
		lines = v
	}
	cmd := exec.Command("journalctl", "-u", unit, "-n", strconv.Itoa(lines), "--no-pager", "-o", "short-iso")
	done := make(chan struct{})
	var out []byte
	var err error
	go func() {
		out, err = cmd.CombinedOutput()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		writeErr(w, http.StatusGatewayTimeout, "journalctl timeout")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, strings.TrimSpace(string(out)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"unit": unit, "lines": strings.Split(strings.TrimSpace(string(out)), "\n")})
}

func (s *Server) systemReboot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		Confirm string `json:"confirm"`
	}
	if err := decode(r, &b); err != nil || b.Confirm != "REBOOT" {
		writeErr(w, http.StatusBadRequest, "confirm must be REBOOT")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = exec.Command("systemctl", "reboot").Run()
	}()
}
