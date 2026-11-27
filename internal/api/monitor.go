package api

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ifSample struct {
	rx, tx uint64
	at     time.Time
}

var (
	monMu   sync.Mutex
	monPrev = map[string]ifSample{}

	acctMu   sync.Mutex
	acctAt   time.Time
	acctUp   = map[string]uint64{}
	acctDown = map[string]uint64{}
)

type ifaceInfo struct {
	Name  string `json:"name"`
	Up    bool   `json:"up"`
	IP    string `json:"ip"`
	Rx    uint64 `json:"rx"`
	Tx    uint64 `json:"tx"`
	RxBps uint64 `json:"rx_bps"`
	TxBps uint64 `json:"tx_bps"`
}

type clientInfo struct {
	IP     string `json:"ip"`
	MAC    string `json:"mac"`
	Host   string `json:"host"`
	Iface  string `json:"iface"`
	Expiry int64  `json:"expiry"`
	Up     uint64 `json:"up"`
	Down   uint64 `json:"down"`
}

type connInfo struct {
	Src   string `json:"src"`
	Dst   string `json:"dst"`
	Proto string `json:"proto"`
	Bytes uint64 `json:"bytes"`
}

func (s *Server) monitorHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	now := time.Now()
	monMu.Lock()
	prev := monPrev
	monPrev = map[string]ifSample{}
	monMu.Unlock()

	ifaces := []ifaceInfo{}
	for _, name := range []string{"usb0", "wlan0", "wwan0"} {
		ifi, err := net.InterfaceByName(name)
		if err != nil {
			continue
		}
		fi := ifaceInfo{Name: name, Up: ifi.Flags&net.FlagUp != 0}
		if addrs, err := ifi.Addrs(); err == nil {
			for _, a := range addrs {
				if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
					fi.IP = ipn.IP.String()
					break
				}
			}
		}
		if rx, tx, ok := readDevStats(name); ok {
			fi.Rx, fi.Tx = rx, tx
			if p, ok := prev[name]; ok {
				dt := now.Sub(p.at).Seconds()
				if dt > 0 {
					fi.RxBps = uint64(float64(rx-p.rx) / dt)
					fi.TxBps = uint64(float64(tx-p.tx) / dt)
				}
			}
		}
		monMu.Lock()
		monPrev[name] = ifSample{rx: fi.Rx, tx: fi.Tx, at: now}
		monMu.Unlock()
		ifaces = append(ifaces, fi)
	}

	up := uplinkInfo()
	alerts := []string{}
	if up["iface"] == nil {
		alerts = append(alerts, "无上行（WiFi/4G 未连接）")
	}
	tempC := 0.0
	if b, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp"); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			tempC = float64(n) / 1000
		}
	}
	if tempC >= 70 {
		alerts = append(alerts, "温度过高")
	}
	if out, err := exec.Command("df", "-k", "/").Output(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) >= 2 {
			f := strings.Fields(lines[len(lines)-1])
			if len(f) >= 5 {
				pct := strings.TrimSuffix(f[4], "%")
				if n, _ := strconv.Atoi(pct); n >= 90 {
					alerts = append(alerts, "磁盘空间不足")
				}
			}
		}
	}

	recordIfaces(ifaces)
	go notifyAlerts(alerts)
	cs := clients()
	loadClientQuota()
	updateClientUsage(cs)

	writeJSON(w, http.StatusOK, map[string]any{
		"interfaces":  ifaces,
		"uplink":      up,
		"wifi":        cachedWifi(),
		"modem":       cachedModem(),
		"clients":     cs,
		"conntrack":   conntrack(),
		"connections": topConnections(10),
		"alerts":      alerts,
		"quota":       cachedQuota(),
		"time":        now.Unix(),
	})
}

func (s *Server) monitorStream(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "stream unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		rr := httptest.NewRecorder()
		s.monitorHandler(rr, r)
		fmt.Fprintf(w, "data: %s\n\n", strings.TrimSpace(rr.Body.String()))
		fl.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}

