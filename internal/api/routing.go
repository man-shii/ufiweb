package api

import (
	"net/http"
	"os"

	"ufiweb/internal/routing"
)

func (s *Server) routingHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"config": routing.Load(),
			"status": routing.Status(),
		})
	case http.MethodPost:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var c routing.Config
		if err := decode(r, &c); err != nil {
			writeErr(w, http.StatusBadRequest, "json")
			return
		}
		if err := routing.Save(c); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := routing.Apply(c); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func (s *Server) routingDiagnose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	if err := decode(r, &b); err != nil || b.Host == "" {
		writeErr(w, http.StatusBadRequest, "host required")
		return
	}
	if b.Port == 0 {
		b.Port = 443
	}
	writeJSON(w, http.StatusOK, routing.Diagnose(b.Host, b.Port))
}

func (s *Server) ledHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		LED string `json:"led"` // red|green|blue
		On  bool   `json:"on"`
	}
	if err := decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	name := map[string]string{"red": "red:os", "green": "green:internet", "blue": "blue:wifi"}[b.LED]
	if name == "" {
		writeErr(w, http.StatusBadRequest, "unknown led")
		return
	}
	val := "0"
	if b.On {
		val = "1"
	}
	if err := writeSysLED(name, val); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func writeSysLED(name, val string) error {
	return writeFile("/sys/class/leds/"+name+"/brightness", val)
}

func writeFile(path, val string) error {
	return os.WriteFile(path, []byte(val), 0o644)
}
