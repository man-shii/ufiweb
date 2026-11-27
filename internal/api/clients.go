package api

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"ufiweb/internal/netcfg"
)

var macRegexp = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)

func (s *Server) clientsHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{"blocked": netcfg.LoadBlocked(), "qos": netcfg.LoadQoS()})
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
		MAC      string `json:"mac"`
		Blocked  bool   `json:"blocked"`
		DownKbps int    `json:"down_kbps"`
		UpKbps   int    `json:"up_kbps"`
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
	if b.DownKbps > 0 || b.UpKbps > 0 {
		q := netcfg.LoadQoS()
		q[mac] = netcfg.QoS{DownKbps: b.DownKbps, UpKbps: b.UpKbps}
		if err := netcfg.SaveQoS(q); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		netcfg.ApplyQoS()
		audit("client_qos", fmt.Sprintf("%s down=%d up=%d", mac, b.DownKbps, b.UpKbps), true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "qos": netcfg.LoadQoS()})
		return
	}
	if b.DownKbps == 0 && b.UpKbps == 0 {
		q := netcfg.LoadQoS()
		delete(q, mac)
		_ = netcfg.SaveQoS(q)
		netcfg.ApplyQoS()
	}
	list := netcfg.LoadBlocked()
	out := list[:0]
	exists := false
	for _, x := range list {
		if strings.EqualFold(x, mac) {
			exists = true
			if b.Blocked {
				out = append(out, mac)
			}
			continue
		}
		out = append(out, x)
	}
	if b.Blocked && !exists {
		out = append(out, mac)
	}
	if err := netcfg.SaveBlocked(out); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	netcfg.ApplyBlocked()
	audit("client_block", mac+"="+boolStr(b.Blocked), true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "blocked": out})
}
