package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"
)

const dohPath = "/etc/ufiweb/doh.json"
const dohConf = "/etc/dnsmasq.d/ufiweb-doh.conf"

type dohConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

var (
	dohMu     sync.Mutex
	dohCancel chan struct{}
)

func loadDoH() dohConfig {
	c := dohConfig{URL: "https://cloudflare-dns.com/dns-query"}
	if b, err := os.ReadFile(dohPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func saveDoH(c dohConfig) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(dohPath, b, 0o644)
}

func StartDoHIfEnabled() {
	if c := loadDoH(); c.Enabled {
		startDoHProxy(c.URL)
	}
}

func startDoHProxy(upstream string) {
	dohMu.Lock()
	defer dohMu.Unlock()
	if dohCancel != nil {
		return
	}
	addr, err := net.ResolveUDPAddr("udp", "127.0.0.1:5353")
	if err != nil {
		return
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return
	}
	stop := make(chan struct{})
	dohCancel = stop
	go func() {
		<-stop
		_ = conn.Close()
	}()
	client := &http.Client{Timeout: 10 * time.Second}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			query := append([]byte(nil), buf[:n]...)
			go func() {
				req, err := http.NewRequest(http.MethodPost, upstream, bytes.NewReader(query))
				if err != nil {
					return
				}
				req.Header.Set("Content-Type", "application/dns-message")
				req.Header.Set("Accept", "application/dns-message")
				resp, err := client.Do(req)
				if err != nil {
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != 200 {
					return
				}
				body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
				if err != nil {
					return
				}
				_, _ = conn.WriteToUDP(body, from)
			}()
		}
	}()
}

func stopDoHProxy() {
	dohMu.Lock()
	defer dohMu.Unlock()
	if dohCancel != nil {
		close(dohCancel)
		dohCancel = nil
	}
}

func applyDoH(c dohConfig) {
	if c.Enabled {
		startDoHProxy(c.URL)
		_ = os.WriteFile(dohConf, []byte("no-resolv\nserver=127.0.0.1#5353\n"), 0o644)
	} else {
		stopDoHProxy()
		_ = os.Remove(dohConf)
	}
	_ = exec.Command("systemctl", "restart", "dnsmasq").Run()
}

func (s *Server) dohHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, loadDoH())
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
	var c dohConfig
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if c.URL == "" {
		c.URL = "https://cloudflare-dns.com/dns-query"
	}
	if err := saveDoH(c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	applyDoH(c)
	writeJSON(w, http.StatusOK, c)
}
