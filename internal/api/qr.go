package api

import (
	"net/http"

	qrcode "github.com/skip2/go-qrcode"
)

func (s *Server) qrHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	text := r.URL.Query().Get("text")
	if text == "" || len(text) > 512 {
		writeErr(w, http.StatusBadRequest, "text required")
		return
	}
	png, err := qrcode.Encode(text, qrcode.Medium, 256)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}
