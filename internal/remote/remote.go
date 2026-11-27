package remote

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	confPath = "/etc/ufiweb/remote.json"
	keyDir   = "/etc/ufiweb/remote"
	keyPath  = keyDir + "/id_ed25519"
)

type Config struct {
	Enabled    bool   `json:"enabled"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	RemotePort int    `json:"remote_port"`
	LocalPort  int    `json:"local_port"`
	Bind       string `json:"bind"`
}

func Load() Config {
	c := Config{Port: 22, User: "root", RemotePort: 18080, LocalPort: 8080, Bind: "0.0.0.0"}
	if b, err := os.ReadFile(confPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Port == 0 {
		c.Port = 22
	}
	if c.LocalPort == 0 {
		c.LocalPort = 8080
	}
	if c.Bind == "" {
		c.Bind = "0.0.0.0"
	}
	return c
}

func Save(c Config) error {
	if c.Host == "" || c.User == "" {
		return errors.New("host and user required")
	}
	if c.Port < 1 || c.Port > 65535 || c.RemotePort < 1 || c.RemotePort > 65535 || c.LocalPort < 1 || c.LocalPort > 65535 {
		return errors.New("invalid port")
	}
	if c.Bind != "0.0.0.0" && c.Bind != "127.0.0.1" {
		return errors.New("bind must be 0.0.0.0 or 127.0.0.1")
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	if err := os.MkdirAll(filepath.Dir(confPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(confPath, b, 0o600)
}

func EnsureKey() (string, error) {
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return "", err
	}
	if _, err := os.Stat(keyPath); err != nil {
		cmd := exec.Command("ssh-keygen", "-t", "ed25519", "-N", "", "-C", "ufiweb", "-f", keyPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", errors.New("ssh-keygen: " + strings.TrimSpace(string(out)))
		}
	}
	b, err := os.ReadFile(keyPath + ".pub")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func Args(c Config) []string {
	return []string{
		"-N", "-T",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=30",
		"-o", "ServerAliveCountMax=3",
		"-o", "UserKnownHostsFile=" + keyDir + "/known_hosts",
		"-i", keyPath,
		"-p", itoa(c.Port),
		"-R", c.Bind + ":" + itoa(c.RemotePort) + ":127.0.0.1:" + itoa(c.LocalPort),
		c.User + "@" + c.Host,
	}
}

func Run() error {
	c := Load()
	if !c.Enabled {
		return errors.New("remote disabled")
	}
	if _, err := EnsureKey(); err != nil {
		return err
	}
	cmd := exec.Command("/usr/bin/ssh", Args(c)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
