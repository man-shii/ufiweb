package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Config 是设备端唯一配置文件（JSON，避免额外依赖）。
type Config struct {
	Version       int        `json:"version"`
	Listen        string     `json:"listen"`
	AdminPassword string     `json:"admin_password"` // pbkdf2$iter$salt$hash
	SessionSecret string     `json:"session_secret"`
	APSSID        string     `json:"ap_ssid"`
	APPass        string     `json:"ap_pass"`
	APChannel     int        `json:"ap_channel"`
	TOTPSecret    string     `json:"totp_secret"`
	TOTPEnabled   bool       `json:"totp_enabled"`
	TOTPRecovery  []string   `json:"totp_recovery"`
	TOTPLast      int64      `json:"totp_last_counter"`
	APITokens     []APIToken `json:"api_tokens"`
}

type APIToken struct {
	Name     string `json:"name"`
	Hash     string `json:"hash"`
	Created  int64  `json:"created"`
	Scope    string `json:"scope"`
	Expires  int64  `json:"expires"`
	LastUsed int64  `json:"last_used"`
}

var (
	mu   sync.Mutex
	path string
)

func Default() *Config {
	return &Config{
		Version:       1,
		Listen:        "0.0.0.0:8080",
		SessionSecret: randHex(32),
		APSSID:        "",
		APPass:        "ufiweb1234",
		APChannel:     6,
	}
}

func Load(p string) (*Config, error) {
	mu.Lock()
	defer mu.Unlock()
	path = p

	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		c := Default()
		if err := saveLocked(p, c); err != nil {
			return nil, err
		}
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	c := Default()
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	if c.Listen == "" {
		c.Listen = "0.0.0.0:8080"
	}
	if c.SessionSecret == "" {
		c.SessionSecret = randHex(32)
		_ = saveLocked(p, c)
	}
	return c, nil
}

func (c *Config) Save() error {
	mu.Lock()
	defer mu.Unlock()
	return saveLocked(path, c)
}

func saveLocked(p string, c *Config) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
