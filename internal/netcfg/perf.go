package netcfg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const perfPath = "/etc/ufiweb/performance.json"

type PerfConfig struct {
	Governor string `json:"governor"`
}

func cpuDirs() []string {
	m, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*/cpufreq")
	return m
}

func AvailableGovernors() []string {
	dirs := cpuDirs()
	if len(dirs) == 0 {
		return []string{}
	}
	b, err := os.ReadFile(filepath.Join(dirs[0], "scaling_available_governors"))
	if err != nil {
		return []string{}
	}
	return strings.Fields(string(b))
}

func CurrentGovernor() string {
	dirs := cpuDirs()
	if len(dirs) == 0 {
		return ""
	}
	b, _ := os.ReadFile(filepath.Join(dirs[0], "scaling_governor"))
	return strings.TrimSpace(string(b))
}

func SetGovernor(g string) bool {
	dirs := cpuDirs()
	if len(dirs) == 0 {
		return false
	}
	ok := false
	for _, d := range dirs {
		if os.WriteFile(filepath.Join(d, "scaling_governor"), []byte(g), 0o644) == nil {
			ok = true
		}
	}
	if ok {
		b, _ := json.Marshal(PerfConfig{Governor: g})
		_ = os.WriteFile(perfPath, b, 0o644)
	}
	return ok
}

func ApplySavedGovernor() {
	if b, err := os.ReadFile(perfPath); err == nil {
		var c PerfConfig
		if json.Unmarshal(b, &c) == nil && c.Governor != "" {
			SetGovernor(c.Governor)
		}
	}
}

func CPUTemp() float64 {
	b, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp")
	if err != nil {
		return 0
	}
	n := 0
	for _, c := range strings.TrimSpace(string(b)) {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return float64(n) / 1000
}
