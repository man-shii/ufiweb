package api

import (
	"crypto/rand"
	"net/http"
	"os"
	"strings"

	"ufiweb/internal/netcfg"
)

func (s *Server) wifiScan(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	aps, err := netcfg.Scan()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": aps})
}

func (s *Server) wifiStatus(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	saved, _ := netcfg.Saved()
	writeJSON(w, http.StatusOK, map[string]any{
		"status": netcfg.Status(),
		"saved":  saved,
	})
}

func (s *Server) wifiConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		SSID     string `json:"ssid"`
		Password string `json:"password"`
		Uplink   bool   `json:"uplink"`
	}
	if err := decode(r, &b); err != nil || b.SSID == "" {
		writeErr(w, http.StatusBadRequest, "ssid required")
		return
	}
	var err error
	if b.Uplink {
		err = netcfg.ConnectUplink(b.SSID, b.Password)
	} else {
		err = netcfg.Connect(b.SSID, b.Password)
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) wifiDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := netcfg.Disconnect(); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func apCredentials() (string, string) {
	const etc = "/etc/ufiweb"
	ssid := ""
	if b, err := os.ReadFile(etc + "/ap.ssid"); err == nil {
		ssid = strings.TrimSpace(string(b))
	}
	if ssid == "" {
		ssid = "UFIWeb-0000"
		if b, err := os.ReadFile("/sys/class/net/wlan0/address"); err == nil {
			mac := strings.ReplaceAll(strings.TrimSpace(string(b)), ":", "")
			if len(mac) >= 4 {
				ssid = "UFIWeb-" + strings.ToUpper(mac[len(mac)-4:])
			}
		}
	}
	pass := ""
	if b, err := os.ReadFile(etc + "/ap.pass"); err == nil {
		pass = strings.TrimSpace(string(b))
	}
	if pass == "" {
		const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
		buf := make([]byte, 12)
		if _, err := rand.Read(buf); err == nil {
			for i := range buf {
				buf[i] = alphabet[int(buf[i])%len(alphabet)]
			}
			pass = string(buf)
			_ = os.MkdirAll(etc, 0o755)
			_ = os.WriteFile(etc+"/ap.pass", []byte(pass+"\n"), 0o600)
		}
	}
	return ssid, pass
}

func (s *Server) wifiAP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if !s.adminAllowed(r) {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		ssid, pass := apCredentials()
		writeJSON(w, http.StatusOK, map[string]any{"ssid": ssid, "password": pass, "addr": "192.168.4.1"})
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
		Action string `json:"action"`
	}
	if err := decode(r, &b); err != nil || (b.Action != "start" && b.Action != "stop") {
		writeErr(w, http.StatusBadRequest, "action must be start|stop")
		return
	}
	if err := netcfg.APControl(b.Action); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) cellularStatus(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	apns, _ := netcfg.APNs()
	writeJSON(w, http.StatusOK, map[string]any{
		"modem": netcfg.Modem(),
		"apns":  apns,
	})
}

func (s *Server) cellularAPNSet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		Name string `json:"name"`
		APN  string `json:"apn"`
		User string `json:"user"`
		Pass string `json:"pass"`
	}
	if err := decode(r, &b); err != nil || b.Name == "" || b.APN == "" {
		writeErr(w, http.StatusBadRequest, "name and apn required")
		return
	}
	if err := netcfg.SetAPN(b.Name, b.APN, b.User, b.Pass); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) cellularConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		Name string `json:"name"`
		Up   bool   `json:"up"`
	}
	if err := decode(r, &b); err != nil || b.Name == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	var err error
	if b.Up {
		if m := netcfg.Modem(); !m.SIM {
			writeErr(w, http.StatusConflict, "SIM 未插入或未识别，无法拨号")
			return
		}
		err = netcfg.ConnectModem(b.Name)
	} else {
		err = netcfg.DisconnectModem(b.Name)
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
