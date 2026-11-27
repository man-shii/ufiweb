package proxy

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"gopkg.in/yaml.v3"
)

const wgConfigPath = "/etc/ufiweb/wireguard.json"

type WireGuard struct {
	Enabled       bool   `json:"enabled"`
	Server        string `json:"server"`
	Port          int    `json:"port"`
	PrivateKey    string `json:"private_key"`
	PeerPublicKey string `json:"peer_public_key"`
	PSK           string `json:"psk"`
	Address       string `json:"address"`
	DNS           string `json:"dns"`
	MTU           int    `json:"mtu"`
	Mode          string `json:"mode"`     // rule|global
	Rules         string `json:"rules"`    // 每行一条 mihomo 规则
	Redirect      bool   `json:"redirect"` // 接管 wlan0 下游 TCP/DNS
}

func LoadWG() WireGuard {
	w := WireGuard{Port: 51820, MTU: 1420, Mode: "rule", Rules: "MATCH,UFIWeb-WG"}
	if b, err := os.ReadFile(wgConfigPath); err == nil {
		_ = json.Unmarshal(b, &w)
	}
	if w.Port == 0 {
		w.Port = 51820
	}
	if w.MTU == 0 {
		w.MTU = 1420
	}
	if w.Mode == "" {
		w.Mode = "rule"
	}
	return w
}

func SaveWG(w WireGuard) error {
	b, _ := json.MarshalIndent(w, "", "  ")
	if err := os.MkdirAll("/etc/ufiweb", 0o755); err != nil {
		return err
	}
	return os.WriteFile(wgConfigPath, b, 0o600)
}

func GenerateWGKeys() (priv, pub string, err error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	raw := k.Bytes()
	raw[0] &= 248
	raw[31] &= 127
	raw[31] |= 64
	pk, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(pk.Bytes()), base64.StdEncoding.EncodeToString(pk.PublicKey().Bytes()), nil
}

func PublicFromPrivate(priv string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(priv))
	if err != nil || len(b) != 32 {
		return "", errors.New("bad private key")
	}
	k, err := ecdh.X25519().NewPrivateKey(b)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()), nil
}

func (w WireGuard) Validate() error {
	if !w.Enabled {
		return nil
	}
	if w.Server == "" || w.Port < 1 || w.Port > 65535 {
		return errors.New("server/port required")
	}
	if w.PrivateKey == "" || w.PeerPublicKey == "" {
		return errors.New("private key and peer public key required")
	}
	if w.Address == "" {
		return errors.New("address required (e.g. 10.0.0.2/32)")
	}
	if w.Mode != "rule" && w.Mode != "global" {
		return errors.New("mode must be rule or global")
	}
	return nil
}

// Apply 写入 mihomo 配置并重载；失败时不改 iptables。
func (w WireGuard) Apply(m *Manager) error {
	if err := w.Validate(); err != nil {
		return err
	}
	raw, err := os.ReadFile(m.Path())
	if err != nil {
		raw = []byte(Default())
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	if !w.Enabled {
		bak := m.Path() + ".ufiweb-bak"
		if b, err := os.ReadFile(bak); err == nil {
			_ = os.WriteFile(m.Path(), b, 0o600)
			_ = os.Remove(bak)
			m.clearRedirect()
			return m.Reload()
		}
		deleteProxy(cfg, "ufiweb-wg")
		deleteGroup(cfg, "UFIWeb-WG")
		removeRuleRefs(cfg, "UFIWeb-WG")
		cfg["mode"] = "rule"
		m.clearRedirect()
		if err := m.writeYAML(cfg); err != nil {
			return err
		}
		return m.Reload()
	}
	// 首次启用前备份原配置，关闭时恢复
	bak := m.Path() + ".ufiweb-bak"
	if _, err := os.Stat(bak); os.IsNotExist(err) {
		_ = os.WriteFile(bak, raw, 0o600)
	}

	cfg["external-controller"] = "127.0.0.1:9090"
	cfg["mode"] = w.Mode
	if w.Redirect {
		cfg["redir-port"] = 7892
		addDNS(cfg)
	}
	proxy := map[string]any{
		"name": "ufiweb-wg", "type": "wireguard",
		"server": w.Server, "port": w.Port,
		"ip": w.Address, "private-key": w.PrivateKey, "public-key": w.PeerPublicKey,
		"mtu": w.MTU, "udp": true,
	}
	if w.PSK != "" {
		proxy["pre-shared-key"] = w.PSK
	}
	setProxy(cfg, proxy)
	setGroup(cfg, "UFIWeb-WG", []string{"ufiweb-wg", "DIRECT"})
	if strings.TrimSpace(w.Rules) != "" {
		var rules []string
		for _, l := range strings.Split(w.Rules, "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
				rules = append(rules, l)
			}
		}
		cfg["rules"] = rules
	}
	if err := m.writeYAML(cfg); err != nil {
		return err
	}
	if err := m.Validate(readFile(m.Path())); err != nil {
		return err
	}
	if err := m.Reload(); err != nil {
		return err
	}
	if w.Redirect {
		if err := applyRedirect(); err != nil {
			return err
		}
	} else {
		m.clearRedirect()
	}
	if w.Mode == "global" {
		_ = NewClient().Send("PUT", "/proxies/GLOBAL", map[string]string{"name": "ufiweb-wg"})
	}
	return nil
}

