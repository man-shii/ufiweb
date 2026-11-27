package netcfg

import (
	"encoding/json"
	"os"
	"time"
)

const ledPath = "/etc/ufiweb/led.json"

type LEDConfig struct {
	Auto bool `json:"auto"`
}

func LoadLED() LEDConfig {
	var c LEDConfig
	if b, err := os.ReadFile(ledPath); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func SaveLED(c LEDConfig) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(ledPath, b, 0o644)
}

func setLED(name, val string) {
	_ = os.WriteFile("/sys/class/leds/"+name+"/brightness", []byte(val), 0o644)
}

func AutoLED() {
	for {
		if LoadLED().Auto {
			if hasDefaultRoute() {
				setLED("green:internet", "1")
				setLED("red:os", "0")
			} else {
				setLED("green:internet", "0")
				setLED("red:os", "1")
			}
		}
		time.Sleep(30 * time.Second)
	}
}
