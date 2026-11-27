package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"ufiweb/internal/proxy"
)

func (s *Server) proxyClient() *proxy.Client { return proxy.NewClient() }

func writeRaw(w http.ResponseWriter, code int, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(b)
}

func (s *Server) proxyOverview(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	c := s.proxyClient()
	ver, err := c.Get("/version")
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	cfg, _ := c.Get("/configs")
	conns, _ := c.Get("/connections")
	var v map[string]any
	_ = json.Unmarshal(ver, &v)
	var cm map[string]any
	_ = json.Unmarshal(cfg, &cm)
	var cc struct {
		DownloadTotal int64 `json:"downloadTotal"`
		UploadTotal   int64 `json:"uploadTotal"`
		Connections   []any `json:"connections"`
	}
	_ = json.Unmarshal(conns, &cc)
	writeJSON(w, http.StatusOK, map[string]any{
		"version":     v,
		"configs":     cm,
		"traffic":     map[string]any{"up": cc.UploadTotal, "down": cc.DownloadTotal},
		"connections": len(cc.Connections),
	})
}

func (s *Server) proxyProxies(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	b, err := s.proxyClient().Get("/proxies")
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeRaw(w, http.StatusOK, b)
}

func (s *Server) proxySelect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		Group string `json:"group"`
		Name  string `json:"name"`
	}
	if err := decode(r, &b); err != nil || b.Group == "" || b.Name == "" {
		writeErr(w, http.StatusBadRequest, "group and name required")
		return
	}
	if err := s.proxyClient().Send(http.MethodPut, "/proxies/"+url.PathEscape(b.Group), map[string]string{"name": b.Name}); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) proxyDelay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		Name    string `json:"name"`
		URL     string `json:"url"`
		Timeout int    `json:"timeout"`
	}
	if err := decode(r, &b); err != nil || b.Name == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	if b.URL == "" {
		b.URL = "http://www.gstatic.com/generate_204"
	}
	if b.Timeout <= 0 {
		b.Timeout = 5000
	}
	path := "/proxies/" + url.PathEscape(b.Name) + "/delay?timeout=" + itoa(b.Timeout) + "&url=" + url.QueryEscape(b.URL)
	out, err := s.proxyClient().Get(path)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeRaw(w, http.StatusOK, out)
}

func (s *Server) proxyRules(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	b, err := s.proxyClient().Get("/rules")
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeRaw(w, http.StatusOK, b)
}

func (s *Server) proxyConnections(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		b, err := s.proxyClient().Get("/connections")
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeRaw(w, http.StatusOK, b)
	case http.MethodDelete:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/api/proxy/connections/")
		path := "/connections"
		if id != "" {
			path += "/" + url.PathEscape(id)
		}
		if err := s.proxyClient().Send(http.MethodDelete, path, nil); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func (s *Server) proxyRuntime(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	c := s.proxyClient()
	switch r.Method {
	case http.MethodGet:
		b, err := c.Get("/configs")
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeRaw(w, http.StatusOK, b)
	case http.MethodPatch, http.MethodPost:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var b map[string]any
		if err := decode(r, &b); err != nil {
			writeErr(w, http.StatusBadRequest, "json")
			return
		}
		if err := c.Send(http.MethodPatch, "/configs", b); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func (s *Server) proxyProviders(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	c := s.proxyClient()
	if r.Method == http.MethodGet {
		b, err := c.Get("/providers/proxies")
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeRaw(w, http.StatusOK, b)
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
		Name   string `json:"name"`
		Action string `json:"action"` // update|healthcheck
	}
	if err := decode(r, &b); err != nil || b.Name == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	switch b.Action {
	case "healthcheck":
		if _, err := c.Get("/providers/proxies/" + url.PathEscape(b.Name) + "/healthcheck"); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
	default:
		if err := c.Send(http.MethodPut, "/providers/proxies/"+url.PathEscape(b.Name), nil); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) proxyLogs(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	level := r.URL.Query().Get("level")
	if level == "" {
		level = "info"
	}
	logs, err := s.proxyClient().Logs(level, 2, 200)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	if logs == nil {
		logs = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": logs})
}

func (s *Server) proxyDNS(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	b, err := s.proxyClient().Get("/dns/query?name=" + url.QueryEscape(name))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeRaw(w, http.StatusOK, b)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
