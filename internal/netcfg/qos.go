package netcfg

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const qosPath = "/etc/ufiweb/qos.json"

type QoS struct {
	DownKbps int `json:"down_kbps"`
	UpKbps   int `json:"up_kbps"`
}

func LoadQoS() map[string]QoS {
	m := map[string]QoS{}
	if b, err := os.ReadFile(qosPath); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func SaveQoS(m map[string]QoS) error {
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(qosPath, b, 0o600)
}

func ipForMAC(mac string) string {
	b, err := os.ReadFile("/var/lib/misc/dnsmasq.leases")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) >= 4 && strings.EqualFold(f[1], mac) {
			return f[2]
		}
	}
	return ""
}

func pps(kbps int) int {
	if kbps <= 0 {
		return 0
	}
	// ~1400 byte 平均包，换算成包/秒。
	n := kbps * 1000 / 8 / 1400
	if n < 1 {
		n = 1
	}
	return n
}

func ipt(args ...string) {
	_ = exec.Command("iptables", append([]string{"-t", "mangle"}, args...)...).Run()
}

// ApplyQoS 使用 hashlimit 做每客户端包速率限制（此内核无 HTB/TBF）。
func ApplyQoS() {
	qos := LoadQoS()
	ipt("-N", "UFIWEB_QOS")
	ipt("-C", "POSTROUTING", "-j", "UFIWEB_QOS")
	if exec.Command("iptables", "-C", "POSTROUTING", "-j", "UFIWEB_QOS").Run() != nil {
		ipt("-I", "POSTROUTING", "1", "-j", "UFIWEB_QOS")
	}
	ipt("-F", "UFIWEB_QOS")
	i := 0
	for mac, q := range qos {
		ip := ipForMAC(mac)
		if ip == "" {
			continue
		}
		i++
		if q.DownKbps > 0 {
			n := pps(q.DownKbps)
			ipt("-A", "UFIWEB_QOS", "-d", ip, "-m", "hashlimit",
				"--hashlimit-upto", fmt.Sprintf("%d/sec", n), "--hashlimit-burst", "100",
				"--hashlimit-mode", "dstip", "--hashlimit-name", fmt.Sprintf("qdn%d", i), "-j", "RETURN")
			ipt("-A", "UFIWEB_QOS", "-d", ip, "-j", "DROP")
		}
		if q.UpKbps > 0 {
			n := pps(q.UpKbps)
			ipt("-A", "UFIWEB_QOS", "-s", ip, "-m", "hashlimit",
				"--hashlimit-upto", fmt.Sprintf("%d/sec", n), "--hashlimit-burst", "100",
				"--hashlimit-mode", "srcip", "--hashlimit-name", fmt.Sprintf("qup%d", i), "-j", "RETURN")
			ipt("-A", "UFIWEB_QOS", "-s", ip, "-j", "DROP")
		}
	}
}
