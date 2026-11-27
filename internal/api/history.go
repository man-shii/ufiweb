package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

const historyPath = "/var/lib/ufiweb/traffic-history.jsonl"

type ifaceCount struct {
	Rx uint64 `json:"rx"`
	Tx uint64 `json:"tx"`
}
type trafficSample struct {
	T      int64                 `json:"t"`
	Ifaces map[string]ifaceCount `json:"ifaces"`
}

var (
	histMu   sync.Mutex
	histLast time.Time
)

func HistoryLoop() {
	for {
		ifs := []ifaceInfo{}
		for _, name := range []string{"usb0", "wlan0", "wwan0"} {
			if rx, tx, ok := readDevStats(name); ok {
				ifs = append(ifs, ifaceInfo{Name: name, Rx: rx, Tx: tx})
			}
		}
		if len(ifs) > 0 {
			recordIfaces(ifs)
		}
		time.Sleep(60 * time.Second)
	}
}

func recordIfaces(ifs []ifaceInfo) {
	histMu.Lock()
	defer histMu.Unlock()
	if time.Since(histLast) < 60*time.Second {
		return
	}
	histLast = time.Now()
	s := trafficSample{T: time.Now().Unix(), Ifaces: map[string]ifaceCount{}}
	for _, i := range ifs {
		s.Ifaces[i.Name] = ifaceCount{Rx: i.Rx, Tx: i.Tx}
	}
	b, _ := json.Marshal(s)
	f, err := os.OpenFile(historyPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
	trimHistory()
}

func trimHistory() {
	f, err := os.Open(historyPath)
	if err != nil {
		return
	}
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	_ = f.Close()
	if len(lines) <= 10080 {
		return
	}
	tmp := historyPath + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return
	}
	for _, l := range lines[len(lines)-10080:] {
		_, _ = out.WriteString(l + "\n")
	}
	_ = out.Close()
	_ = os.Rename(tmp, historyPath)
}

func readHistory(hours int) []trafficSample {
	if hours < 1 || hours > 168 {
		hours = 24
	}
	cutoff := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	f, err := os.Open(historyPath)
	if err != nil {
		return []trafficSample{}
	}
	defer f.Close()
	out := []trafficSample{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var s trafficSample
		if json.Unmarshal(sc.Bytes(), &s) == nil && s.T >= cutoff {
			out = append(out, s)
		}
	}
	return out
}

func (s *Server) historyHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	writeJSON(w, http.StatusOK, map[string]any{"items": readHistory(hours), "quota": quotaInfo()})
}

func quotaInfo() map[string]any {
	cfg := cellularCfg{CycleDay: 1}
	if b, err := os.ReadFile(cellularPath); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), cfg.CycleDay, 0, 0, 0, 0, now.Location())
	if start.After(now) {
		start = start.AddDate(0, -1, 0)
	}
	var used uint64
	var prev uint64
	first := true
	for _, s := range readHistory(24 * 35) {
		w := s.Ifaces["wwan0"]
		total := w.Rx + w.Tx
		if s.T >= start.Unix() {
			if !first && total > prev {
				used += total - prev
			}
			prev = total
			first = false
		}
	}
	limit := cfg.LimitGB * 1e9
	pct := 0.0
	if limit > 0 {
		pct = float64(used) / limit * 100
	}
	blocked := cfg.Enforce && limit > 0 && float64(used) >= limit
	applyQuotaBlock(blocked)
	return map[string]any{
		"limit_gb": cfg.LimitGB, "cycle_day": cfg.CycleDay, "used_gb": float64(used) / 1e9,
		"percent": pct, "enforce": cfg.Enforce, "blocked": blocked,
	}
}

func applyQuotaBlock(blocked bool) {
	_ = exec.Command("iptables", "-N", "UFIWEB_QUOTA").Run()
	_ = exec.Command("iptables", "-C", "FORWARD", "-j", "UFIWEB_QUOTA").Run()
	if exec.Command("iptables", "-C", "FORWARD", "-j", "UFIWEB_QUOTA").Run() != nil {
		_ = exec.Command("iptables", "-I", "FORWARD", "1", "-j", "UFIWEB_QUOTA").Run()
	}
	_ = exec.Command("iptables", "-F", "UFIWEB_QUOTA").Run()
	if blocked {
		for _, dev := range []string{"wlan0", "wwan0"} {
			_ = exec.Command("iptables", "-A", "UFIWEB_QUOTA", "-o", dev, "-j", "DROP").Run()
		}
	}
}
