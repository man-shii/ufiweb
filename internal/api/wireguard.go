package api

import (
	"net/http"

	"ufiweb/internal/proxy"
)

func (s *Server) wireguardHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		c := proxy.LoadWG()
		pub, _ := proxy.PublicFromPrivate(c.PrivateKey)
		writeJSON(w, http.StatusOK, map[string]any{"config": c, "public_key": pub})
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
	var wgc proxy.WireGuard
	if err := decode(r, &wgc); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if err := proxy.SaveWG(wgc); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := wgc.Apply(proxy.New()); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) wireguardKeygen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	priv, pub, err := proxy.GenerateWGKeys()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"private_key": priv, "public_key": pub})
}
