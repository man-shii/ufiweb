package api

import (
	"net/http"

	"ufiweb/internal/proxy"
)

func (s *Server) proxyHandlers() (status, config http.HandlerFunc, reload http.HandlerFunc) {
	pm := proxy.New()
	status = func(w http.ResponseWriter, r *http.Request) {
		if !s.authed(r) {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "method")
			return
		}
		writeJSON(w, http.StatusOK, pm.Status())
	}
	config = func(w http.ResponseWriter, r *http.Request) {
		if !s.adminAllowed(r) {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		switch r.Method {
		case http.MethodGet:
			content, err := pm.Get()
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"yaml": content})
		case http.MethodPost:
			if _, ok := s.writeAllowed(r); !ok {
				writeErr(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			var b struct {
				YAML string `json:"yaml"`
			}
			if err := decode(r, &b); err != nil {
				writeErr(w, http.StatusBadRequest, "json")
				return
			}
			if err := pm.Save(b.YAML); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method")
		}
	}
	reload = func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "method")
			return
		}
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if err := pm.Reload(); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
	return
}
