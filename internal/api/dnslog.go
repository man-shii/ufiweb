package api

import (
	"bufio"
	"net/http"
	"os"
	"os/exec"
	"strings"
)

const dnsLogConf = "/etc/dnsmasq.d/ufiweb-log.conf"
const dnsLogPath = "/var/log/ufiweb-dns.log"

func EnsureDNSLog() {
	want := "log-queries=extra\nlog-facility=" + dnsLogPath + "\n"
	if b, err := os.ReadFile(dnsLogConf); err == nil && string(b) == want {
		return
	}
	_ = os.MkdirAll("/var/log", 0o755)
	_ = os.WriteFile(dnsLogConf, []byte(want), 0o644)
	_ = exec.Command("systemctl", "restart", "dnsmasq").Run()
}

func (s *Server) dnsLogHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	f, err := os.Open(dnsLogPath)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"lines": []string{}, "path": dnsLogPath})
		return
	}
	defer f.Close()
	lines := []string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, strings.TrimRight(sc.Text(), "\r"))
		if len(lines) > 200 {
			lines = lines[len(lines)-200:]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines, "path": dnsLogPath})
}
