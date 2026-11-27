package api

import (
	"os"
	"os/exec"
	"sync"
	"time"
)

var (
	deepMu sync.Mutex
	deepAt time.Time
	deep   map[string]any
)

func HealthLoop() {
	last := map[string]time.Time{}
	for {
		for _, svc := range []string{"dnsmasq", "ufiweb-mihomo"} {
			if exec.Command("systemctl", "is-active", "--quiet", svc).Run() != nil {
				if time.Since(last[svc]) < 5*time.Minute {
					continue
				}
				last[svc] = time.Now()
				_ = exec.Command("systemctl", "restart", svc).Run()
				audit("health_restart", svc, true)
			}
		}
		time.Sleep(60 * time.Second)
	}
}

func deepHealth() map[string]any {
	deepMu.Lock()
	defer deepMu.Unlock()
	if time.Since(deepAt) < 10*time.Second && deep != nil {
		return deep
	}
	svc := func(name string) bool {
		return exec.Command("systemctl", "is-active", "--quiet", name).Run() == nil
	}
	checks := map[string]bool{
		"dnsmasq": svc("dnsmasq"),
		"mihomo":  svc("ufiweb-mihomo"),
		"usb0":    false,
		"tun":     false,
	}
	if _, err := os.Stat("/sys/class/net/usb0"); err == nil {
		checks["usb0"] = true
	}
	if _, err := os.Stat("/dev/net/tun"); err == nil {
		checks["tun"] = true
	}
	ok := true
	for _, v := range checks {
		if !v {
			ok = false
		}
	}
	deep = map[string]any{"ok": ok, "checks": checks}
	deepAt = time.Now()
	return deep
}
