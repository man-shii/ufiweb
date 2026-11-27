package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/smtp"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const alertsConfigPath = "/etc/ufiweb/alerts.json"

type alertsConfig struct {
	Enabled       bool   `json:"enabled"`
	Webhook       string `json:"webhook"`
	TelegramToken string `json:"telegram_token"`
	ChatID        string `json:"chat_id"`
	SMTPHost      string `json:"smtp_host"`
	SMTPPort      int    `json:"smtp_port"`
	SMTPUser      string `json:"smtp_user"`
	SMTPPass      string `json:"smtp_pass"`
	MailFrom      string `json:"mail_from"`
	MailTo        string `json:"mail_to"`
}

var (
	alertMu   sync.Mutex
	lastAlert string
	lastAt    time.Time
)

func loadAlertsConfig() alertsConfig {
	var c alertsConfig
	if b, err := os.ReadFile(alertsConfigPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func notifyAlerts(alerts []string) {
	if len(alerts) == 0 {
		return
	}
	c := loadAlertsConfig()
	if !c.Enabled {
		return
	}
	key := strings.Join(alerts, "|")
	alertMu.Lock()
	if key == lastAlert && time.Since(lastAt) < 5*time.Minute {
		alertMu.Unlock()
		return
	}
	lastAlert, lastAt = key, time.Now()
	alertMu.Unlock()

	msg := "UFIWeb 告警:\n" + strings.Join(alerts, "\n")
	_ = deliverAlert(c, msg)
}

func deliverAlert(c alertsConfig, msg string) []string {
	var errs []string
	client := &http.Client{Timeout: 8 * time.Second}
	if c.Webhook != "" {
		b, _ := json.Marshal(map[string]any{"text": msg, "time": time.Now().Unix()})
		req, err := http.NewRequest(http.MethodPost, c.Webhook, bytes.NewReader(b))
		if err != nil {
			errs = append(errs, "webhook: "+err.Error())
		} else {
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err != nil {
				errs = append(errs, "webhook: "+err.Error())
			} else {
				resp.Body.Close()
				if resp.StatusCode >= 300 {
					errs = append(errs, "webhook: "+resp.Status)
				}
			}
		}
	}
	if c.TelegramToken != "" && c.ChatID != "" {
		form := url.Values{"chat_id": {c.ChatID}, "text": {msg}}
		resp, err := client.PostForm("https://api.telegram.org/bot"+c.TelegramToken+"/sendMessage", form)
		if err != nil {
			errs = append(errs, "telegram: "+err.Error())
		} else {
			resp.Body.Close()
			if resp.StatusCode >= 300 {
				errs = append(errs, "telegram: "+resp.Status)
			}
		}
	}
	if c.SMTPHost != "" && c.MailTo != "" {
		port := c.SMTPPort
		if port == 0 {
			port = 587
		}
		from := c.MailFrom
		if from == "" {
			from = c.SMTPUser
		}
		body := "From: " + from + "\r\nTo: " + c.MailTo + "\r\nSubject: UFIWeb Alert\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + msg
		addr := fmt.Sprintf("%s:%d", c.SMTPHost, port)
		var authSMTP smtp.Auth
		if c.SMTPUser != "" {
			authSMTP = smtp.PlainAuth("", c.SMTPUser, c.SMTPPass, c.SMTPHost)
		}
		if err := smtp.SendMail(addr, authSMTP, from, []string{c.MailTo}, []byte(body)); err != nil {
			errs = append(errs, "smtp: "+err.Error())
		}
	}
	return errs
}

func (s *Server) alertTestHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	c := loadAlertsConfig()
	errs := deliverAlert(c, "UFIWeb 测试告警")
	writeJSON(w, http.StatusOK, map[string]any{"ok": len(errs) == 0, "errors": errs})
}

func (s *Server) alertsConfigHandler(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, loadAlertsConfig())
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
	var c alertsConfig
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	if err := os.WriteFile(alertsConfigPath, b, 0o600); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	audit("alerts_config", "enabled="+boolStr(c.Enabled), true)
	writeJSON(w, http.StatusOK, c)
}
