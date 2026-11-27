package api

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var (
	sshAuthorizedKeys = "/root/.ssh/authorized_keys"
	sshKeygen         = "ssh-keygen"
)

func (s *Server) sshStatus(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	active := exec.Command("systemctl", "is-active", "ssh").Run() == nil
	keys := readKeys()
	fp := ""
	if out, err := exec.Command(sshKeygen, "-lf", "/etc/ssh/ssh_host_ed25519_key.pub").Output(); err == nil {
		fp = strings.TrimSpace(string(out))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active":      active,
		"port":        22,
		"keys":        keys,
		"fingerprint": fp,
	})
}

func (s *Server) sshToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var b struct {
		Enable bool `json:"enable"`
	}
	if err := decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	var err error
	if b.Enable {
		_ = exec.Command("ssh-keygen", "-A").Run()
		err = exec.Command("systemctl", "enable", "--now", "ssh").Run()
	} else {
		err = exec.Command("systemctl", "disable", "--now", "ssh").Run()
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) sshKeys(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"keys": readKeys()})
	case http.MethodPost:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var b struct {
			Key string `json:"key"`
		}
		if err := decode(r, &b); err != nil || !validSSHKey(b.Key) {
			writeErr(w, http.StatusBadRequest, "invalid key")
			return
		}
		if err := appendKey(b.Key); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodDelete:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var b struct {
			Key string `json:"key"`
		}
		if err := decode(r, &b); err != nil {
			writeErr(w, http.StatusBadRequest, "json")
			return
		}
		if err := removeKey(strings.TrimSpace(b.Key)); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func readKeys() []string {
	b, err := os.ReadFile(sshAuthorizedKeys)
	if err != nil {
		return []string{}
	}
	out := make([]string, 0)
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func appendKey(key string) error {
	key = strings.TrimSpace(key)
	if err := os.MkdirAll(filepath.Dir(sshAuthorizedKeys), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(sshAuthorizedKeys, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(key + "\n")
	return err
}

func removeKey(key string) error {
	keys := readKeys()
	var kept []string
	for _, k := range keys {
		if strings.TrimSpace(k) != key {
			kept = append(kept, k)
		}
	}
	content := strings.Join(kept, "\n")
	if content != "" {
		content += "\n"
	}
	return os.WriteFile(sshAuthorizedKeys, []byte(content), 0o600)
}

func validSSHKey(k string) bool {
	k = strings.TrimSpace(k)
	for _, prefix := range []string{"ssh-ed25519 ", "ssh-rsa ", "ecdsa-sha2-", "sk-ssh-ed25519@"} {
		if strings.HasPrefix(k, prefix) && len(k) < 8192 {
			return true
		}
	}
	return false
}