func (m *Manager) writeYAML(cfg map[string]any) error {
	b, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	tmp := m.Path() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.Path())
}

func readFile(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

func setProxy(cfg map[string]any, p map[string]any) {
	var list []any
	if v, ok := cfg["proxies"].([]any); ok {
		for _, it := range v {
			if mm, ok := it.(map[string]any); ok && mm["name"] == p["name"] {
				continue
			}
			list = append(list, it)
		}
	}
	cfg["proxies"] = append(list, p)
}

func deleteProxy(cfg map[string]any, name string) {
	if v, ok := cfg["proxies"].([]any); ok {
		var out []any
		for _, it := range v {
			if mm, ok := it.(map[string]any); ok && mm["name"] == name {
				continue
			}
			out = append(out, it)
		}
		cfg["proxies"] = out
	}
}

func setGroup(cfg map[string]any, name string, proxies []string) {
	var list []any
	if v, ok := cfg["proxy-groups"].([]any); ok {
		for _, it := range v {
			if mm, ok := it.(map[string]any); ok && mm["name"] == name {
				continue
			}
			list = append(list, it)
		}
	}
	list = append(list, map[string]any{"name": name, "type": "select", "proxies": proxies})
	cfg["proxy-groups"] = list
}

func deleteGroup(cfg map[string]any, name string) {
	if v, ok := cfg["proxy-groups"].([]any); ok {
		var out []any
		for _, it := range v {
			if mm, ok := it.(map[string]any); ok && mm["name"] == name {
				continue
			}
			out = append(out, it)
		}
		cfg["proxy-groups"] = out
	}
}

func removeRuleRefs(cfg map[string]any, name string) {
	var out []any
	if v, ok := cfg["rules"].([]any); ok {
		for _, it := range v {
			if s, ok := it.(string); ok && strings.Contains(s, name) {
				continue
			}
			out = append(out, it)
		}
	} else if v, ok := cfg["rules"].([]string); ok {
		for _, s := range v {
			if !strings.Contains(s, name) {
				out = append(out, s)
			}
		}
	}
	if len(out) == 0 {
		out = []any{"MATCH,DIRECT"}
	}
	cfg["rules"] = out
}

func addDNS(cfg map[string]any) {
	dns, _ := cfg["dns"].(map[string]any)
	if dns == nil {
		dns = map[string]any{}
	}
	dns["enable"] = true
	dns["listen"] = "0.0.0.0:1053"
	cfg["dns"] = dns
}

func applyRedirect() error {
	run := func(args ...string) error {
		out, err := exec.Command("iptables", args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("iptables %v: %s", args, strings.TrimSpace(string(out)))
		}
		return nil
	}
	checkAdd := func(args ...string) error {
		chk := append([]string{"-C"}, args...)
		if exec.Command("iptables", chk...).Run() == nil {
			return nil
		}
		return run(append([]string{"-A"}, args...)...)
	}
	_ = exec.Command("sysctl", "-w", "net.ipv4.ip_forward=1").Run()
	if err := checkAdd("-t", "nat", "PREROUTING", "-i", "wlan0", "-p", "tcp", "-j", "REDIRECT", "--to-ports", "7892"); err != nil {
		return err
	}
	if err := checkAdd("-t", "nat", "PREROUTING", "-i", "wlan0", "-p", "udp", "--dport", "53", "-j", "REDIRECT", "--to-ports", "1053"); err != nil {
		return err
	}
	return checkAdd("-t", "nat", "PREROUTING", "-i", "wlan0", "-p", "tcp", "--dport", "53", "-j", "REDIRECT", "--to-ports", "1053")
}

func (m *Manager) clearRedirect() {
	for _, args := range [][]string{
		{"-t", "nat", "PREROUTING", "-i", "wlan0", "-p", "tcp", "-j", "REDIRECT", "--to-ports", "7892"},
		{"-t", "nat", "PREROUTING", "-i", "wlan0", "-p", "udp", "--dport", "53", "-j", "REDIRECT", "--to-ports", "1053"},
		{"-t", "nat", "PREROUTING", "-i", "wlan0", "-p", "tcp", "--dport", "53", "-j", "REDIRECT", "--to-ports", "1053"},
	} {
		for i := 0; i < 3; i++ {
			if exec.Command("iptables", append([]string{"-D"}, args...)...).Run() != nil {
				break
			}
		}
	}
}
