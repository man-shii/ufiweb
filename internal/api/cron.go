package api

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type cronSpec struct {
	min, hour, dom, mon, dow map[int]bool
	domStar, dowStar         bool
}

func parseCronField(s string, min, max int) (map[int]bool, bool, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false, fmt.Errorf("empty field")
	}
	out := map[int]bool{}
	star := s == "*"
	for _, part := range strings.Split(s, ",") {
		step := 1
		if i := strings.Index(part, "/"); i >= 0 {
			n, err := strconv.Atoi(part[i+1:])
			if err != nil || n <= 0 {
				return nil, false, fmt.Errorf("bad step")
			}
			step = n
			part = part[:i]
		}
		lo, hi := min, max
		if part != "*" && part != "" {
			if i := strings.Index(part, "-"); i >= 0 {
				a, err1 := strconv.Atoi(part[:i])
				b, err2 := strconv.Atoi(part[i+1:])
				if err1 != nil || err2 != nil {
					return nil, false, fmt.Errorf("bad range")
				}
				lo, hi = a, b
			} else {
				v, err := strconv.Atoi(part)
				if err != nil {
					return nil, false, fmt.Errorf("bad value")
				}
				lo, hi = v, v
			}
		}
		if lo < min || hi > max || lo > hi {
			return nil, false, fmt.Errorf("out of range")
		}
		for v := lo; v <= hi; v += step {
			out[v] = true
		}
	}
	return out, star, nil
}

func parseCron(s string) (*cronSpec, error) {
	f := strings.Fields(s)
	if len(f) != 5 {
		return nil, fmt.Errorf("cron needs 5 fields")
	}
	c := &cronSpec{}
	var err error
	if c.min, _, err = parseCronField(f[0], 0, 59); err != nil {
		return nil, err
	}
	if c.hour, _, err = parseCronField(f[1], 0, 23); err != nil {
		return nil, err
	}
	if c.dom, c.domStar, err = parseCronField(f[2], 1, 31); err != nil {
		return nil, err
	}
	if c.mon, _, err = parseCronField(f[3], 1, 12); err != nil {
		return nil, err
	}
	if c.dow, c.dowStar, err = parseCronField(f[4], 0, 6); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *cronSpec) Match(t time.Time) bool {
	if !c.min[t.Minute()] || !c.hour[t.Hour()] || !c.mon[int(t.Month())] {
		return false
	}
	domOK := c.dom[t.Day()]
	dowOK := c.dow[int(t.Weekday())]
	if c.domStar || c.dowStar {
		return domOK && dowOK
	}
	return domOK || dowOK
}
