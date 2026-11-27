package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const wgServerPath = "/etc/ufiweb/wg-server.json"
const wgKeyPath = "/etc/ufiweb/wg.key"

type wgPeer struct {
	Name   string `json:"name,omitempty"`
	Pubkey string `json:"pubkey"`
	IP     string `json:"ip"`
}

type wgServerCfg struct {
	Enabled       bool     `json:"enabled"`
	ListenPort    int      `json:"listen_port"`
	Address       string   `json:"address"`
	PeerPubkey    string   `json:"peer_pubkey,omitempty"`
	PeerIP        string   `json:"peer_ip,omitempty"`
	Peers         []wgPeer `json:"peers,omitempty"`
	AllowInternet bool     `json:"allow_internet"`
}

func loadWGServer() wgServerCfg {
	c := wgServerCfg{ListenPort: 51820, Address: "10.66.66.1/24", PeerIP: "10.66.66.2/32"}
	if b, err := os.ReadFile(wgServerPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	c.normalize()
	return c
}

func (c *wgServerCfg) normalize() {
	if len(c.Peers) == 0 && c.PeerPubkey != "" {
		c.Peers = []wgPeer{{Name: "client", Pubkey: c.PeerPubkey, IP: c.PeerIP}}
	}
	for i := range c.Peers {
		if c.Peers[i].IP == "" {
			c.Peers[i].IP = "10.66.66." + strconv.Itoa(i+2) + "/32"
		}
	}
	if len(c.Peers) > 0 {
		c.PeerPubkey = c.Peers[0].Pubkey
		c.PeerIP = c.Peers[0].IP
	}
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

func wgGenKeypair() (priv, pub string, err error) {
	out, err := exec.Command("wg", "genkey").Output()
	if err != nil {
		return "", "", err
	}
	priv = strings.TrimSpace(string(out))
	pub, err = wgPub(priv)
	return priv, pub, err
}

func applyWGServer(c wgServerCfg) error {
	c.normalize()
	_ = exec.Command("modprobe", "wireguard").Run()
	if c.Enabled {
		if _, err := ensureWGKey(); err != nil {
			return err
		}
		if exec.Command("ip", "link", "show", "wg0").Run() != nil {
			if _, err := exec.Command("ip", "link", "add", "wg0", "type", "wireguard").CombinedOutput(); err != nil {
				return err
			}
		}
		_ = exec.Command("wg", "set", "wg0", "private-key", wgKeyPath, "listen-port", strconv.Itoa(c.ListenPort)).Run()
		addr := c.Address
		if !strings.Contains(addr, "/") {
			addr += "/24"
		}
		_ = exec.Command("ip", "addr", "replace", addr, "dev", "wg0").Run()
		_ = exec.Command("ip", "link", "set", "wg0", "up").Run()

		desired := map[string]string{}
		for _, p := range c.Peers {
			if p.Pubkey == "" {
				continue
			}
			ip := p.IP
			if ip == "" {
				ip = "10.66.66.2/32"
			}
			desired[p.Pubkey] = ip
		}
		// Remove peers that are no longer in the config.
		if out, err := exec.Command("wg", "show", "wg0", "peers").Output(); err == nil {
			for _, old := range strings.Fields(string(out)) {
				if _, ok := desired[old]; !ok {
					_ = exec.Command("wg", "set", "wg0", "peer", old, "remove").Run()
				}
			}
		}
		for pub, ip := range desired {
			_ = exec.Command("wg", "set", "wg0", "peer", pub, "allowed-ips", ip).Run()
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

func wgNextIP(c wgServerCfg) (string, error) {
	_, ipnet, err := net.ParseCIDR(c.Address)
	if err != nil {
		return "", fmt.Errorf("bad address")
	}
	base := ipnet.IP.To4()
	if base == nil {
		return "", fmt.Errorf("ipv4 required")
	}
	used := map[string]bool{}
	for _, p := range c.Peers {
		used[strings.Split(p.IP, "/")[0]] = true
	}
	for i := 2; i < 255; i++ {
		ip := fmt.Sprintf("%d.%d.%d.%d", base[0], base[1], base[2], i)
		if !used[ip] {
			return ip + "/32", nil
		}
	}
	return "", fmt.Errorf("no free peer ip")
}

func (s *Server) wgServerHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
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
	c.normalize()
	seen := map[string]bool{}
	for _, p := range c.Peers {
		if p.Pubkey == "" {
			writeErr(w, http.StatusBadRequest, "peer pubkey required")
			return
		}
		if seen[p.Pubkey] {
			writeErr(w, http.StatusBadRequest, "duplicate peer")
			return
		}
		seen[p.Pubkey] = true
		if _, err := net.ResolveIPAddr("ip", strings.Split(p.IP, "/")[0]); err != nil {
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

// POST /api/wg-server/peer {name, endpoint} creates a client keypair, adds the peer,
// and returns a ready-to-import WireGuard client config once.
func (s *Server) wgPeerHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodDelete {
		pub := r.URL.Query().Get("pubkey")
		if pub == "" {
			writeErr(w, http.StatusBadRequest, "pubkey required")
			return
		}
		c := loadWGServer()
		out := c.Peers[:0]
		for _, p := range c.Peers {
			if p.Pubkey != pub {
				out = append(out, p)
			}
		}
		c.Peers = out
		c.PeerPubkey, c.PeerIP = "", ""
		if err := applyWGServer(c); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": c})
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	var b struct {
		Name     string `json:"name"`
		Endpoint string `json:"endpoint"`
	}
	if err := decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	c := loadWGServer()
	if !c.Enabled {
		writeErr(w, http.StatusBadRequest, "enable WireGuard first")
		return
	}
	priv, pub, err := wgGenKeypair()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ip, err := wgNextIP(c)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(b.Name)
	if name == "" {
		name = "client-" + strconv.Itoa(len(c.Peers)+1)
	}
	peer := wgPeer{Name: name, Pubkey: pub, IP: ip}
	c.Peers = append(c.Peers, peer)
	if err := applyWGServer(c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	serverPriv, _ := ensureWGKey()
	serverPub, _ := wgPub(serverPriv)
	endpoint := strings.TrimSpace(b.Endpoint)
	if endpoint == "" {
		endpoint = "192.168.68.1"
	}
	clientCfg := fmt.Sprintf(`[Interface]
PrivateKey = %s
Address = %s
DNS = 1.1.1.1

[Peer]
PublicKey = %s
Endpoint = %s:%d
AllowedIPs = 0.0.0.0/0
PersistentKeepalive = 25
`, priv, ip, serverPub, endpoint, c.ListenPort)
	audit("wg_peer_add", name, true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": c, "peer": peer, "server_pubkey": serverPub, "client_config": clientCfg})
}
