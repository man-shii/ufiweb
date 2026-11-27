package api

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const wgServerPath = "/etc/ufiweb/wg-server.json"
const wgKeyPath = "/etc/ufiweb/wg.key"

type wgServerCfg struct {
	Enabled       bool   `json:"enabled"`
	ListenPort    int    `json:"listen_port"`
	Address       string `json:"address"`
	PeerPubkey    string `json:"peer_pubkey"`
	PeerIP        string `json:"peer_ip"`
	AllowInternet bool   `json:"allow_internet"`
}

func loadWGServer() wgServerCfg {
	c := wgServerCfg{ListenPort: 51820, Address: "10.66.66.1/24", PeerIP: "10.66.66.2/32"}
	if b, err := os.ReadFile(wgServerPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func ensureWGKey() (string, error) {
	if b, err := os.ReadFile(wgKeyPath); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		return strings.TrimSpace(string(b)), nil
	}
	out, err := exec.Command("wg", "genkey").Output()
	if err != nil {
		return "", err
	}
	priv := strings.TrimSpace(string(out))
	if err := os.WriteFile(wgKeyPath, []byte(priv), 0o600); err != nil {
		return "", err
	}
	return priv, nil
}

func wgPub(priv string) (string, error) {
	cmd := exec.Command("wg", "pubkey")
	cmd.Stdin = strings.NewReader(priv)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func applyWGServer(c wgServerCfg) error {
	_ = exec.Command("modprobe", "wireguard").Run()
	if c.Enabled {
		_, err := ensureWGKey()
		if err != nil {
			return err
		}
		if exec.Command("ip", "link", "show", "wg0").Run() != nil {
			if out, err := exec.Command("ip", "link", "add", "wg0", "type", "wireguard").CombinedOutput(); err != nil {
				return err
			} else {
				_ = out
			}
		}
		_ = exec.Command("wg", "set", "wg0", "private-key", wgKeyPath, "listen-port", strconv.Itoa(c.ListenPort)).Run()
		addr := c.Address
		if !strings.Contains(addr, "/") {
			addr += "/24"
		}
		_ = exec.Command("ip", "addr", "replace", addr, "dev", "wg0").Run()
		_ = exec.Command("ip", "link", "set", "wg0", "up").Run()
		if c.PeerPubkey != "" {
			peerIP := c.PeerIP
			if peerIP == "" {
				peerIP = "10.66.66.2/32"
			}
			_ = exec.Command("wg", "set", "wg0", "peer", c.PeerPubkey, "allowed-ips", peerIP).Run()
		}
		if c.AllowInternet {
			_ = exec.Command("iptables", "-t", "nat", "-C", "POSTROUTING", "-s", "10.66.66.0/24", "-o", "wlan0", "-j", "MASQUERADE").Run()
			_ = exec.Command("iptables", "-t", "nat", "-I", "POSTROUTING", "1", "-s", "10.66.66.0/24", "-o", "wlan0", "-j", "MASQUERADE").Run()
			_ = exec.Command("iptables", "-C", "FORWARD", "-i", "wg0", "-j", "ACCEPT").Run()
			_ = exec.Command("iptables", "-I", "FORWARD", "1", "-i", "wg0", "-j", "ACCEPT").Run()
		}
	} else {
		_ = exec.Command("ip", "link", "del", "wg0").Run()
		_ = exec.Command("iptables", "-t", "nat", "-D", "POSTROUTING", "-s", "10.66.66.0/24", "-o", "wlan0", "-j", "MASQUERADE").Run()
		_ = exec.Command("iptables", "-D", "FORWARD", "-i", "wg0", "-j", "ACCEPT").Run()
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(wgServerPath, b, 0o600)
}

func (s *Server) wgServerHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		c := loadWGServer()
		priv, _ := ensureWGKey()
		pub, _ := wgPub(priv)
		writeJSON(w, http.StatusOK, map[string]any{"config": c, "server_pubkey": pub})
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
	var c wgServerCfg
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if c.ListenPort <= 0 || c.ListenPort > 65535 {
		c.ListenPort = 51820
	}
	if c.PeerPubkey != "" {
		if _, err := net.ResolveIPAddr("ip", strings.Split(c.PeerIP, "/")[0]); c.PeerIP != "" && err != nil {
			writeErr(w, http.StatusBadRequest, "bad peer ip")
			return
		}
	}
	if err := applyWGServer(c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	priv, _ := ensureWGKey()
	pub, _ := wgPub(priv)
	audit("wg_server", boolStr(c.Enabled), true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": c, "server_pubkey": pub})
}
