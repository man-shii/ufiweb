package status

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Status struct {
	Time       string  `json:"time"`
	Version    string  `json:"version"`
	Setup      bool    `json:"setup"`
	Host       Host    `json:"host"`
	Gadget     Gadget  `json:"gadget"`
	Interfaces []Iface `json:"interfaces"`
	Wifi       Wifi    `json:"wifi"`
	Modem      Modem   `json:"modem"`
}

type Host struct {
	Name       string  `json:"name"`
	Kernel     string  `json:"kernel"`
	UptimeSec  int64   `json:"uptime_sec"`
	Uptime     string  `json:"uptime"`
	Load       string  `json:"load"`
	MemTotalKB uint64  `json:"mem_total_kb"`
	MemAvailKB uint64  `json:"mem_avail_kb"`
	DiskTotalB uint64  `json:"disk_total_b"`
	DiskFreeB  uint64  `json:"disk_free_b"`
	TempC      float64 `json:"temp_c"`
}

type Gadget struct {
	Preset    string   `json:"preset"`
	UDC       string   `json:"udc"`
	State     string   `json:"state"`
	Functions []string `json:"functions"`
	Pending   string   `json:"pending"`
}

type Iface struct {
	Name  string `json:"name"`
	State string `json:"state"`
	IP    string `json:"ip"`
	MAC   string `json:"mac"`
}

type Wifi struct {
	State string `json:"state"`
	SSID  string `json:"ssid"`
}

type Modem struct {
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Signal   int    `json:"signal"`
	Operator string `json:"operator"`
	SIM      bool   `json:"sim"`
}

const gadgetRoot = "/sys/kernel/config/usb_gadget/g1"

func Gather(version string, setup bool) Status {
	s := Status{
		Time:    time.Now().Format(time.RFC3339),
		Version: version,
		Setup:   setup,
		Host:    hostInfo(),
		Gadget:  gadgetInfo(),
		Wifi:    wifiInfo(),
		Modem:   modemInfo(),
	}
	s.Interfaces = interfaceInfo()
	return s
}

func hostInfo() Host {
	h := Host{}
	h.Name, _ = os.Hostname()
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		h.Kernel = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		f := strings.Fields(string(b))
		if len(f) > 0 {
			if v, err := strconv.ParseFloat(f[0], 64); err == nil {
				h.UptimeSec = int64(v)
				h.Uptime = humanDuration(h.UptimeSec)
			}
		}
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(b))
		if len(f) >= 3 {
			h.Load = strings.Join(f[:3], " ")
		}
	}
	h.MemTotalKB, h.MemAvailKB = memInfo()
	h.DiskTotalB, h.DiskFreeB = diskFree("/")
	if b, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp"); err == nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil {
			h.TempC = v / 1000
		}
	}
	return h
}

func memInfo() (total, avail uint64) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(f[1], 10, 64)
		switch f[0] {
		case "MemTotal:":
			total = v
		case "MemAvailable:":
			avail = v
		}
	}
	return
}

func humanDuration(sec int64) string {
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	switch {
	case d > 0:
		return strconv.FormatInt(d, 10) + "d " + strconv.FormatInt(h, 10) + "h"
	case h > 0:
		return strconv.FormatInt(h, 10) + "h " + strconv.FormatInt(m, 10) + "m"
	default:
		return strconv.FormatInt(m, 10) + "m"
	}
}

func interfaceInfo() []Iface {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []Iface
	for _, i := range ifaces {
		if i.Name == "lo" {
			continue
		}
		it := Iface{Name: i.Name, MAC: i.HardwareAddr.String(), State: "down"}
		if i.Flags&net.FlagUp != 0 {
			it.State = "up"
		}
		if addrs, err := i.Addrs(); err == nil {
			for _, a := range addrs {
				if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
					it.IP = ipn.IP.String()
					break
				}
			}
		}
		out = append(out, it)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

func gadgetInfo() Gadget {
	g := Gadget{State: "absent"}
	if _, err := os.Stat(gadgetRoot); err != nil {
		return g
	}
	if b, err := os.ReadFile(gadgetRoot + "/UDC"); err == nil {
		g.UDC = strings.TrimSpace(string(b))
	}
	if g.UDC != "" {
		if b, err := os.ReadFile("/sys/class/udc/" + g.UDC + "/state"); err == nil {
			g.State = strings.TrimSpace(string(b))
		} else {
			g.State = "unknown"
		}
	}
	if ents, err := os.ReadDir(gadgetRoot + "/functions"); err == nil {
		for _, e := range ents {
			g.Functions = append(g.Functions, e.Name())
		}
		sort.Strings(g.Functions)
	}
	if b, err := os.ReadFile("/var/lib/ufiweb/state/gadget.json"); err == nil {
		var st struct {
			Preset string `json:"preset"`
		}
		if json.Unmarshal(b, &st) == nil {
			g.Preset = st.Preset
		}
	}
	if g.Preset == "" {
		g.Preset = inferPreset(g.Functions)
	} else if inf := inferPreset(g.Functions); inf != "" {
		// 重启切换后 state 可能落后于真实 functions，以真实组合为准
		g.Preset = inf
	}
	if b, err := os.ReadFile("/run/ufiweb/pending.json"); err == nil {
		var p struct {
			Next string `json:"next"`
		}
		if json.Unmarshal(b, &p) == nil {
			g.Pending = p.Next
		}
	}
	return g
}

func wifiInfo() Wifi {
	out, err := run("nmcli", "--color", "no", "-t", "-f", "GENERAL.STATE,GENERAL.CONNECTION", "device", "show", "wlan0")
	if err != nil {
		return Wifi{State: "unavailable"}
	}
	w := Wifi{State: "unknown"}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "GENERAL.STATE":
			w.State = nmState(v)
		case "GENERAL.CONNECTION":
			w.SSID = strings.TrimSpace(v)
		}
	}
	return w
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

func modemInfo() Modem {
	m := Modem{State: "unavailable"}
	out, err := run("mmcli", "-m", "0", "-K")
	if err != nil {
		return m
	}
	kv := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	m.State = kv["modem.generic.state"]
	m.Reason = kv["modem.generic.state-failed-reason"]
	m.Operator = kv["modem.3gpp.operator-name"]
	if m.Operator == "--" || m.Operator == "none" {
		m.Operator = ""
	}
	if sig, err := strconv.Atoi(kv["modem.generic.signal-quality.value"]); err == nil {
		m.Signal = sig
	}
	sim := kv["modem.generic.sim"]
	m.SIM = sim != "" && sim != "--" && sim != "none"
	if m.State == "" {
		m.State = "unknown"
	}
	return m
}

func run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, name, args...).Output()
	return string(b), err
}

// GadgetStatus 只读取 gadget 状态，供 /api/gadget 使用。
func GadgetStatus() Gadget { return gadgetInfo() }

func inferPreset(functions []string) string {
	has := func(s string) bool {
		for _, f := range functions {
			if strings.Contains(f, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("mass_storage") && has("hid") && has("ffs"):
		return "p3"
	case has("mass_storage") && has("hid"):
		return "p4"
	case has("mass_storage") && has("ffs"):
		return "p1"
	case has("hid") && has("ffs"):
		return "p2"
	case has("mass_storage"):
		return "p6"
	case has("hid"):
		return "p5"
	case has("ffs") && has("rndis"):
		return "p0"
	case has("ffs"):
		return "p0"
	}
	return ""
}
