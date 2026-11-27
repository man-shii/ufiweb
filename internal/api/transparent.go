package api

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strings"
)

const transparentPath = "/etc/ufiweb/transparent.json"

type transparentCfg struct {
	Enabled bool `json:"enabled"`
}

func loadTransparent() transparentCfg {
	var c transparentCfg
	if b, err := os.ReadFile(transparentPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func applyTransparent(c transparentCfg) error {
	if c.Enabled {
		if err := ensureRedirPort(); err != nil {
			return err
		}
		_ = exec.Command("iptables", "-t", "nat", "-N", "UFIWEB_REDIR").Run()
		for _, dev := range []string{"usb0", "wlan0"} {
			if exec.Command("iptables", "-t", "nat", "-C", "PREROUTING", "-i", dev, "-j", "UFIWEB_REDIR").Run() != nil {
				_ = exec.Command("iptables", "-t", "nat", "-I", "PREROUTING", "1", "-i", dev, "-j", "UFIWEB_REDIR").Run()
			}
		}
		_ = exec.Command("iptables", "-t", "nat", "-F", "UFIWEB_REDIR").Run()
		for _, dst := range []string{"0.0.0.0/8", "127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/4"} {
			_ = exec.Command("iptables", "-t", "nat", "-A", "UFIWEB_REDIR", "-d", dst, "-j", "RETURN").Run()
		}
		for _, port := range []string{"8080", "8443", "9090", "53"} {
			_ = exec.Command("iptables", "-t", "nat", "-A", "UFIWEB_REDIR", "-p", "tcp", "--dport", port, "-j", "RETURN").Run()
		}
		_ = exec.Command("iptables", "-t", "nat", "-A", "UFIWEB_REDIR", "-p", "tcp", "-j", "REDIRECT", "--to-ports", "7891").Run()
	} else {
		for _, dev := range []string{"usb0", "wlan0"} {
			_ = exec.Command("iptables", "-t", "nat", "-D", "PREROUTING", "-i", dev, "-j", "UFIWEB_REDIR").Run()
		}
		_ = exec.Command("iptables", "-t", "nat", "-F", "UFIWEB_REDIR").Run()
		_ = exec.Command("iptables", "-t", "nat", "-X", "UFIWEB_REDIR").Run()
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(transparentPath, b, 0o644)
}

func ensureRedirPort() error {
	path := "/etc/ufiweb/mihomo/config.yaml"
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s := string(b)
	if strings.Contains(s, "redir-port:") {
		return nil
	}
	s = "redir-port: 7891\n" + s
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		return err
	}
	_ = exec.Command("systemctl", "restart", "ufiweb-mihomo").Run()
	return nil
}

func (s *Server) transparentHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, loadTransparent())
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
	var c transparentCfg
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if err := applyTransparent(c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	audit("transparent_proxy", boolStr(c.Enabled), true)
	writeJSON(w, http.StatusOK, c)
}
