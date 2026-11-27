package api

import (
	"net/http"
	"os/exec"
)

func (s *Server) serialStatus(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	getty := exec.Command("systemctl", "is-active", "serial-getty@ttyMSM0").Run() == nil
	writeJSON(w, http.StatusOK, map[string]any{
		"port":  "/dev/ttyMSM0",
		"getty": getty,
		"mode":  "ready", // 串口 WS 复用 /api/terminal/ws?mode=serial（后续版本）
	})
}
