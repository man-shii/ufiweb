package routing

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Forward struct {
	Proto  string `json:"proto"`  // tcp|udp
	Listen int    `json:"listen"` // 外部端口
	To     string `json:"to"`     // 192.168.4.10:80
}

type Config struct {
	Uplink   string    `json:"uplink"` // wwan0 / wlan0 / usb0
	NAT      bool      `json:"nat"`
	Forwards []Forward `json:"forwards"`
}

const path = "/etc/ufiweb/routing.json"

func Load() Config {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{Uplink: "wwan0"}
	}
	var c Config
	_ = json.Unmarshal(b, &c)
	if c.Uplink == "" {
		c.Uplink = "wwan0"
	}
	if c.Forwards == nil {
		c.Forwards = []Forward{}
	}
	return c
}

func Save(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll("/etc/ufiweb", 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(path, b, 0o600)
}

func (c Config) Validate() error {
	if c.Uplink != "" && !validIface(c.Uplink) {
		return errors.New("invalid uplink")
	}
	for _, f := range c.Forwards {
		if f.Proto != "tcp" && f.Proto != "udp" {
			return fmt.Errorf("bad proto %q", f.Proto)
		}
		if f.Listen < 1 || f.Listen > 65535 {
			return fmt.Errorf("bad port %d", f.Listen)
		}
		if _, _, err := net.SplitHostPort(f.To); err != nil {
			return fmt.Errorf("bad destination %q", f.To)
		}
	}
	return nil
}

func validIface(s string) bool {
	if len(s) > 15 {
		return false
	}
	for _, r := range s {
		if !(r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// Commands 返回需要执行的 iptables 参数（幂等由 Apply 处理）。
func (c Config) Commands() [][]string {
	var out [][]string
	if c.NAT && c.Uplink != "" {
		out = append(out, []string{"-t", "nat", "-A", "POSTROUTING", "-o", c.Uplink, "-j", "MASQUERADE"})
		out = append(out, []string{"-A", "FORWARD", "-o", c.Uplink, "-j", "ACCEPT"})
	}
	for _, f := range c.Forwards {
		out = append(out, []string{"-t", "nat", "-A", "PREROUTING", "-p", f.Proto,
			"--dport", strconv.Itoa(f.Listen), "-j", "DNAT", "--to-destination", f.To})
	}
	return out
}

var runFn = func(args ...string) (string, error) {
	ctx := exec.Command("iptables", args...)
	out, err := ctx.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func Apply(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	// 用独立链承载 UFIWeb 规则：每次先 flush，保证幂等且不残留旧 uplink
	if err := ensureChain("nat", "UFIWEB_NAT"); err != nil {
		return err
	}
	if _, err := runFn("-t", "nat", "-F", "UFIWEB_NAT"); err != nil {
		return fmt.Errorf("flush UFIWEB_NAT: %w", err)
	}
	if err := ensureChain("nat", "UFIWEB_DNAT"); err != nil {
		return err
	}
	if _, err := runFn("-t", "nat", "-F", "UFIWEB_DNAT"); err != nil {
		return fmt.Errorf("flush UFIWEB_DNAT: %w", err)
	}
	if err := ensureChain("filter", "UFIWEB_FWD"); err != nil {
		return err
	}
	if _, err := runFn("-F", "UFIWEB_FWD"); err != nil {
		return fmt.Errorf("flush UFIWEB_FWD: %w", err)
	}

	if c.NAT && c.Uplink != "" {
		if _, err := runFn("-t", "nat", "-A", "UFIWEB_NAT", "-o", c.Uplink, "-j", "MASQUERADE"); err != nil {
			return fmt.Errorf("nat: %w", err)
		}
		if _, err := runFn("-A", "UFIWEB_FWD", "-o", c.Uplink, "-j", "ACCEPT"); err != nil {
			return fmt.Errorf("forward: %w", err)
		}
	}
	for _, f := range c.Forwards {
		if _, err := runFn("-t", "nat", "-A", "UFIWEB_DNAT", "-p", f.Proto,
			"--dport", strconv.Itoa(f.Listen), "-j", "DNAT", "--to-destination", f.To); err != nil {
			return fmt.Errorf("dnat: %w", err)
		}
	}
	for _, j := range [][3]string{
		{"nat", "POSTROUTING", "UFIWEB_NAT"},
		{"nat", "PREROUTING", "UFIWEB_DNAT"},
		{"filter", "FORWARD", "UFIWEB_FWD"},
	} {
		if err := ensureJump(j[0], j[1], j[2]); err != nil {
			return err
		}
	}
	return nil
}

func ensureChain(table, chain string) error {
	if _, err := runFn("-t", table, "-N", chain); err != nil {
		// 已存在
		if out, e := runFn("-t", table, "-S", chain); e != nil || out == "" {
			return fmt.Errorf("create %s: %w", chain, err)
		}
	}
	return nil
}

func ensureJump(table, parent, chain string) error {
	if _, err := runFn("-t", table, "-C", parent, "-j", chain); err == nil {
		return nil
	}
	if _, err := runFn("-t", table, "-A", parent, "-j", chain); err != nil {
		return fmt.Errorf("jump %s->%s: %w", parent, chain, err)
	}
	return nil
}

func Status() string {
	out, _ := runFn("-t", "nat", "-S")
	return out
}

func Diagnose(host string, port int) map[string]any {
	res := map[string]any{"host": host, "port": port}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 3*time.Second)
	res["ms"] = time.Since(start).Milliseconds()
	if err != nil {
		res["ok"] = false
		res["error"] = err.Error()
		return res
	}
	conn.Close()
	res["ok"] = true
	return res
}
