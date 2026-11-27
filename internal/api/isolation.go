package api

import (
	"net/http"

	"ufiweb/internal/netcfg"
)

func (s *Server) isolationHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, netcfg.LoadIsolation())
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
	var c netcfg.IsolationConfig
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if err := netcfg.SaveIsolation(c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	audit("ap_isolation", boolStr(c.Enabled), true)
	writeJSON(w, http.StatusOK, c)
}
