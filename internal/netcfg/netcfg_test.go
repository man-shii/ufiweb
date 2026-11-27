package netcfg

import (
	"strings"
	"testing"
	"time"
)

func TestParseScan(t *testing.T) {
	out := "*:MyNet:72:WPA2\n :Other\\:Name:40:WPA1 WPA2\n: :10:\n"
	aps := parseScan(out)
	if len(aps) != 2 {
		t.Fatalf("aps=%+v", aps)
	}
	if !aps[0].Active || aps[0].SSID != "MyNet" || aps[0].Signal != 72 {
		t.Fatalf("ap0=%+v", aps[0])
	}
	if aps[1].SSID != "Other:Name" || aps[1].Security != "WPA1 WPA2" {
		t.Fatalf("ap1=%+v", aps[1])
	}
}

func TestParseModem(t *testing.T) {
	out := `modem.generic.state                             : failed
modem.generic.state-failed-reason               : sim-missing
modem.generic.signal-quality.value              : 0
modem.3gpp.operator-name                        : --
modem.generic.sim                               : --
`
	m := parseModem(out)
	if m.State != "failed" || m.Reason != "sim-missing" || m.SIM {
		t.Fatalf("modem=%+v", m)
	}
}

func TestSplitNmcli(t *testing.T) {
	f := splitNmcli(`a\:b:c\\d`)
	if len(f) != 2 || f[0] != "a:b" || f[1] != `c\d` {
		t.Fatalf("f=%q", f)
	}
}

func TestModemStatusWithFakeRunner(t *testing.T) {
	old := runFn
	defer func() { runFn = old }()
	runFn = func(timeout time.Duration, name string, args ...string) (string, error) {
		if name == "mmcli" {
			return "modem.generic.state : registered\nmodem.3gpp.operator-name : CMCC\nmodem.generic.signal-quality.value : 66\nmodem.generic.sim : /org/x/0\n", nil
		}
		return "", nil
	}
	m := Modem()
	if m.State != "registered" || m.Signal != 66 || !m.SIM || !strings.Contains(m.Operator, "CMCC") {
		t.Fatalf("modem=%+v", m)
	}
}
