package api

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const binPath = "/usr/local/bin/ufiweb"

func (s *Server) updateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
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
	tmp := "/tmp/ufiweb.new"
	out, err := os.Create(tmp)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(file, 32<<20)); err != nil {
		_ = out.Close()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = out.Close()
	want := strings.ToLower(strings.TrimSpace(r.FormValue("sha256")))
	got := hex.EncodeToString(h.Sum(nil))
	if want != "" && want != got {
		_ = os.Remove(tmp)
		writeErr(w, http.StatusBadRequest, "sha256 mismatch")
		return
	}
	data, _ := os.ReadFile(tmp)
	if pubHex, err := os.ReadFile("/etc/ufiweb/ota.pub"); err == nil {
		pub, err := hex.DecodeString(strings.TrimSpace(string(pubHex)))
		if err != nil || len(pub) != ed25519.PublicKeySize {
			_ = os.Remove(tmp)
			writeErr(w, http.StatusInternalServerError, "bad ota public key")
			return
		}
		sig, err := hex.DecodeString(strings.TrimSpace(r.FormValue("signature")))
		if err != nil || !ed25519.Verify(ed25519.PublicKey(pub), data, sig) {
			_ = os.Remove(tmp)
			writeErr(w, http.StatusBadRequest, "signature invalid")
			return
		}
	}
	_ = os.Chmod(tmp, 0o755)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if b, err := exec.CommandContext(ctx, tmp, "version").CombinedOutput(); err != nil {
		writeErr(w, http.StatusBadRequest, "not a valid ufiweb binary: "+string(b))
		return
	}
	_ = copyFile(binPath, binPath+".old")
	if err := os.Rename(tmp, binPath); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = os.Chmod(binPath, 0o755)
	_ = os.WriteFile("/etc/ufiweb/ota-pending", []byte(time.Now().Format(time.RFC3339)), 0o644)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sha256": got})
	go func() {
		time.Sleep(time.Second)
		_ = exec.Command("/usr/bin/systemctl", "restart", "ufiweb").Run()
	}()
}

func (s *Server) rollbackHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if _, err := os.Stat(binPath + ".old"); err != nil {
		writeErr(w, http.StatusNotFound, "no rollback binary")
		return
	}
	_ = copyFile(binPath, binPath+".bad")
	if err := os.Rename(binPath+".old", binPath); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = os.Chmod(binPath, 0o755)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	go func() {
		time.Sleep(time.Second)
		_ = exec.Command("/usr/bin/systemctl", "restart", "ufiweb").Run()
	}()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
