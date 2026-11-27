package api

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"ufiweb/internal/netcfg"
)

const cellularPath = "/etc/ufiweb/cellular.json"

type cellularCfg struct {
	LimitGB  float64 `json:"limit_gb"`
	CycleDay int     `json:"cycle_day"`
	Enforce  bool    `json:"enforce"`
}

var numberRe = regexp.MustCompile(`^\+?[0-9]{3,20}$`)

func (s *Server) cellularSMS(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	m := netcfg.Modem()
	if !m.SIM {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}, "error": "SIM 未插入"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		out, _ := exec.Command("mmcli", "-m", "0", "--messaging-list-sms").CombinedOutput()
		items := []map[string]string{}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "/org/") {
				continue
			}
			idx := line[strings.LastIndex(line, "/")+1:]
			idx = strings.Fields(idx)[0]
			kv, _ := exec.Command("mmcli", "-s", idx, "-K").CombinedOutput()
			m := map[string]string{}
			for _, l := range strings.Split(string(kv), "\n") {
				k, v, ok := strings.Cut(l, ":")
				if ok {
					m[strings.TrimSpace(k)] = strings.TrimSpace(v)
				}
			}
			items = append(items, map[string]string{
				"index": idx, "number": m["sms.content.number"], "text": m["sms.content.text"],
				"state": m["sms.properties.state"], "time": m["sms.properties.timestamp"],
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		if _, ok := s.writeAllowed(r); !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var b struct {
			Number string `json:"number"`
			Text   string `json:"text"`
		}
		if err := decode(r, &b); err != nil || !numberRe.MatchString(b.Number) || b.Text == "" || len(b.Text) > 500 {
			writeErr(w, http.StatusBadRequest, "number/text required")
			return
		}
		arg := "--messaging-create-sms=text='" + b.Text + "',number='" + b.Number + "'"
		out, err := exec.Command("mmcli", "-m", "0", arg).CombinedOutput()
		if err != nil {
			writeErr(w, http.StatusBadGateway, strings.TrimSpace(string(out)))
			return
		}
		idx := ""
		for _, line := range strings.Split(string(out), "\n") {
			if i := strings.Index(line, "/SMS/"); i >= 0 {
				idx = strings.TrimSpace(line[i+5:])
			}
		}
		if idx == "" {
			writeErr(w, http.StatusBadGateway, "sms created but index not found")
			return
		}
		if out, err := exec.Command("mmcli", "-s", idx, "--send").CombinedOutput(); err != nil {
			writeErr(w, http.StatusBadGateway, strings.TrimSpace(string(out)))
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method")
	}
}

func (s *Server) cellularUSSD(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !netcfg.Modem().SIM {
		writeErr(w, http.StatusConflict, "SIM 未插入")
		return
	}
	var b struct {
		Code string `json:"code"`
	}
	if err := decode(r, &b); err != nil || b.Code == "" || len(b.Code) > 64 {
		writeErr(w, http.StatusBadRequest, "code required")
		return
	}
	out, err := exec.Command("mmcli", "-m", "0", "--3gpp-ussd-initiate="+b.Code).CombinedOutput()
	if err != nil {
		writeErr(w, http.StatusBadGateway, strings.TrimSpace(string(out)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"output": string(out)})
}

func (s *Server) cellularData(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet {
		c := cellularCfg{CycleDay: 1}
		if b, err := os.ReadFile(cellularPath); err == nil {
			_ = json.Unmarshal(b, &c)
		}
		writeJSON(w, http.StatusOK, c)
		return
	}
	if _, ok := s.writeAllowed(r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var c cellularCfg
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "json")
		return
	}
	if c.CycleDay < 1 || c.CycleDay > 31 {
		c.CycleDay = 1
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	_ = os.WriteFile(cellularPath, b, 0o644)
	writeJSON(w, http.StatusOK, c)
}

var _ = strconv.Itoa
