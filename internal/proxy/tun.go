package proxy

import (
	"errors"
	"os"

	"gopkg.in/yaml.v3"
)

func tunEnabled(cfg map[string]any) bool {
	if v, ok := cfg["tun"].(map[string]any); ok {
		if b, ok := v["enable"].(bool); ok {
			return b
		}
	}
	return false
}

func (m *Manager) TunEnabled() bool {
	b, err := os.ReadFile(m.Path())
	if err != nil {
		return false
	}
	var cfg map[string]any
	if yaml.Unmarshal(b, &cfg) != nil {
		return false
	}
	return tunEnabled(cfg)
}

func (m *Manager) SetTun(enable bool) error {
	b, err := os.ReadFile(m.Path())
	if err != nil {
		b = []byte(Default())
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return err
	}
	tun, _ := cfg["tun"].(map[string]any)
	if tun == nil {
		tun = map[string]any{}
	}
	tun["enable"] = enable
	if enable {
		if _, ok := tun["stack"]; !ok {
			tun["stack"] = "system"
		}
		if _, ok := tun["auto-route"]; !ok {
			tun["auto-route"] = true
		}
	}
	cfg["tun"] = tun
	if err := m.writeYAML(cfg); err != nil {
		return err
	}
	if err := m.Validate(readFile(m.Path())); err != nil {
		return err
	}
	return m.Reload()
}

func ValidateConfig(b []byte) error {
	if len(b) > 8<<20 {
		return errors.New("config too large")
	}
	return New().Validate(string(b))
}
