package api

import (
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"time"
)

const duckyHistoryPath = "/var/lib/ufiweb/ducky-history.json"

type duckyHistoryEntry struct {
	Time    int64  `json:"time"`
	Payload string `json:"payload"`
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
}

var duckyHistoryMu sync.Mutex

func appendDuckyHistory(payload string, err error) {
	duckyHistoryMu.Lock()
	defer duckyHistoryMu.Unlock()
	list := readDuckyHistoryLocked()
	e := duckyHistoryEntry{Time: time.Now().Unix(), Payload: payload, OK: err == nil}
	if err != nil {
		e.Error = err.Error()
	}
	list = append([]duckyHistoryEntry{e}, list...)
	if len(list) > 30 {
		list = list[:30]
	}
	b, _ := json.MarshalIndent(list, "", "  ")
	_ = os.MkdirAll("/var/lib/ufiweb", 0o755)
	_ = os.WriteFile(duckyHistoryPath, b, 0o644)
}

func readDuckyHistory() []duckyHistoryEntry {
	duckyHistoryMu.Lock()
	defer duckyHistoryMu.Unlock()
	return readDuckyHistoryLocked()
}

func readDuckyHistoryLocked() []duckyHistoryEntry {
	b, err := os.ReadFile(duckyHistoryPath)
	if err != nil {
		return []duckyHistoryEntry{}
	}
	var list []duckyHistoryEntry
	_ = json.Unmarshal(b, &list)
	return list
}

func (s *Server) duckyHistory(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": readDuckyHistory()})
}
