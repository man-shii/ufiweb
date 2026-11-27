package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"ufiweb/internal/status"
)

func (s *Server) diagnosticsHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		f, err := zw.Create(name)
		if err != nil {
			return
		}
		_, _ = f.Write([]byte(body))
	}
	run := func(name string, args ...string) string {
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil && len(out) == 0 {
			return "error: " + err.Error()
		}
		return string(out)
	}
	add("summary.txt", fmt.Sprintf("ufiweb %s\ntime %s\n", s.version, time.Now().Format(time.RFC3339)))
	add("status.json", toPretty(status.Gather(s.version, s.cfg.AdminPassword != "")))
	add("uname.txt", run("uname", "-a"))
	add("date.txt", run("date"))
	add("uptime.txt", run("uptime"))
	add("df.txt", run("df", "-h"))
	add("free.txt", run("free", "-m"))
	add("interfaces.txt", run("ifconfig", "-a"))
	add("route.txt", run("route", "-n"))
	add("nmcli.txt", run("nmcli", "-t", "-f", "DEVICE,STATE,CONNECTION", "device", "status"))
	add("iptables-filter.txt", run("iptables", "-S"))
	add("iptables-nat.txt", run("iptables", "-t", "nat", "-S"))
	add("iptables-mangle.txt", run("iptables", "-t", "mangle", "-S"))
	add("failed-units.txt", run("systemctl", "--failed", "--no-pager"))
	add("journal.txt", run("journalctl", "-b", "-n", "500", "--no-pager"))
	add("dmesg.txt", run("dmesg"))
	for _, p := range []string{
		"/etc/dnsmasq.conf",
		"/etc/dnsmasq.d/ufiweb-ap.conf",
		"/etc/ufiweb/uplink.json",
		"/etc/ufiweb/wireguard.json",
	} {
		if b, err := os.ReadFile(p); err == nil {
			name := strings.TrimPrefix(p, "/")
			name = strings.ReplaceAll(name, "/", "_")
			add("etc/"+name, string(b))
		}
	}
	if b, err := os.ReadFile("/etc/ufiweb/config.json"); err == nil {
		var cfg map[string]any
		if json.Unmarshal(b, &cfg) == nil {
			for _, k := range []string{"admin_password", "totp_secret", "totp_recovery", "session_secret"} {
				if _, ok := cfg[k]; ok {
					cfg[k] = "***redacted***"
				}
			}
			if rb, err := json.MarshalIndent(cfg, "", "  "); err == nil {
				add("etc/ufiweb_config.redacted.json", string(rb))
			}
		}
	}
	if b, err := os.ReadFile("/etc/ufiweb/mihomo/config.yaml"); err == nil {
		add("etc/ufiweb_mihomo_config.redacted.yaml", redactYAML(string(b)))
	}
	_ = zw.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="ufiweb-diagnostics.zip"`)
	_, _ = w.Write(buf.Bytes())
}

func toPretty(v any) string {
	b, err := jsonMarshalIndent(v)
	if err != nil {
		return ""
	}
	return b
}

func redactYAML(s string) string {
	keys := []string{"password:", "private-key:", "token:", "uuid:", "auth:"}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		t := strings.TrimSpace(line)
		for _, k := range keys {
			if strings.HasPrefix(t, k) {
				indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
				lines[i] = indent + k + " \"***redacted***\""
			}
		}
	}
	return strings.Join(lines, "\n")
}
