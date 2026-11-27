package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"ufiweb/internal/netcfg"
)

const clientQuotaPath = "/etc/ufiweb/client-quota.json"
const clientUsagePath = "/var/lib/ufiweb/client-usage.json"

type clientQuota struct {
	LimitGB float64 `json:"limit_gb"`
}
type clientUsage struct {
	Month string `json:"month"`
	Bytes uint64 `json:"bytes"`
	Up    uint64 `json:"up"`
	Down  uint64 `json:"down"`
}

var (
	usageMu   sync.Mutex
	usageMap  map[string]*clientUsage
	quotaMap  map[string]clientQuota
	usageAt   time.Time
	lastBlock map[string]bool
)

func loadJSON(path string, v any) {
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, v)
	}
}

func saveJSON(path string, v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	_ = os.WriteFile(path, b, 0o600)
}

func loadClientQuota() {
	usageMu.Lock()
	defer usageMu.Unlock()
	if quotaMap == nil {
		quotaMap = map[string]clientQuota{}
		loadJSON(clientQuotaPath, &quotaMap)
	}
	if usageMap == nil {
		usageMap = map[string]*clientUsage{}
		loadJSON(clientUsagePath, &usageMap)
		lastBlock = map[string]bool{}
	}
}

func updateClientUsage(cs []clientInfo) {
	usageMu.Lock()
	defer usageMu.Unlock()
	month := time.Now().Format("2006-01")
	now := time.Now()
	for _, c := range cs {
		u := usageMap[c.MAC]
		if u == nil {
			u = &clientUsage{Month: month}
			usageMap[c.MAC] = u
		}
		if u.Month != month {
			u.Month, u.Bytes, u.Up, u.Down = month, 0, 0, 0
		}
		total := c.Up + c.Down
		lastTotal := u.Up + u.Down
		if total > lastTotal {
			u.Bytes += total - lastTotal
		}
		u.Up, u.Down = c.Up, c.Down
	}
	if time.Since(usageAt) > 60*time.Second {
		usageAt = now
		saveJSON(clientUsagePath, usageMap)
	}
	for mac, q := range quotaMap {
		if q.LimitGB <= 0 {
			continue
		}
		u := usageMap[mac]
		if u != nil && float64(u.Bytes) >= q.LimitGB*1e9 && !lastBlock[mac] {
			list := netcfg.LoadBlocked()
			found := false
			for _, x := range list {
				if strings.EqualFold(x, mac) {
					found = true
				}
			}
			if !found {
				_ = netcfg.SaveBlocked(append(list, mac))
			}
			netcfg.ApplyBlocked()
			lastBlock[mac] = true
			audit("client_quota_block", mac, true)
		}
	}
}

func (s *Server) clientQuotaHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	loadClientQuota()
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{"quota": quotaMap, "usage": usageMap})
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
	var b struct {
		MAC     string  `json:"mac"`
		LimitGB float64 `json:"limit_gb"`
		Reset   bool    `json:"reset"`
	}
	if err := decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	mac := strings.ToLower(strings.TrimSpace(b.MAC))
	if !macRegexp.MatchString(mac) {
		writeErr(w, http.StatusBadRequest, "bad mac")
		return
	}
	usageMu.Lock()
	if b.Reset {
		delete(usageMap, mac)
		lastBlock[mac] = false
	}
	if b.LimitGB <= 0 {
		delete(quotaMap, mac)
	} else {
		quotaMap[mac] = clientQuota{LimitGB: b.LimitGB}
	}
	saveJSON(clientQuotaPath, quotaMap)
	saveJSON(clientUsagePath, usageMap)
	usageMu.Unlock()
	if b.Reset || b.LimitGB <= 0 {
		list := netcfg.LoadBlocked()
		out := list[:0]
		for _, x := range list {
			if !strings.EqualFold(x, mac) {
				out = append(out, x)
			}
		}
		_ = netcfg.SaveBlocked(out)
		netcfg.ApplyBlocked()
	}
	audit("client_quota", fmt.Sprintf("%s=%.3fGB", mac, b.LimitGB), true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "quota": quotaMap, "usage": usageMap})
}
