package api

import (
	"net/http"
	"strings"

	"ufiweb/internal/storage"
)

func (s *Server) imagesHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := storage.ListImages(s.images)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var b struct {
			Name   string `json:"name"`
			SizeMB int    `json:"size_mb"`
		}
		if err := decode(r, &b); err != nil {
			writeErr(w, http.StatusBadRequest, "json")
			return
		}
		name, err := storage.CreateImage(s.images, b.Name, b.SizeMB)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func (s *Server) imageHandler(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/storage/images/")
	if name == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodDelete {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := storage.DeleteImage(s.images, name); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
