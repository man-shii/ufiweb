package api

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ufiweb/internal/ducky"
)

const lootPath = "/var/lib/ufiweb/loot/loot.bin"
const attackModePending = "/var/lib/ufiweb/state/attackmode.pending"

type payloadBody struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	Source  string `json:"source"`
}

func (s *Server) payloadsHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodGet {
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "csrf")
			return
		}
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.payloads.List()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var b payloadBody
		if err := decode(r, &b); err != nil {
			writeErr(w, http.StatusBadRequest, "json")
			return
		}
		if err := s.payloads.Save(b.Name, b.Content); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func (s *Server) payloadHandler(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/ducky/payloads/")
	if name == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		content, err := s.payloads.Get(name)
		if err != nil {
			writeErr(w, http.StatusNotFound, "not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"name": name, "content": content})
	case http.MethodPut:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var b payloadBody
		if err := decode(r, &b); err != nil {
			writeErr(w, http.StatusBadRequest, "json")
			return
		}
		if err := s.payloads.Save(name, b.Content); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodDelete:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if err := s.payloads.Delete(name); err != nil {
			writeErr(w, http.StatusNotFound, "not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func (s *Server) duckyValidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	var b payloadBody
	if err := decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	stats, err := ducky.Analyze(b.Source)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stats": stats})
}

func (s *Server) duckyRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b payloadBody
	if err := decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	src := b.Source
	label := "inline"
	if b.Name != "" {
		label = b.Name
		content, err := s.payloads.Get(b.Name)
		if err != nil {
			writeErr(w, http.StatusNotFound, "payload not found")
			return
		}
		src = content
	}
	if strings.TrimSpace(src) == "" {
		writeErr(w, http.StatusBadRequest, "empty payload")
		return
	}
	if _, err := os.Stat(s.hidPath); err != nil {
		writeErr(w, http.StatusConflict, "HID not enabled: switch to P2/P3/P4 first")
		return
	}
	hid, err := ducky.OpenHID(s.hidPath)
	if err != nil {
		writeErr(w, http.StatusConflict, "open HID: "+err.Error())
		return
	}
	_ = os.MkdirAll(filepath.Dir(lootPath), 0o755)
	loot, _ := os.Create(lootPath)
	hooks := ducky.Hooks{
		OnLED: func(which string) {
			switch which {
			case "LED_R":
				_ = os.WriteFile("/sys/class/leds/red:os/brightness", []byte("1"), 0o644)
			case "LED_G":
				_ = os.WriteFile("/sys/class/leds/green:internet/brightness", []byte("1"), 0o644)
			case "LED_OFF":
				_ = os.WriteFile("/sys/class/leds/red:os/brightness", []byte("0"), 0o644)
				_ = os.WriteFile("/sys/class/leds/green:internet/brightness", []byte("0"), 0o644)
			}
		},
		OnLog: func(s string) { log.Printf("[ducky] %s", s) },
		OnButtonWait: func() bool {
			select {
			case <-s.button:
				return true
			case <-time.After(30 * time.Second):
				return false
			}
		},
		OnAttackMode: func(mode string) {
			_ = os.WriteFile(attackModePending, []byte(mode+"\n"), 0o644)
			log.Printf("[ducky] ATTACKMODE %s (next boot applies via preset)", mode)
		},
		Exfil: loot,
		OnDone: func(err error) {
			// 等最后一个 HID 报告被主机取走再关闭
			time.Sleep(150 * time.Millisecond)
			_ = hid.Close()
			if loot != nil {
				_ = loot.Close()
			}
			appendDuckyHistory(label, err)
		},
	}
	if err := s.ducky.Start(src, hid, hooks); err != nil {
		_ = hid.Close()
		code := http.StatusBadRequest
		if err.Error() == "busy" {
			code = http.StatusConflict
		}
		writeErr(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (s *Server) duckyStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	stopped := s.ducky.Stop()
	writeJSON(w, http.StatusOK, map[string]bool{"stopped": stopped})
}

func (s *Server) duckyStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	_, hidErr := os.Stat(s.hidPath)
	var loot int64
	if st, err := os.Stat(lootPath); err == nil {
		loot = st.Size()
	}
	pending, _ := os.ReadFile(attackModePending)
	writeJSON(w, http.StatusOK, map[string]any{
		"running":     s.ducky.Running(),
		"last_error":  s.ducky.LastError(),
		"hid_present": hidErr == nil,
		"loot_bytes":  loot,
		"attackmode":  strings.TrimSpace(string(pending)),
	})
}

func (s *Server) duckyButton(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	select {
	case s.button <- struct{}{}:
	default:
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) duckyLoot(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		st, err := os.Stat(lootPath)
		if err != nil || st.Size() == 0 {
			writeErr(w, http.StatusNotFound, "no loot")
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="loot.bin"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeFile(w, r, lootPath)
	case http.MethodDelete:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		_ = os.Remove(lootPath)
		_ = os.Remove(attackModePending)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}
