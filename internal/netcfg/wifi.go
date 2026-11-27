package netcfg

import (
	"strconv"
	"strings"
	"time"
)

type AP struct {
	SSID     string `json:"ssid"`
	Signal   int    `json:"signal"`
	Security string `json:"security"`
	Active   bool   `json:"active"`
}

type WifiStatus struct {
	State string `json:"state"`
	SSID  string `json:"ssid"`
}

func Scan() ([]AP, error) {
	out, err := nmcli(20*time.Second, "--color", "no", "-t", "-f", "IN-USE,SSID,SIGNAL,SECURITY",
		"device", "wifi", "list", "--rescan", "yes")
	if err != nil {
		return nil, err
	}
	return parseScan(out), nil
}

func parseScan(out string) []AP {
	var aps []AP
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		f := splitNmcli(strings.TrimRight(line, "\r"))
		if len(f) < 4 {
			continue
		}
		ssid := strings.TrimSpace(f[1])
		if ssid == "" || ssid == "--" || seen[ssid] {
			continue
		}
		seen[ssid] = true
		sig, _ := strconv.Atoi(f[2])
		aps = append(aps, AP{SSID: ssid, Signal: sig, Security: f[3], Active: strings.TrimSpace(f[0]) == "*"})
	}
	return aps
}

func Status() WifiStatus {
	out, err := nmcli(5*time.Second, "--color", "no", "-t", "-f", "GENERAL.STATE,GENERAL.CONNECTION", "device", "show", "wlan0")
	if err != nil {
		return WifiStatus{State: "unavailable"}
	}
	st := WifiStatus{State: "unknown"}
	for _, line := range strings.Split(out, "\n") {
		f := splitNmcli(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "GENERAL.STATE":
			st.State = nmState(f[1])
		case "GENERAL.CONNECTION":
			if f[1] != "" && f[1] != "--" {
				st.SSID = f[1]
			}
		}
	}
	return st
}

func nmState(v string) string {
	num := strings.TrimSpace(strings.SplitN(strings.TrimSpace(v), " ", 2)[0])
	switch num {
	case "100":
		return "connected"
	case "30":
		return "disconnected"
	case "20":
		return "unavailable"
	case "10":
		return "unmanaged"
	}
	return "unknown"
}

func Connect(ssid, password string) error {
	args := []string{"--color", "no", "device", "wifi", "connect", ssid}
	if password != "" {
		args = append(args, "password", password)
	}
	_, err := nmcli(45*time.Second, args...)
	return err
}

// ConnectUplink 把 wlan0 切到 STA 上行：先停热点（单射频不能同时 AP+STA），失败则恢复热点。
func ConnectUplink(ssid, password string) error {
	_ = APControl("stop")
	time.Sleep(2 * time.Second)
	if err := Connect(ssid, password); err != nil {
		_ = APControl("start")
		return err
	}
	EnsureSharing()
	return nil
}

func Disconnect() error {
	_, err := nmcli(10*time.Second, "--color", "no", "device", "disconnect", "wlan0")
	return err
}

func Saved() ([]string, error) {
	out, err := nmcli(5*time.Second, "--color", "no", "-t", "-f", "NAME,TYPE", "connection", "show")
	if err != nil {
		return nil, err
	}
	out2 := make([]string, 0)
	for _, line := range strings.Split(out, "\n") {
		f := splitNmcli(line)
		if len(f) == 2 && f[1] == "802-11-wireless" {
			out2 = append(out2, f[0])
		}
	}
	return out2, nil
}

func APControl(action string) error {
	_, err := runFn(30*time.Second, "/usr/local/lib/ufiweb/ap-ctl.sh", action)
	return err
}
