package api

import (
	"net/http"
	"os"
	"path/filepath"

	"ufiweb/internal/storage"
)

func (s *Server) msdHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	image := filepath.Join(s.images, "usb.img")
	cfg := storage.LoadMSD()
	switch r.Method {
	case http.MethodGet:
		var actual int64
		if st, err := os.Stat(image); err == nil {
			actual = st.Size() >> 20
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"size_mb":   cfg.SizeMB,
			"actual_mb": actual,
			"path":      image,
			"bound":     msdBound(),
		})
	case http.MethodPost:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var b struct {
			SizeMB int `json:"size_mb"`
		}
		if err := decode(r, &b); err != nil {
			writeErr(w, http.StatusBadRequest, "json")
			return
		}
		if msdBound() {
			writeErr(w, http.StatusConflict, "U 盘正在导出，请先切换到 P0 再改容量")
			return
		}
		if err := storage.SaveMSD(b.SizeMB); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := storage.EnsureMSDImage(image, b.SizeMB); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "size_mb": b.SizeMB})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func msdBound() bool {
	_, err := os.Stat("/sys/kernel/config/usb_gadget/g1/functions/mass_storage.0")
	return err == nil
}
