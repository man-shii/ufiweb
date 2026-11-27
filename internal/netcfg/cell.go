package netcfg

import (
	"strconv"
	"strings"
	"time"
)

type ModemStatus struct {
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Operator string `json:"operator"`
	Signal   int    `json:"signal"`
	SIM      bool   `json:"sim"`
}

func Modem() ModemStatus {
	out, err := runFn(5*time.Second, "mmcli", "-m", "0", "-K")
	if err != nil {
		return ModemStatus{State: "unavailable"}
	}
	return parseModem(out)
}

func parseModem(out string) ModemStatus {
	kv := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	m := ModemStatus{
		State:    kv["modem.generic.state"],
		Reason:   kv["modem.generic.state-failed-reason"],
		Operator: kv["modem.3gpp.operator-name"],
	}
	if m.State == "" {
		m.State = "unknown"
	}
	if m.Operator == "--" || m.Operator == "none" {
		m.Operator = ""
	}
	if v, err := strconv.Atoi(kv["modem.generic.signal-quality.value"]); err == nil {
		m.Signal = v
	}
	sim := kv["modem.generic.sim"]
	m.SIM = sim != "" && sim != "--" && sim != "none"
	return m
}

type APN struct {
	Name   string `json:"name"`
	APN    string `json:"apn"`
	Active bool   `json:"active"`
}

func APNs() ([]APN, error) {
	out, err := nmcli(5*time.Second, "--color", "no", "-t", "-f", "NAME,TYPE,ACTIVE", "connection", "show")
	if err != nil {
		return nil, err
	}
	var list []APN
	for _, line := range strings.Split(out, "\n") {
		f := splitNmcli(line)
		if len(f) < 3 || f[1] != "gsm" {
			continue
		}
		a := APN{Name: f[0], Active: f[2] == "yes"}
		if apn, err := nmcli(5*time.Second, "--color", "no", "-t", "-f", "gsm.apn", "connection", "show", f[0]); err == nil {
			for _, l := range strings.Split(apn, "\n") {
				kv := splitNmcli(l)
				if len(kv) == 2 && kv[0] == "gsm.apn" {
					a.APN = kv[1]
				}
			}
		}
		list = append(list, a)
	}
	return list, nil
}

func SetAPN(name, apn, user, pass string) error {
	exists, err := connectionExists(name)
	if err != nil {
		return err
	}
	if exists {
		args := []string{"--color", "no", "connection", "modify", name, "gsm.apn", apn}
		if user != "" {
			args = append(args, "gsm.username", user)
		}
		if pass != "" {
			args = append(args, "gsm.password", pass)
		}
		_, err := nmcli(10*time.Second, args...)
		return err
	}
	args := []string{"--color", "no", "connection", "add", "type", "gsm", "con-name", name, "apn", apn}
	if user != "" {
		args = append(args, "username", user)
	}
	if pass != "" {
		args = append(args, "password", pass)
	}
	_, err = nmcli(10*time.Second, args...)
	return err
}

func connectionExists(name string) (bool, error) {
	out, err := nmcli(5*time.Second, "--color", "no", "-t", "-f", "NAME", "connection", "show")
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == name {
			return true, nil
		}
	}
	return false, nil
}

func ConnectModem(name string) error {
	_, err := nmcli(45*time.Second, "--color", "no", "connection", "up", name)
	return err
}

func DisconnectModem(name string) error {
	_, err := nmcli(15*time.Second, "--color", "no", "connection", "down", name)
	return err
}
