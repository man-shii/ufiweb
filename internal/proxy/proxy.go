package proxy

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Manager struct {
	Dir     string
	Binary  string
	Service string
}

func New() *Manager {
	return &Manager{
		Dir:     "/etc/ufiweb/mihomo",
		Binary:  "/usr/local/lib/ufiweb/bin/mihomo",
		Service: "ufiweb-mihomo",
	}
}

func (m *Manager) Path() string { return filepath.Join(m.Dir, "config.yaml") }

func (m *Manager) Get() (string, error) {
	b, err := os.ReadFile(m.Path())
	if os.IsNotExist(err) {
		return Default(), nil
	}
	return ensureController(string(b)), err
}

// ensureController 保证运行时管理 API 始终可用（即使粘贴的配置里没有）。
func ensureController(yaml string) string {
	hasCtl, hasSecret := false, false
	for _, line := range strings.Split(yaml, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "external-controller:") {
			hasCtl = true
		}
		if strings.HasPrefix(t, "secret:") {
			hasSecret = true
		}
	}
	var prefix strings.Builder
	if !hasCtl {
		prefix.WriteString("external-controller: 127.0.0.1:9090\n")
	}
	if !hasSecret {
		prefix.WriteString("secret: \"\"\n")
	}
	if prefix.Len() == 0 {
		return yaml
	}
	return prefix.String() + yaml
}

func (m *Manager) Save(yaml string) error {
	if strings.TrimSpace(yaml) == "" {
		return errors.New("empty config")
	}
	yaml = ensureController(yaml)
	if err := m.Validate(yaml); err != nil {
		return err
	}
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	tmp := m.Path() + ".tmp"
	if err := os.WriteFile(tmp, []byte(yaml), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.Path())
}

func (m *Manager) Validate(yaml string) error {
	if _, err := os.Stat(m.Binary); err != nil {
		return nil // 未安装 mihomo 时只做非空校验（便于开发/首启）
	}
	f, err := os.CreateTemp("", "mihomo-*.yaml")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.WriteString(yaml); err != nil {
		f.Close()
		return err
	}
	f.Close()
	ctx := exec.Command(m.Binary, "-t", "-f", name)
	ctx.Dir = m.Dir
	out, err := ctx.CombinedOutput()
	if err != nil {
		return errors.New("config invalid: " + strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Manager) Running() bool {
	out, err := exec.Command("pgrep", "-f", "mihomo").Output()
	return err == nil && len(strings.TrimSpace(string(out))) > 0
}

func (m *Manager) Reload() error {
	if err := exec.Command("systemctl", "restart", m.Service).Run(); err != nil {
		return exec.Command("systemctl", "start", m.Service).Run()
	}
	return nil
}

func (m *Manager) Status() map[string]any {
	_, statErr := os.Stat(m.Path())
	return map[string]any{
		"configured": statErr == nil,
		"running":    m.Running(),
		"path":       m.Path(),
		"version":    versionOf(m.Binary),
	}
}

func versionOf(bin string) string {
	out, err := exec.Command(bin, "-v").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

var _ = time.Second

func Default() string {
	return `mixed-port: 7890
allow-lan: false
mode: rule
log-level: info
external-controller: 127.0.0.1:9090
secret: ""
dns:
  enable: true
  listen: 127.0.0.1:1053
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
tun:
  enable: false
  stack: system
  auto-route: true
  auto-detect-interface: true
  dns-hijack:
    - any:53
proxies: []
proxy-groups: []
rules:
  - MATCH,DIRECT
`
}
