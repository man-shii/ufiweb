package netcfg

import (
	"os/exec"
	"time"
)

// EnsureSharing 保证 usb0 客户端可经上行 NAT 出网。
// NM 的 shared 连接会插入 -o wlan0/-o usb0 REJECT，必须把 usb0 放行插到最前面。
func EnsureSharing() {
	_ = exec.Command("sysctl", "-w", "net.ipv4.ip_forward=1").Run()
	ensureNat("192.168.0.0/16")
	ensureTop("-i", "usb0", "-j", "ACCEPT")
	ensureTop("-o", "usb0", "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT")
	lockWeb("8080")
	lockWeb("8443")
}

func SharingLoop() {
	for {
		EnsureSharing()
		time.Sleep(30 * time.Second)
	}
}

func ensureTop(args ...string) {
	for i := 0; i < 4; i++ {
		del := append([]string{"-D", "FORWARD"}, args...)
		if exec.Command("iptables", del...).Run() != nil {
			break
		}
	}
	add := append([]string{"-I", "FORWARD", "1"}, args...)
	_ = exec.Command("iptables", add...).Run()
}

// lockWeb 只允许 USB/AP/本机访问管理面，避免上行网络直接暴露 8080。
func lockWeb(port string) {
	// Local loopback (including requests to the AP address from the device itself).
	lo := []string{"-i", "lo", "-p", "tcp", "--dport", port, "-j", "ACCEPT"}
	if exec.Command("iptables", append([]string{"-C", "INPUT"}, lo...)...).Run() != nil {
		_ = exec.Command("iptables", append([]string{"-I", "INPUT", "1"}, lo...)...).Run()
	}
	for _, src := range []string{"127.0.0.1", "192.168.4.0/24", "192.168.68.0/24"} {
		args := []string{"-p", "tcp", "--dport", port, "-s", src, "-j", "ACCEPT"}
		chk := append([]string{"-C", "INPUT"}, args...)
		if exec.Command("iptables", chk...).Run() != nil {
			add := append([]string{"-I", "INPUT", "1"}, args...)
			_ = exec.Command("iptables", add...).Run()
		}
	}
	drop := []string{"-p", "tcp", "--dport", port, "-j", "DROP"}
	chk := append([]string{"-C", "INPUT"}, drop...)
	if exec.Command("iptables", chk...).Run() != nil {
		add := append([]string{"-A", "INPUT"}, drop...)
		_ = exec.Command("iptables", add...).Run()
	}
}

func ensureNat(src string) {
	chk := []string{"-t", "nat", "-C", "POSTROUTING", "-s", src, "!", "-d", src, "-j", "MASQUERADE"}
	if exec.Command("iptables", chk...).Run() != nil {
		add := []string{"-t", "nat", "-A", "POSTROUTING", "-s", src, "!", "-d", src, "-j", "MASQUERADE"}
		_ = exec.Command("iptables", add...).Run()
	}
}
