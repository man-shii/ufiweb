package api

import (
	"fmt"
	"net"
	"net/http"

	"ufiweb/internal/netcfg"
)

func (s *Server) portalHandler(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>UFIWeb</title><style>body{font-family:system-ui;background:#09090b;color:#e4e4e7;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
.card{max-width:420px;padding:28px;border:1px solid #27272a;border-radius:16px;background:#111113;text-align:center}
h1{font-size:20px;margin:0 0 8px}p{color:#a1a1aa;font-size:14px;line-height:1.6}a{display:inline-block;margin-top:16px;padding:10px 18px;border-radius:10px;background:#10b981;color:#052e1b;text-decoration:none;font-weight:600}</style>
</head><body><div class="card"><h1>UFIWeb 已就绪</h1>
<p>设备热点已启动。请连接后访问管理页面完成 WiFi / 4G / 代理配置。</p>
<a href="/">进入管理页面</a>
<p style="margin-top:18px;font-size:12px">管理地址：http://%s:8080</p></div></body></html>`, host)
}

func (s *Server) captiveHandler(w http.ResponseWriter, r *http.Request) {
	if netcfg.APActive() {
		http.Redirect(w, r, "/portal", http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusNoContent)
}
