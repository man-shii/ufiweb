package netcfg

import (
	"log"
	"os/exec"
	"time"
)

func healthOK() bool {
	return exec.Command("ping", "-c", "1", "-W", "2", "223.5.5.5").Run() == nil
}

// Watchdog 优先保证有可用上行：WiFi 不通先重连，仍失败且无 4G 路由则回退 AP。
func Watchdog() {
	miss := 0
	unhealthy := 0
	for {
		time.Sleep(15 * time.Second)
		c := LoadUplink()
		if !c.APFallback {
			miss = 0
			unhealthy = 0
			continue
		}
		if hasDefaultRoute() {
			miss = 0
			if !c.HealthCheck || healthOK() {
				unhealthy = 0
				continue
			}
			unhealthy++
			if unhealthy*15 < c.TimeoutSec {
				continue
			}
			log.Printf("uplink unhealthy, reconnecting wlan0")
			_, _ = nmcli(10*time.Second, "--color", "no", "device", "disconnect", "wlan0")
			unhealthy = 0
			time.Sleep(20 * time.Second)
			if hasDefaultRoute() {
				continue
			}
		}
		if apActive() {
			miss = 0
			continue
		}
		miss++
		if miss*15 < c.TimeoutSec {
			continue
		}
		log.Printf("no uplink for %ds, starting AP", c.TimeoutSec)
		_, _ = nmcli(10*time.Second, "--color", "no", "device", "disconnect", "wlan0")
		_ = APControl("start")
		miss = 0
		time.Sleep(60 * time.Second)
	}
}