func readDevStats(name string) (uint64, uint64, bool) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, name+":") {
			continue
		}
		fields := strings.Fields(strings.Replace(line, ":", " ", 1))
		if len(fields) < 10 {
			return 0, 0, false
		}
		rx, _ := strconv.ParseUint(fields[1], 10, 64)
		tx, _ := strconv.ParseUint(fields[9], 10, 64)
		return rx, tx, true
	}
	return 0, 0, false
}

func uplinkInfo() map[string]any {
	out := map[string]any{}
	if healthy, ok := netHealth(); ok {
		out["healthy"] = healthy
	}
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 || fields[1] != "00000000" || fields[3] != "0003" {
			continue
		}
		out["iface"] = fields[0]
		out["gateway"] = hexIP(fields[2])
		break
	}
	return out
}

var (
	healthMu sync.Mutex
	healthAt time.Time
	healthOK bool
)

func netHealth() (bool, bool) {
	healthMu.Lock()
	defer healthMu.Unlock()
	if time.Since(healthAt) < 30*time.Second {
		return healthOK, true
	}
	if !hasDefaultRoute() {
		healthAt = time.Now()
		healthOK = false
		return false, true
	}
	cmd := exec.Command("ping", "-c", "1", "-W", "2", "223.5.5.5")
	healthOK = cmd.Run() == nil
	healthAt = time.Now()
	return healthOK, true
}

func hasDefaultRoute() bool {
	b, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) >= 4 && f[1] == "00000000" && f[3] == "0003" {
			return true
		}
	}
	return false
}

func hexIP(h string) string {
	if len(h) != 8 {
		return ""
	}
	b := make([]byte, 4)
	for i := 0; i < 4; i++ {
		v, _ := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		b[3-i] = byte(v)
	}
	return net.IP(b).String()
}

func clients() []clientInfo {
	seen := map[string]clientInfo{}
	for _, p := range []string{
		"/var/lib/misc/dnsmasq.leases",
		"/var/lib/NetworkManager/dnsmasq-usb0.leases",
		"/var/lib/NetworkManager/dnsmasq-wlan0.leases",
	} {
		readLeases(p, seen)
	}
	// ARP 补充（无 lease 但已通信的客户端）
	if f, err := os.Open("/proc/net/arp"); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Scan()
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 6 || fields[3] == "00:00:00:00:00:00" {
				continue
			}
			if strings.HasPrefix(fields[0], "169.254.") {
				continue
			}
			if !strings.HasPrefix(fields[0], "192.168.4.") && !strings.HasPrefix(fields[0], "192.168.68.") {
				continue
			}
			if _, ok := seen[fields[0]]; !ok {
				seen[fields[0]] = clientInfo{IP: fields[0], MAC: strings.ToLower(fields[3]), Iface: fields[5]}
			}
		}
	}
	// 同一 MAC 只保留非 link-local、带 lease 的记录
	byMAC := map[string]clientInfo{}
	for _, c := range seen {
		if strings.HasPrefix(c.IP, "169.254.") {
			continue
		}
		if !strings.HasPrefix(c.IP, "192.168.4.") && !strings.HasPrefix(c.IP, "192.168.68.") {
			continue
		}
		if c.Expiry > 0 && c.Expiry < time.Now().Unix() {
			continue
		}
		old, ok := byMAC[c.MAC]
		if !ok || (old.Expiry == 0 && c.Expiry > 0) {
			byMAC[c.MAC] = c
		}
	}
	out := []clientInfo{}
	ips := make([]string, 0, len(byMAC))
	for _, c := range byMAC {
		out = append(out, c)
		ips = append(ips, c.IP)
	}
	up, down := accountBytes(ips)
	for i := range out {
		out[i].Up = up[out[i].IP]
		out[i].Down = down[out[i].IP]
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IP < out[j].IP })
	return out
}

