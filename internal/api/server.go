package api

import (
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"ufiweb/internal/auth"
	"ufiweb/internal/config"
	"ufiweb/internal/ducky"
	"ufiweb/internal/gadget"
	"ufiweb/internal/netcfg"
	"ufiweb/internal/payloads"
	"ufiweb/internal/status"
)

type Deps struct {
	Config     *config.Config
	ConfigPath string
	Version    string
	Dist       fs.FS
	Gadget     *gadget.Manager
	Ducky      *ducky.Runner
	Payloads   *payloads.Store
	HIDPath    string
	ImagesDir  string
}

type Server struct {
	cfg      *config.Config
	cfgPath  string
	version  string
	sessions *auth.Manager
	dist     fs.FS
	gm       *gadget.Manager
	ducky    *ducky.Runner
	payloads *payloads.Store
	hidPath  string
	images   string
	auto     *autoRunner
	button   chan struct{}

	mu    sync.Mutex
	fails map[string]*failEntry
}

type failEntry struct {
	count int
	until time.Time
}

func New(d Deps) *Server {
	s := &Server{
		cfg:      d.Config,
		cfgPath:  d.ConfigPath,
		version:  d.Version,
		sessions: auth.NewManager(),
		dist:     d.Dist,
		gm:       d.Gadget,
		ducky:    d.Ducky,
		payloads: d.Payloads,
		hidPath:  d.HIDPath,
		images:   d.ImagesDir,
		fails:    make(map[string]*failEntry),
		button:   make(chan struct{}, 1),
	}
	s.auto = newAuto(d.Ducky, d.Payloads, d.HIDPath)
	go s.auto.Loop()
	go netcfg.SharingLoop()
	go netcfg.Watchdog()
	go netcfg.AutoLED()
	go StartDoHIfEnabled()
	go HistoryLoop()
	go netcfg.ApplyBlocked()
	go netcfg.ApplyQoS()
	go SubscriptionAutoLoop()
	go netcfg.ApplySavedGovernor()
	go netcfg.ApplySavedIsolation()
	go RestorePersistedFeatures()
	go EnsureDNSLog()
	go HealthLoop()
	go MDNSLoop()
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.health)
	mux.HandleFunc("/api/auth/setup", s.setup)
	mux.HandleFunc("/api/auth/login", s.login)
	mux.HandleFunc("/api/auth/logout", s.logout)
	mux.HandleFunc("/api/auth/totp", s.totpHandler)
	mux.HandleFunc("/api/auth/totp/recovery", s.totpRecoveryHandler)
	mux.HandleFunc("/api/auth/sessions", s.sessionsHandler)
	mux.HandleFunc("/api/audit", s.auditHandler)
	mux.HandleFunc("/api/clients", s.clientsHandler)
	mux.HandleFunc("/api/clients/quota", s.clientQuotaHandler)
	mux.HandleFunc("/api/tokens", s.tokensHandler)
	mux.HandleFunc("/api/alerts-config", s.alertsConfigHandler)
	mux.HandleFunc("/api/proxy/subscription-auto", s.subscriptionAutoHandler)
	mux.HandleFunc("/api/performance", s.performanceHandler)
	mux.HandleFunc("/api/wifi/isolation", s.isolationHandler)
	mux.HandleFunc("/api/tls", s.tlsHandler)
	mux.HandleFunc("/api/openapi.json", s.openapiHandler)
	mux.HandleFunc("/api/proxy/latency", s.latencyHandler)
	mux.HandleFunc("/api/proxy/transparent", s.transparentHandler)
	mux.HandleFunc("/api/wg-server", s.wgServerHandler)
	mux.HandleFunc("/api/wg-server/peer", s.wgPeerHandler)
	mux.HandleFunc("/api/alerts/test", s.alertTestHandler)
	mux.HandleFunc("/portal", s.portalHandler)
	mux.HandleFunc("/generate_204", s.captiveHandler)
	mux.HandleFunc("/hotspot-detect.html", s.captiveHandler)
	mux.HandleFunc("/ncsi.txt", s.captiveHandler)
	mux.HandleFunc("/api/monitor/history", s.historyHandler)
	mux.HandleFunc("/api/auth/me", s.me)
	mux.HandleFunc("/api/status", s.statusHandler)
	mux.HandleFunc("/api/monitor", s.monitorHandler)
	mux.HandleFunc("/api/monitor/stream", s.monitorStream)
	mux.HandleFunc("/api/uplink", s.uplinkHandler)
	mux.HandleFunc("/api/backup", s.backupHandler)
	mux.HandleFunc("/api/factory", s.factoryHandler)
	mux.HandleFunc("/api/diagnostics", s.diagnosticsHandler)
	mux.HandleFunc("/api/tools", s.toolsHandler)
	mux.HandleFunc("/api/dns", s.dnsHandler)
	mux.HandleFunc("/api/update", s.updateHandler)
	mux.HandleFunc("/api/rollback", s.rollbackHandler)
	mux.HandleFunc("/api/led-auto", s.ledAutoHandler)
	mux.HandleFunc("/api/qr", s.qrHandler)
	mux.HandleFunc("/api/doh", s.dohHandler)
	mux.HandleFunc("/api/dns/log", s.dnsLogHandler)
	mux.HandleFunc("/api/gadget", s.gadgetHandler)
	mux.HandleFunc("/api/gadget/apply", s.gadgetApply)
	mux.HandleFunc("/api/ducky/payloads", s.payloadsHandler)
	mux.HandleFunc("/api/ducky/payloads/", s.payloadHandler)
	mux.HandleFunc("/api/ducky/validate", s.duckyValidate)
	mux.HandleFunc("/api/ducky/run", s.duckyRun)
	mux.HandleFunc("/api/ducky/stop", s.duckyStop)
	mux.HandleFunc("/api/ducky/status", s.duckyStatus)
	mux.HandleFunc("/api/ducky/auto", s.duckyAuto)
	mux.HandleFunc("/api/ducky/loot", s.duckyLoot)
	mux.HandleFunc("/api/ducky/button", s.duckyButton)
	mux.HandleFunc("/api/ducky/history", s.duckyHistory)
	mux.HandleFunc("/api/storage/images", s.imagesHandler)
	mux.HandleFunc("/api/storage/images/", s.imageHandler)
	mux.HandleFunc("/api/storage/msd", s.msdHandler)
	mux.HandleFunc("/api/wifi/scan", s.wifiScan)
	mux.HandleFunc("/api/wifi/status", s.wifiStatus)
	mux.HandleFunc("/api/wifi/connect", s.wifiConnect)
	mux.HandleFunc("/api/wifi/disconnect", s.wifiDisconnect)
	mux.HandleFunc("/api/wifi/ap", s.wifiAP)
	mux.HandleFunc("/api/cellular/status", s.cellularStatus)
	mux.HandleFunc("/api/cellular/apn", s.cellularAPNSet)
	mux.HandleFunc("/api/cellular/connect", s.cellularConnect)
	mux.HandleFunc("/api/cellular/sms", s.cellularSMS)
	mux.HandleFunc("/api/cellular/ussd", s.cellularUSSD)
	mux.HandleFunc("/api/cellular/data", s.cellularData)
	proxyStatus, proxyConfig, proxyReload := s.proxyHandlers()
	mux.HandleFunc("/api/proxy/status", proxyStatus)
	mux.HandleFunc("/api/proxy/config", proxyConfig)
	mux.HandleFunc("/api/proxy/reload", proxyReload)
	mux.HandleFunc("/api/proxy/overview", s.proxyOverview)
	mux.HandleFunc("/api/proxy/proxies", s.proxyProxies)
	mux.HandleFunc("/api/proxy/proxies/select", s.proxySelect)
	mux.HandleFunc("/api/proxy/proxies/delay", s.proxyDelay)
	mux.HandleFunc("/api/proxy/rules", s.proxyRules)
	mux.HandleFunc("/api/proxy/connections", s.proxyConnections)
	mux.HandleFunc("/api/proxy/connections/", s.proxyConnections)
	mux.HandleFunc("/api/proxy/runtime", s.proxyRuntime)
	mux.HandleFunc("/api/proxy/providers", s.proxyProviders)
	mux.HandleFunc("/api/proxy/logs", s.proxyLogs)
	mux.HandleFunc("/api/proxy/dns", s.proxyDNS)
	mux.HandleFunc("/api/proxy/wireguard", s.wireguardHandler)
	mux.HandleFunc("/api/proxy/wireguard/keygen", s.wireguardKeygen)
	mux.HandleFunc("/api/proxy/subscription", s.subscriptionHandler)
	mux.HandleFunc("/api/proxy/tun", s.tunHandler)
	mux.HandleFunc("/api/routing", s.routingHandler)
	mux.HandleFunc("/api/routing/diagnose", s.routingDiagnose)
	mux.HandleFunc("/api/system/info", s.systemInfo)
	mux.HandleFunc("/api/system/logs", s.systemLogs)
	mux.HandleFunc("/api/system/reboot", s.systemReboot)
	mux.HandleFunc("/api/led", s.ledHandler)
	mux.HandleFunc("/api/terminal/ticket", s.terminalTicket)
	mux.HandleFunc("/api/terminal/ws", s.terminalWS)
	mux.HandleFunc("/api/terminal/serial", s.serialStatus)
	mux.HandleFunc("/api/ssh", s.sshStatus)
	mux.HandleFunc("/api/ssh/toggle", s.sshToggle)
	mux.HandleFunc("/api/ssh/keys", s.sshKeys)
	mux.HandleFunc("/api/remote", s.remoteHandler)
	mux.HandleFunc("/api/remote/keygen", s.remoteKeygen)
	mux.HandleFunc("/api/frp", s.frpHandler)
	mux.Handle("/", s.staticHandler())
	return s.headers(mux)
}

