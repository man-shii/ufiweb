package netcfg

import (
	"encoding/json"
	"os"
	"time"
)

const uplinkPath = "/etc/ufiweb/uplink.json"

type UplinkConfig struct {
	APFallback  bool `json:"ap_fallback"`
	TimeoutSec  int  `json:"timeout_sec"`
	HealthCheck bool `json:"health_check"`
}

func LoadUplink() UplinkConfig {
	c := UplinkConfig{APFallback: true, TimeoutSec: 90, HealthCheck: true}
	if b, err := os.ReadFile(uplinkPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.TimeoutSec < 30 {
		c.TimeoutSec = 90
	}
	return c
}

func SaveUplink(c UplinkConfig) error {
	if c.TimeoutSec < 30 {
		c.TimeoutSec = 30
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(uplinkPath, b, 0o644)
}

func hasDefaultRoute() bool {
	b, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return false
	}
	for _, line := range splitLines(string(b)) {
		f := fields(line)
		if len(f) >= 4 && f[1] == "00000000" && f[3] == "0003" {
			return true
		}
	}
	return false
}

func apActive() bool {
	out, err := nmcli(5*time.Second, "--color", "no", "-t", "-f", "GENERAL.CONNECTION", "device", "show", "wlan0")
	if err != nil {
		return false
	}
	for _, line := range splitLines(out) {
		if line == "GENERAL.CONNECTION:ufiweb-ap" {
			return true
		}
	}
	return false
}

// Watchdog 实现见 watchdog.go。

func APActive() bool { return apActive() }

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, trimCR(s[start:i]))
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, trimCR(s[start:]))
	}
	return out
}

func trimCR(s string) string {
	if n := len(s); n > 0 && s[n-1] == '\r' {
		return s[:n-1]
	}
	return s
}

func fields(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		j := i
		for j < len(s) && s[j] != ' ' && s[j] != '\t' {
			j++
		}
		if j > i {
			out = append(out, s[i:j])
		}
		i = j
	}
	return out
}