func readLeases(path string, out map[string]clientInfo) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 {
			continue
		}
		exp, _ := strconv.ParseInt(fields[0], 10, 64)
		host := fields[3]
		if host == "*" {
			host = ""
		}
		ip := fields[2]
		if !strings.HasPrefix(ip, "192.168.4.") && !strings.HasPrefix(ip, "192.168.68.") {
			continue
		}
		iface := "wlan0"
		if strings.HasPrefix(ip, "192.168.68.") {
			iface = "usb0"
		} else if !strings.HasPrefix(ip, "192.168.4.") {
			iface = ""
		}
		out[ip] = clientInfo{IP: ip, MAC: strings.ToLower(fields[1]), Host: host, Iface: iface, Expiry: exp}
	}
}

func accountBytes(ips []string) (map[string]uint64, map[string]uint64) {
	acctMu.Lock()
	defer acctMu.Unlock()
	if time.Since(acctAt) < 3*time.Second {
		return acctUp, acctDown
	}
	_ = exec.Command("iptables", "-t", "mangle", "-N", "UFIWEB_ACCT2").Run()
	_ = exec.Command("iptables", "-t", "mangle", "-D", "PREROUTING", "-j", "UFIWEB_ACCT").Run()
	if exec.Command("iptables", "-t", "mangle", "-C", "POSTROUTING", "-j", "UFIWEB_ACCT2").Run() != nil {
		_ = exec.Command("iptables", "-t", "mangle", "-I", "POSTROUTING", "1", "-j", "UFIWEB_ACCT2").Run()
	}
	for _, ip := range ips {
		if ip == "" {
			continue
		}
		addAcctRule("-s", ip)
		addAcctRule("-d", ip)
	}
	up := map[string]uint64{}
	down := map[string]uint64{}
	out, err := exec.Command("iptables", "-t", "mangle", "-L", "UFIWEB_ACCT2", "-v", "-n", "-x").Output()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			f := strings.Fields(line)
			if len(f) < 9 || f[2] != "RETURN" {
				continue
			}
			n, _ := strconv.ParseUint(f[1], 10, 64)
			src, dst := f[7], f[8]
			if src != "0.0.0.0/0" {
				up[src] += n
			}
			if dst != "0.0.0.0/0" {
				down[dst] += n
			}
		}
	}
	acctUp, acctDown = up, down
	acctAt = time.Now()
	return up, down
}

func addAcctRule(dir, ip string) {
	args := []string{"-t", "mangle", "-C", "UFIWEB_ACCT2", dir, ip, "-j", "RETURN"}
	if exec.Command("iptables", args...).Run() == nil {
		return
	}
	add := []string{"-t", "mangle", "-A", "UFIWEB_ACCT2", dir, ip, "-j", "RETURN"}
	_ = exec.Command("iptables", add...).Run()
}

func conntrack() map[string]any {
	b, err := os.ReadFile("/proc/net/nf_conntrack")
	if err != nil {
		return map[string]any{"available": false, "count": 0}
	}
	return map[string]any{"available": true, "count": strings.Count(string(b), "\n")}
}

func topConnections(n int) []connInfo {
	f, err := os.Open("/proc/net/nf_conntrack")
	if err != nil {
		return []connInfo{}
	}
	defer f.Close()
	byPair := map[string]connInfo{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		proto := ""
		if i := strings.Index(line, " "); i > 0 {
			proto = line[:i]
		}
		var src, dst string
		var bytes uint64
		for _, f := range strings.Fields(line) {
			switch {
			case strings.HasPrefix(f, "src="):
				if src == "" {
					src = strings.TrimPrefix(f, "src=")
				}
			case strings.HasPrefix(f, "dst="):
				if dst == "" {
					dst = strings.TrimPrefix(f, "dst=")
				}
			case strings.HasPrefix(f, "bytes="):
				v, _ := strconv.ParseUint(strings.TrimPrefix(f, "bytes="), 10, 64)
				bytes += v
			}
		}
		if src == "" || dst == "" {
			continue
		}
		key := proto + "|" + src + "|" + dst
		c := byPair[key]
		c.Proto, c.Src, c.Dst = proto, src, dst
		c.Bytes += bytes
		byPair[key] = c
	}
	list := []connInfo{}
	for _, c := range byPair {
		list = append(list, c)
	}
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if list[j].Bytes > list[i].Bytes {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Bytes > list[j].Bytes })
	if len(list) > n {
		list = list[:n]
	}
	return list
}
