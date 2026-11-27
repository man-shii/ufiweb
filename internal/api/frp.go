package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
)

const frpPath = "/etc/ufiweb/frp.json"
const frpToml = "/etc/ufiweb/frpc.toml"

type frpConfig struct {
	Enabled    bool   `json:"enabled"`
	Server     string `json:"server"`
	Port       int    `json:"port"`
	Token      string `json:"token"`
	RemotePort int    `json:"remote_port"`
	LocalPort  int    `json:"local_port"`
}

func loadFRP() frpConfig {
	c := frpConfig{Port: 7000, RemotePort: 18080, LocalPort: 8080}
	if b, err := os.ReadFile(frpPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func frpTomlText(c frpConfig) string {
	return fmt.Sprintf(`serverAddr = %q
serverPort = %d
auth.method = "token"
auth.token = %q

[[proxies]]
name = "ufiweb"
type = "tcp"
localIP = "127.0.0.1"
localPort = %d
remotePort = %d
`, c.Server, c.Port, c.Token, c.LocalPort, c.RemotePort)
}

func (s *Server) frpHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, loadFRP())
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
	var c frpConfig
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if c.Port < 1 || c.Port > 65535 || c.RemotePort < 1 || c.RemotePort > 65535 || c.LocalPort < 1 || c.LocalPort > 65535 {
		writeErr(w, http.StatusBadRequest, "invalid port")
		return
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	_ = os.WriteFile(frpPath, b, 0o600)
	if c.Enabled {
		if strings.TrimSpace(c.Server) == "" {
			writeErr(w, http.StatusBadRequest, "server required")
			return
		}
		_ = os.WriteFile(frpToml, []byte(frpTomlText(c)), 0o600)
		_ = exec.Command("systemctl", "enable", "ufiweb-frp").Run()
		if out, err := exec.Command("systemctl", "restart", "ufiweb-frp").CombinedOutput(); err != nil {
			writeErr(w, http.StatusBadGateway, "frpc: "+strings.TrimSpace(string(out)))
			return
		}
	} else {
		_ = exec.Command("systemctl", "disable", "--now", "ufiweb-frp").Run()
	}
	writeJSON(w, http.StatusOK, c)
}
