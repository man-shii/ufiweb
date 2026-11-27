package netcfg

import (
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

const blockedPath = "/etc/ufiweb/blocked.json"

var macRe = regexp.MustCompile(`^[0-9a-fA-F]{2}(:[0-9a-fA-F]{2}){5}$`)

func LoadBlocked() []string {
	var list []string
	if b, err := os.ReadFile(blockedPath); err == nil {
		_ = json.Unmarshal(b, &list)
	}
	return list
}

func SaveBlocked(list []string) error {
	b, _ := json.MarshalIndent(list, "", "  ")
	return os.WriteFile(blockedPath, b, 0o600)
}

func ApplyBlocked() {
	_ = exec.Command("iptables", "-t", "mangle", "-N", "UFIWEB_BLOCK").Run()
	_ = exec.Command("iptables", "-t", "mangle", "-C", "PREROUTING", "-j", "UFIWEB_BLOCK").Run()
	if exec.Command("iptables", "-t", "mangle", "-C", "PREROUTING", "-j", "UFIWEB_BLOCK").Run() != nil {
		_ = exec.Command("iptables", "-t", "mangle", "-I", "PREROUTING", "1", "-j", "UFIWEB_BLOCK").Run()
	}
	_ = exec.Command("iptables", "-t", "mangle", "-F", "UFIWEB_BLOCK").Run()
	for _, mac := range LoadBlocked() {
		mac = strings.ToLower(strings.TrimSpace(mac))
		if macRe.MatchString(mac) {
			_ = exec.Command("iptables", "-t", "mangle", "-A", "UFIWEB_BLOCK",
				"-m", "mac", "--mac-source", mac, "-j", "DROP").Run()
		}
	}
}
