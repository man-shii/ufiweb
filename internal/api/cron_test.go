package api

import (
	"testing"
	"time"
)

func TestCronMatch(t *testing.T) {
	c, err := parseCron("*/15 9-17 * * 1-5")
	if err != nil {
		t.Fatal(err)
	}
	mon := time.Date(2026, 11, 30, 9, 30, 0, 0, time.Local)
	if !c.Match(mon) {
		t.Fatal("expected match")
	}
	if c.Match(time.Date(2026, 11, 30, 9, 31, 0, 0, time.Local)) {
		t.Fatal("unexpected match")
	}
	if c.Match(time.Date(2026, 11, 29, 9, 30, 0, 0, time.Local)) {
		t.Fatal("sunday should not match")
	}
}

func TestCronInvalid(t *testing.T) {
	for _, s := range []string{"", "* * * *", "60 * * * *", "* * * * 8", "a * * * *"} {
		if _, err := parseCron(s); err == nil {
			t.Fatalf("%q should be invalid", s)
		}
	}
}
