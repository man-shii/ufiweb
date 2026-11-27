package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const auditPath = "/var/lib/ufiweb/audit.jsonl"

type auditEntry struct {
	Time   int64  `json:"time"`
	Event  string `json:"event"`
	Detail string `json:"detail"`
	OK     bool   `json:"ok"`
}

var auditMu sync.Mutex

func audit(event, detail string, ok bool) {
	auditMu.Lock()
	defer auditMu.Unlock()
	_ = os.MkdirAll("/var/lib/ufiweb", 0o755)
	if st, err := os.Stat(auditPath); err == nil && st.Size() > 2<<20 {
		_ = os.Rename(auditPath, auditPath+".1")
	}
	f, err := os.OpenFile(auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(auditEntry{Time: time.Now().Unix(), Event: event, Detail: detail, OK: ok})
	_, _ = f.Write(append(b, '\n'))
}

func readAudit(limit int, event, q string) []auditEntry {
	f, err := os.Open(auditPath)
	if err != nil {
		return []auditEntry{}
	}
	defer f.Close()
	lines := []string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	out := []auditEntry{}
	start := len(lines) - limit
	if start < 0 {
		start = 0
	}
	for i := len(lines) - 1; i >= start; i-- {
		var e auditEntry
		if json.Unmarshal([]byte(lines[i]), &e) == nil {
			if event != "" && !strings.Contains(e.Event, event) {
				continue
			}
			if q != "" && !strings.Contains(e.Detail, q) {
				continue
			}
			out = append(out, e)
		}
	}
	return out
}

func (s *Server) auditHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": readAudit(limit, r.URL.Query().Get("event"), r.URL.Query().Get("q"))})
}

func (s *Server) sessionsHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	cur := ""
	if c, err := r.Cookie("ufiweb_session"); err == nil {
		cur = c.Value
	}
	switch r.Method {
	case http.MethodGet:
		list := s.sessions.List()
		for i := range list {
			list[i].ID = maskID(list[i].ID)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": list, "current": maskID(cur)})
	case http.MethodDelete:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		n := s.sessions.RevokeAll(cur)
		audit("sessions_revoke", strings.TrimSpace(r.URL.Query().Get("scope")), true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "revoked": n})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func maskID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8] + "…"
}
