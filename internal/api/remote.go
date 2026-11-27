package api

import (
	"net/http"
	"os"
	"os/exec"

	"ufiweb/internal/remote"
)

func (s *Server) remoteKeygen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	_ = os.RemoveAll("/etc/ufiweb/remote")
	pub, err := remote.EnsureKey()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = exec.Command("systemctl", "try-restart", "ufiweb-remote").Run()
	writeJSON(w, http.StatusOK, map[string]string{"pubkey": pub})
}

func (s *Server) remoteHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		c := remote.Load()
		pub, _ := remote.EnsureKey()
		active := exec.Command("systemctl", "is-active", "ufiweb-remote").Run() == nil
		writeJSON(w, http.StatusOK, map[string]any{
			"config":  c,
			"pubkey":  pub,
			"active":  active,
			"service": "ufiweb-remote",
		})
	case http.MethodPost:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var c remote.Config
		if err := decode(r, &c); err != nil {
			writeErr(w, http.StatusBadRequest, "json")
			return
		}
		if err := remote.Save(c); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if c.Enabled {
			if _, err := remote.EnsureKey(); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			_ = exec.Command("systemctl", "enable", "ufiweb-remote").Run()
			if out, err := exec.Command("systemctl", "restart", "ufiweb-remote").CombinedOutput(); err != nil {
				writeErr(w, http.StatusBadGateway, "systemctl: "+string(out))
				return
			}
		} else {
			_ = exec.Command("systemctl", "disable", "--now", "ufiweb-remote").Run()
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}
