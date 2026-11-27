package netcfg

import (
	"encoding/json"
	"os"
	"os/exec"
)

const isolationPath = "/etc/ufiweb/isolation.json"

type IsolationConfig struct {
	Enabled bool `json:"enabled"`
}

func LoadIsolation() IsolationConfig {
	var c IsolationConfig
	if b, err := os.ReadFile(isolationPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func SaveIsolation(c IsolationConfig) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	_ = os.WriteFile(isolationPath, b, 0o644)
	return ApplyIsolation(c)
}

func ApplyIsolation(c IsolationConfig) error {
	_ = exec.Command("iptables", "-N", "UFIWEB_ISO").Run()
	_ = exec.Command("iptables", "-C", "FORWARD", "-j", "UFIWEB_ISO").Run()
	if exec.Command("iptables", "-C", "FORWARD", "-j", "UFIWEB_ISO").Run() != nil {
		_ = exec.Command("iptables", "-I", "FORWARD", "2", "-j", "UFIWEB_ISO").Run()
	}
	_ = exec.Command("iptables", "-F", "UFIWEB_ISO").Run()
	if c.Enabled {
		for _, dev := range []string{"wlan0", "usb0"} {
			_ = exec.Command("iptables", "-A", "UFIWEB_ISO", "-i", dev, "-o", dev, "-j", "DROP").Run()
		}
	}
	return nil
}

func ApplySavedIsolation() {
	ApplyIsolation(LoadIsolation())
}