func (s *Server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' ws: wss:")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	out := map[string]any{
		"ok":      true,
		"setup":   s.cfg.AdminPassword != "",
		"version": s.version,
	}
	if r.URL.Query().Get("deep") == "1" {
		out["deep"] = deepHealth()
	}
	writeJSON(w, http.StatusOK, out)
}

type credentials struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "origin")
		return
	}
	if s.cfg.AdminPassword != "" {
		writeErr(w, http.StatusConflict, "already setup")
		return
	}
	var c credentials
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if len(c.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "password too short (min 8)")
		return
	}
	s.cfg.AdminPassword = auth.HashPassword(c.Password)
	if err := s.cfg.Save(); err != nil {
		writeErr(w, http.StatusInternalServerError, "save config")
		return
	}
	s.issue(w, r)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "origin")
		return
	}
	ip := clientIP(r)
	if !s.allowed(ip) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	var c credentials
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if s.cfg.AdminPassword == "" {
		writeErr(w, http.StatusPreconditionRequired, "setup required")
		return
	}
	if !auth.VerifyPassword(s.cfg.AdminPassword, c.Password) {
		audit("login_failed", ip, false)
		s.fail(ip)
		writeErr(w, http.StatusUnauthorized, "wrong password")
		return
	}
	if s.cfg.TOTPEnabled {
		counter, ok := auth.TOTPCounter(s.cfg.TOTPSecret, c.Code)
		if ok {
			if counter <= s.cfg.TOTPLast {
				audit("totp_replay", ip, false)
				s.fail(ip)
				writeErr(w, http.StatusUnauthorized, "totp code reused")
				return
			}
			s.cfg.TOTPLast = counter
			_ = s.cfg.Save()
		} else {
			var used bool
			s.cfg.TOTPRecovery, used = auth.ConsumeRecovery(s.cfg.TOTPRecovery, c.Code)
			if !used {
				audit("totp_failed", ip, false)
				s.fail(ip)
				writeErr(w, http.StatusUnauthorized, "totp code required")
				return
			}
			_ = s.cfg.Save()
			audit("totp_recovery_used", ip, true)
		}
	}
	audit("login", ip, true)
	s.ok(ip)
	s.issue(w, r)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if c, err := r.Cookie("ufiweb_session"); err == nil {
		s.sessions.Delete(c.Value)
	}
	audit("logout", clientIP(r), true)
	expire(w, "ufiweb_session")
	expire(w, "ufiweb_csrf")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	setup := s.cfg.AdminPassword != ""
	resp := map[string]any{"setup": setup, "authenticated": false, "totp": s.cfg.TOTPEnabled}
	if c, err := r.Cookie("ufiweb_session"); err == nil {
		if sess, ok := s.sessions.Get(c.Value); ok {
			resp["authenticated"] = true
			resp["csrf"] = sess.CSRF
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) issue(w http.ResponseWriter, r *http.Request) {
	id, csrf := s.sessions.Create()
	http.SetCookie(w, &http.Cookie{
		Name: "ufiweb_session", Value: id, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: 12 * 3600, Secure: r.TLS != nil,
	})
	http.SetCookie(w, &http.Cookie{
		Name: "ufiweb_csrf", Value: csrf, Path: "/", HttpOnly: false,
		SameSite: http.SameSiteStrictMode, MaxAge: 12 * 3600, Secure: r.TLS != nil,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "csrf": csrf})
}

func (s *Server) statusHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if !s.readAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, status.Gather(s.version, s.cfg.AdminPassword != ""))
}

