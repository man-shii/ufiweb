package api

import (
	"net/http"
)

func (s *Server) openapiHandler(w http.ResponseWriter, r *http.Request) {
	paths := map[string]any{}
	for _, p := range []string{
		"/api/health", "/api/status", "/api/monitor", "/api/monitor/history",
		"/api/clients", "/api/backup", "/api/diagnostics", "/api/update",
		"/api/cellular/status", "/api/cellular/data", "/api/cellular/sms",
		"/api/proxy/overview", "/api/proxy/config", "/api/proxy/subscription-auto",
		"/api/remote", "/api/frp", "/api/wifi/status", "/api/uplink",
		"/api/auth/sessions", "/api/audit", "/api/tokens", "/api/alerts-config",
		"/api/performance", "/api/tls", "/api/openapi.json",
	} {
		paths[p] = map[string]any{"get": map[string]any{"summary": p}, "post": map[string]any{"summary": p + " (write)"}}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"openapi": "3.0.0",
		"info":    map[string]any{"title": "UFIWeb API", "version": s.version},
		"paths":   paths,
	})
}
