package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"ufiweb/internal/auth"
	"ufiweb/internal/config"
)

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

func (s *Server) bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
}

func (s *Server) tokenScope(r *http.Request) string {
	t := s.bearerToken(r)
	if t == "" {
		return ""
	}
	h := hashToken(t)
	now := time.Now().Unix()
	for _, x := range s.cfg.APITokens {
		if subtle.ConstantTimeCompare([]byte(x.Hash), []byte(h)) == 1 {
			if x.Expires > 0 && now > x.Expires {
				return ""
			}
			if x.Scope == "" {
				return "admin"
			}
			return x.Scope
		}
	}
	return ""
}

func (s *Server) tokenValid(r *http.Request) bool {
	return s.tokenScope(r) != ""
}

func (s *Server) tokensHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items := make([]map[string]any, 0, len(s.cfg.APITokens))
		for _, x := range s.cfg.APITokens {
			scope := x.Scope
			if scope == "" {
				scope = "admin"
			}
			items = append(items, map[string]any{
				"name": x.Name, "scope": scope, "created": x.Created,
				"expires": x.Expires, "last_used": x.LastUsed,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var b struct {
			Name         string `json:"name"`
			Scope        string `json:"scope"`
			ExpiresHours int    `json:"expires_hours"`
		}
		if err := decode(r, &b); err != nil || strings.TrimSpace(b.Name) == "" {
			writeErr(w, http.StatusBadRequest, "name required")
			return
		}
		if b.Scope == "" {
			b.Scope = "admin"
		}
		if b.Scope != "admin" && b.Scope != "readonly" {
			writeErr(w, http.StatusBadRequest, "scope must be admin or readonly")
			return
		}
		var exp int64
		if b.ExpiresHours > 0 {
			exp = time.Now().Add(time.Duration(b.ExpiresHours) * time.Hour).Unix()
		} else if b.ExpiresHours < 0 {
			exp = time.Now().Add(-time.Hour).Unix()
		}
		raw := make([]byte, 24)
		_, _ = rand.Read(raw)
		token := "ufi_" + hex.EncodeToString(raw)
		s.cfg.APITokens = append(s.cfg.APITokens, config.APIToken{
			Name: strings.TrimSpace(b.Name), Hash: hashToken(token),
			Created: time.Now().Unix(), Scope: b.Scope, Expires: exp,
		})
		if err := s.cfg.Save(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		audit("api_token_create", b.Name+" "+b.Scope, true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": token, "name": b.Name, "scope": b.Scope})
	case http.MethodDelete:
		name := r.URL.Query().Get("name")
		out := s.cfg.APITokens[:0]
		for _, x := range s.cfg.APITokens {
			if x.Name != name {
				out = append(out, x)
			}
		}
		s.cfg.APITokens = out
		_ = s.cfg.Save()
		audit("api_token_delete", name, true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func tokenSession() *auth.Session {
	return &auth.Session{CSRF: ""}
}
