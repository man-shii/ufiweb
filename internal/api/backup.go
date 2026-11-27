package api

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"ufiweb/internal/proxy"
)

var backupRoots = []string{"/etc/ufiweb", "/var/lib/ufiweb/payloads"}

func fullBackupRoots() []string {
	return append(append([]string{}, backupRoots...),
		"/etc/NetworkManager/system-connections",
		"/etc/dnsmasq.d",
	)
}

func (s *Server) backupHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		roots := backupRoots
		if r.URL.Query().Get("full") == "1" {
			roots = fullBackupRoots()
		}
		for _, root := range roots {
			_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
				if err != nil || info == nil || !info.Mode().IsRegular() {
					return nil
				}
				if strings.HasSuffix(p, "cache.db") {
					return nil
				}
				rel, err := filepath.Rel("/", p)
				if err != nil {
					return nil
				}
				f, err := os.Open(p)
				if err != nil {
					return nil
				}
				defer f.Close()
				h := &zip.FileHeader{Name: filepath.ToSlash(rel), Method: zip.Deflate, Modified: info.ModTime()}
				h.SetMode(info.Mode())
				z, err := zw.CreateHeader(h)
				if err != nil {
					return nil
				}
				_, _ = io.Copy(z, f)
				return nil
			})
		}
		_ = zw.Close()
		if pw := r.URL.Query().Get("password"); pw != "" {
			enc, err := encryptBackup(buf.Bytes(), pw)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="ufiweb-backup.zip.enc"`)
			_, _ = w.Write(enc)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="ufiweb-backup.zip"`)
		_, _ = w.Write(buf.Bytes())
	case http.MethodPost:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		file, fh, err := r.FormFile("file")
		if err != nil {
			writeErr(w, http.StatusBadRequest, "file required")
			return
		}
		defer file.Close()
		if fh.Size > 32<<20 {
			writeErr(w, http.StatusBadRequest, "file too large")
			return
		}
		data, err := io.ReadAll(file)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "read failed")
			return
		}
		if len(data) >= 7 && string(data[:7]) == "UFIWEB1" {
			pw := r.FormValue("password")
			if pw == "" {
				writeErr(w, http.StatusBadRequest, "password required")
				return
			}
			data, err = decryptBackup(data, pw)
			if err != nil {
				writeErr(w, http.StatusBadRequest, "decrypt failed")
				return
			}
		}
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad zip")
			return
		}
		var total int64
		for _, f := range zr.File {
			name := filepath.ToSlash(filepath.Clean(f.Name))
			if !allowedBackupPath(name) {
				continue
			}
			dest := "/" + name
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			mode := f.Mode().Perm()
			if mode == 0 {
				mode = 0o600
			}
			out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
			if err != nil {
				_ = rc.Close()
				continue
			}
			_ = out.Chmod(mode)
			n, _ := io.Copy(out, io.LimitReader(rc, 8<<20))
			total += n
			_ = out.Close()
			_ = rc.Close()
			if total > 64<<20 {
				break
			}
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		go func() {
			time.Sleep(time.Second)
			_ = exec.Command("/usr/bin/systemctl", "restart", "ufiweb-mihomo").Run()
			_ = exec.Command("/usr/bin/systemctl", "restart", "ufiweb").Run()
		}()
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func allowedBackupPath(name string) bool {
	if strings.HasPrefix(name, "../") || strings.Contains(name, "/../") || filepath.IsAbs(name) {
		return false
	}
	for _, p := range []string{
		"etc/ufiweb/",
		"var/lib/ufiweb/payloads/",
		"etc/NetworkManager/system-connections/",
		"etc/dnsmasq.d/",
	} {
		if strings.HasPrefix(name, p) && !strings.HasSuffix(name, "/") {
			return true
		}
	}
	return false
}

func (s *Server) factoryHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	for _, p := range []string{
		"/etc/ufiweb/config.json",
		"/etc/ufiweb/ap.ssid",
		"/etc/ufiweb/ap.pass",
		"/etc/ufiweb/msd.json",
		"/etc/ufiweb/ducky-auto.json",
		"/etc/ufiweb/wireguard.json",
		"/etc/ufiweb/uplink.json",
		"/etc/ufiweb/remote.json",
		"/etc/ufiweb/remote",
		"/etc/ufiweb/dns.json",
		"/etc/ufiweb/dns",
		"/etc/ufiweb/cellular.json",
		"/etc/ufiweb/led.json",
		"/var/lib/ufiweb/ducky-history.json",
		"/etc/ufiweb/tls",
		"/etc/dnsmasq.d/ufiweb-block.conf",
		"/etc/ufiweb/mihomo/config.yaml",
		"/etc/ufiweb/mihomo/cache.db",
		"/var/lib/ufiweb/payloads",
		"/var/lib/ufiweb/loot",
	} {
		_ = os.RemoveAll(p)
	}
	_ = os.MkdirAll("/etc/ufiweb/mihomo", 0o755)
	_ = os.WriteFile("/etc/ufiweb/mihomo/config.yaml", []byte(proxy.Default()), 0o600)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	go func() {
		time.Sleep(time.Second)
		_ = exec.Command("/usr/bin/systemctl", "disable", "--now", "ufiweb-remote").Run()
		_ = exec.Command("/usr/bin/systemctl", "restart", "dnsmasq").Run()
		_ = exec.Command("/usr/bin/systemctl", "restart", "ufiweb-mihomo").Run()
		_ = exec.Command("/usr/bin/systemctl", "restart", "ufiweb").Run()
	}()
}
