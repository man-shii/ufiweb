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
	dohTCP    net.Listener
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

func dohExchange(client *http.Client, upstream string, query []byte) ([]byte, error) {
	req, err := http.NewRequest(http.MethodPost, upstream, bytes.NewReader(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, io.ErrUnexpectedEOF
	}
	return io.ReadAll(io.LimitReader(resp.Body, 65535))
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
	// TCP fallback on the same loopback port (dnsmasq uses TCP for truncated answers).
	dohTCP, _ = net.Listen("tcp", "127.0.0.1:5353")
	stop := make(chan struct{})
	dohCancel = stop
	go func() {
		<-stop
		_ = conn.Close()
		if dohTCP != nil {
			_ = dohTCP.Close()
		}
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
				body, err := dohExchange(client, upstream, query)
				if err == nil {
					_, _ = conn.WriteToUDP(body, from)
				}
			}()
		}
	}()
	if dohTCP != nil {
		go func() {
			for {
				c, err := dohTCP.Accept()
				if err != nil {
					return
				}
				go func(c net.Conn) {
					defer c.Close()
					_ = c.SetDeadline(time.Now().Add(10 * time.Second))
					for {
						var l [2]byte
						if _, err := io.ReadFull(c, l[:]); err != nil {
							return
						}
						n := int(l[0])<<8 | int(l[1])
						q := make([]byte, n)
						if _, err := io.ReadFull(c, q); err != nil {
							return
						}
						body, err := dohExchange(client, upstream, q)
						if err != nil {
							return
						}
						if len(body) > 65535 {
							return
						}
						out := []byte{byte(len(body) >> 8), byte(len(body))}
						if _, err := c.Write(append(out, body...)); err != nil {
							return
						}
					}
				}(c)
			}
		}()
	}
}

func stopDoHProxy() {
	dohMu.Lock()
	defer dohMu.Unlock()
	if dohCancel != nil {
		close(dohCancel)
		dohCancel = nil
	}
	if dohTCP != nil {
		_ = dohTCP.Close()
		dohTCP = nil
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
	if !s.adminAllowed(r) {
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
