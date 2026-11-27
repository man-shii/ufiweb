package api

import "time"

// RestorePersistedFeatures re-applies settings that live outside mihomo/systemd
// after a reboot: WireGuard server, transparent proxy rules.
func RestorePersistedFeatures() {
	// Wait for NetworkManager/usb0/wlan0 to settle before touching iptables.
	time.Sleep(3 * time.Second)
	if c := loadWGServer(); c.Enabled {
		_ = applyWGServer(c)
	}
	if c := loadTransparent(); c.Enabled {
		_ = applyTransparent(c)
	}
}
