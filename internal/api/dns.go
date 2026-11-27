package api

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const dnsConfigPath = "/etc/ufiweb/dns.json"
const dnsHostsPath = "/etc/ufiweb/dns/block.hosts"
const dnsConfPath = "/etc/dnsmasq.d/ufiweb-block.conf"

type dnsConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Updated int64  `json:"updated"`
	Count   int    `json:"count"`
}

func loadDNS() dnsConfig {
	c := dnsConfig{URL: "https://raw.githubusercontent.com/StevenBlack/hosts/master/hosts"}
	if b, err := os.ReadFile(dnsConfigPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func (s *Server) dnsHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, loadDNS())
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var c dnsConfig
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if !c.Enabled {
		_ = os.Remove(dnsConfPath)
		_ = os.Remove(dnsHostsPath)
		c.Count = 0
		c.Updated = 0
		_ = saveDNS(c)
		_ = exec.Command("systemctl", "restart", "dnsmasq").Run()
		writeJSON(w, http.StatusOK, c)
		return
	}
	if c.URL == "" {
		c.URL = "https://raw.githubusercontent.com/StevenBlack/hosts/master/hosts"
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(c.URL)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		writeErr(w, http.StatusBadGateway, "download: "+resp.Status)
		return
	}
	if err := os.MkdirAll("/etc/ufiweb/dns", 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	f, err := os.Create(dnsHostsPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 16<<20))
	seen := map[string]bool{}
	n := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if fields[0] != "0.0.0.0" && fields[0] != "127.0.0.1" && fields[0] != "::1" {
			continue
		}
		for _, host := range fields[1:] {
			if seen[host] || strings.Contains(host, "/") {
				continue
			}
			seen[host] = true
			_, _ = f.WriteString("0.0.0.0 " + host + "\n")
			n++
			if n >= 200000 {
				break
			}
		}
		if n >= 200000 {
			break
		}
	}
	_ = f.Close()
	_ = os.WriteFile(dnsConfPath, []byte("addn-hosts="+dnsHostsPath+"\n"), 0o644)
	c.Count = n
	c.Updated = time.Now().Unix()
	_ = saveDNS(c)
	_ = exec.Command("systemctl", "restart", "dnsmasq").Run()
	writeJSON(w, http.StatusOK, c)
}

func saveDNS(c dnsConfig) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(dnsConfigPath, b, 0o644)
}
