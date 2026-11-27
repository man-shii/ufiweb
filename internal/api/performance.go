package api

import (
	"net/http"

	"ufiweb/internal/netcfg"
)

func (s *Server) performanceHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{
			"governor":  netcfg.CurrentGovernor(),
			"available": netcfg.AvailableGovernors(),
			"temp":      netcfg.CPUTemp(),
		})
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
	var b struct {
		Governor string `json:"governor"`
	}
	if err := decode(r, &b); err != nil || b.Governor == "" {
		writeErr(w, http.StatusBadRequest, "governor required")
		return
	}
	valid := false
	for _, g := range netcfg.AvailableGovernors() {
		if g == b.Governor {
			valid = true
		}
	}
	if !valid {
		writeErr(w, http.StatusBadRequest, "unsupported governor")
		return
	}
	if !netcfg.SetGovernor(b.Governor) {
		writeErr(w, http.StatusInternalServerError, "set failed")
		return
	}
	audit("governor", b.Governor, true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "governor": netcfg.CurrentGovernor()})
}
