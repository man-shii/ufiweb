package api

import (
	"net/http"

	"ufiweb/internal/netcfg"
)

func (s *Server) uplinkHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, netcfg.LoadUplink())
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
	var c netcfg.UplinkConfig
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if err := netcfg.SaveUplink(c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