func (s *Server) gadgetHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if !s.readAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   status.GadgetStatus(),
		"applying": s.gm.Applying(),
		"error":    s.gm.Error(),
		"pending":  gadget.PendingPreset(),
	})
}

func (s *Server) gadgetApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var body struct {
		Preset string `json:"preset"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if body.Preset == "p0" {
		gadget.ResetPreset()
	} else if err := gadget.SetPreset(body.Preset); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	go func() {
		// 先把 202 响应发出去，再重启
		time.Sleep(800 * time.Millisecond)
		_ = exec.Command("/usr/bin/systemctl", "reboot").Run()
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "reboot": true})
}

func (s *Server) writeAllowed(r *http.Request) (*auth.Session, bool) {
	if scope := s.tokenScope(r); scope != "" {
		if scope == "readonly" {
			return nil, false
		}
		return tokenSession(), true
	}
	if !sameOrigin(r) {
		return nil, false
	}
	c, err := r.Cookie("ufiweb_session")
	if err != nil {
		return nil, false
	}
	sess, ok := s.sessions.Get(c.Value)
	if !ok {
		return nil, false
	}
	if r.Header.Get("X-UFIWeb-CSRF") != sess.CSRF {
		return nil, false
	}
	return sess, true
}

func (s *Server) adminAllowed(r *http.Request) bool {
	if scope := s.tokenScope(r); scope == "readonly" {
		return false
	}
	return s.authed(r)
}

func (s *Server) readAllowed(r *http.Request) bool {
	if s.tokenValid(r) {
		return true
	}
	if c, err := r.Cookie("ufiweb_session"); err == nil {
		if _, ok := s.sessions.Get(c.Value); ok {
			return true
		}
	}
	// 首次配置前允许只读状态（AP/USB 均可达），方便手机先看到设备信息。
	return s.cfg.AdminPassword == ""
}

func (s *Server) authed(r *http.Request) bool {
	if s.tokenValid(r) {
		return true
	}
	c, err := r.Cookie("ufiweb_session")
	if err != nil {
		return false
	}
	_, ok := s.sessions.Get(c.Value)
	if ok {
		_ = os.WriteFile("/run/ufiweb/gadget-confirmed", []byte("1"), 0o644)
	}
	return ok
}

func (s *Server) staticHandler() http.Handler {
	fileServer := http.FileServer(http.FS(s.dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if strings.HasPrefix(p, "assets/") || strings.Contains(p, ".") {
			if _, err := fs.Stat(s.dist, p); err != nil {
				http.NotFound(w, r)
				return
			}
		} else {
			// SPA 路由回退到 index.html
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
}

// ---- helpers ----

func decode(r *http.Request, v any) error {
	defer io.Copy(io.Discard, r.Body)
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func (s *Server) allowed(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.fails[ip]
	if f == nil {
		return true
	}
	if time.Now().After(f.until) {
		delete(s.fails, ip)
		return true
	}
	return f.count < 5
}

func (s *Server) fail(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.fails[ip]
	if f == nil || time.Now().After(f.until) {
		f = &failEntry{}
		s.fails[ip] = f
	}
	f.count++
	f.until = time.Now().Add(5 * time.Minute)
}

func (s *Server) ok(ip string) {
	s.mu.Lock()
	delete(s.fails, ip)
	s.mu.Unlock()
}

func expire(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1})
}
