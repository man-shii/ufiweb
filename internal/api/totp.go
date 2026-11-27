package api

import (
	"net/http"

	"ufiweb/internal/auth"
)

func (s *Server) totpHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if s.cfg.TOTPSecret == "" {
		s.cfg.TOTPSecret = auth.GenerateTOTPSecret()
		_ = s.cfg.Save()
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": s.cfg.TOTPEnabled,
			"secret":  s.cfg.TOTPSecret,
			"uri":     auth.TOTPURI(s.cfg.TOTPSecret, "UFIWeb", "admin"),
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
		Enabled bool   `json:"enabled"`
		Code    string `json:"code"`
	}
	if err := decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	counter, ok := auth.TOTPCounter(s.cfg.TOTPSecret, b.Code)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid code")
		return
	}
	s.cfg.TOTPLast = counter
	resp := map[string]any{"ok": true, "enabled": b.Enabled}
	if b.Enabled && !s.cfg.TOTPEnabled {
		codes := auth.GenerateRecoveryCodes(8)
		hashes := make([]string, 0, len(codes))
		for _, c := range codes {
			hashes = append(hashes, auth.HashRecovery(c))
		}
		s.cfg.TOTPRecovery = hashes
		resp["recovery_codes"] = codes
	}
	if !b.Enabled {
		s.cfg.TOTPRecovery = nil
		s.cfg.TOTPLast = 0
	}
	s.cfg.TOTPEnabled = b.Enabled
	if err := s.cfg.Save(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	audit("totp_change", "enabled="+boolStr(b.Enabled), true)
	writeJSON(w, http.StatusOK, resp)
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func (s *Server) totpRecoveryHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		Code string `json:"code"`
	}
	if err := decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	counter, ok := auth.TOTPCounter(s.cfg.TOTPSecret, b.Code)
	if !ok || !s.cfg.TOTPEnabled || counter <= s.cfg.TOTPLast {
		writeErr(w, http.StatusBadRequest, "valid unused code required")
		return
	}
	codes := auth.GenerateRecoveryCodes(8)
	hashes := make([]string, 0, len(codes))
	for _, c := range codes {
		hashes = append(hashes, auth.HashRecovery(c))
	}
	s.cfg.TOTPRecovery = hashes
	s.cfg.TOTPLast = counter
	if err := s.cfg.Save(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	audit("totp_recovery_regen", "", true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "recovery_codes": codes})
}
