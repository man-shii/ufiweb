package api

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"
)

const certPath = "/etc/ufiweb/tls/cert.pem"
const certKeyPath = "/etc/ufiweb/tls/key.pem"

func certInfo() map[string]any {
	b, err := os.ReadFile(certPath)
	if err != nil {
		return map[string]any{"ok": false}
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return map[string]any{"ok": false}
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return map[string]any{"ok": false}
	}
	return map[string]any{
		"ok": true, "subject": c.Subject.String(), "dns": c.DNSNames,
		"not_before": c.NotBefore.Unix(), "not_after": c.NotAfter.Unix(),
	}
}

func (s *Server) tlsHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, certInfo())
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
	cf, _, err := r.FormFile("cert")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "cert required")
		return
	}
	defer cf.Close()
	kf, _, err := r.FormFile("key")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "key required")
		return
	}
	defer kf.Close()
	certPEM, _ := io.ReadAll(io.LimitReader(cf, 64<<10))
	keyPEM, _ := io.ReadAll(io.LimitReader(kf, 64<<10))
	if _, err := tls.X509KeyPair(certPEM, keyPEM); err != nil {
		writeErr(w, http.StatusBadRequest, "cert/key mismatch")
		return
	}
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.WriteFile(certKeyPath, keyPEM, 0o600); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	audit("tls_upload", "", true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "info": certInfo()})
	go func() {
		time.Sleep(time.Second)
		_ = exec.Command("/usr/bin/systemctl", "restart", "ufiweb").Run()
	}()
}
