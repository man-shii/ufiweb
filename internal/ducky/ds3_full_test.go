package ducky

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func runSrc(t *testing.T, src string, cfg func(*Exec)) (*Recorder, *Exec) {
	t.Helper()
	nodes, funcs, err := Parse(src)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, src)
	}
	rec := &Recorder{}
	e := New(rec)
	e.SetFunctions(funcs)
	e.Sleep = func(time.Duration) {}
	if cfg != nil {
		cfg(e)
	}
	if err := e.Run(nodes); err != nil {
		t.Fatalf("run: %v\n%s", err, src)
	}
	return rec, e
}

func pressEvents(rec *Recorder) []Event {
	var out []Event
	for _, ev := range rec.Events {
		if ev.Kind == "press" {
			out = append(out, ev)
		}
	}
	return out
}

func TestDS3StringForms(t *testing.T) {
	rec, _ := runSrc(t, "REM comment\nREM_BLOCK\nignored\nEND_REM\nSTRING ab\nSTRINGLN cd", nil)
	ps := pressEvents(rec)
	if len(ps) != 5 {
		t.Fatalf("presses=%d %+v", len(ps), ps)
	}
	if ps[len(ps)-1].Code != 0x28 {
		t.Fatalf("STRINGLN missing enter: %+v", ps)
	}
}

func TestDS3StringBlocks(t *testing.T) {
	rec, _ := runSrc(t, "STRING\nhello\nworld\nEND_STRING", nil)
	if len(pressEvents(rec)) != 10 {
		t.Fatalf("STRING block presses=%d", len(pressEvents(rec)))
	}
	rec, _ = runSrc(t, "STRINGLN\none\ntwo\nEND_STRINGLN", nil)
	ps := pressEvents(rec)
	if len(ps) < 8 {
		t.Fatalf("STRINGLN block presses=%d", len(ps))
	}
}

func TestDS3DefineVarsExpr(t *testing.T) {
	_, e := runSrc(t, `
DEFINE #N 3
VAR $a = (2 + #N) * 4
$b = $a >> 1
$c = TRUE
$d = FALSE
`, nil)
	if e.Vars["$a"] != 20 || e.Vars["$b"] != 10 || e.Vars["$c"] != 1 || e.Vars["$d"] != 0 {
		t.Fatalf("vars=%v", e.Vars)
	}
}

func TestDS3IfElseWhile(t *testing.T) {
	_, e := runSrc(t, `
$x = 1
IF ($x == 2) THEN
$x = 99
ELSE IF ($x == 1) THEN
$x = 42
ELSE
$x = 7
END_IF
$i = 0
WHILE ($i < 3)
$i = $i + 1
END_WHILE
`, nil)
	if e.Vars["$x"] != 42 || e.Vars["$i"] != 3 {
		t.Fatalf("vars=%v", e.Vars)
	}
}

func TestDS3FunctionArgsReturn(t *testing.T) {
	_, e := runSrc(t, `
FUNCTION add($a, $b)
RETURN $a + $b
END_FUNCTION
$r = add(2, 3)
CALL add(1,1)
`, nil)
	if e.Vars["$r"] != 5 {
		t.Fatalf("r=%d", e.Vars["$r"])
	}
}

func TestDS3RepeatAndDefaultDelay(t *testing.T) {
	rec, e := runSrc(t, "DEFAULT_DELAY 25\nSTRING a\nREPEAT 2\n", nil)
	if len(pressEvents(rec)) != 3 {
		t.Fatalf("presses=%d", len(pressEvents(rec)))
	}
	if e.DefaultDelay != 25*time.Millisecond {
		t.Fatalf("default delay=%v", e.DefaultDelay)
	}
}

func TestDS3KeysCombos(t *testing.T) {
	rec, _ := runSrc(t, "CTRL ALT DELETE\nGUI r\nKEYCODE 4\nINJECT_MOD SHIFT\nCAPSLOCK\nNUMLOCK\nSCROLLOCK", nil)
	var combos int
	for _, ev := range rec.Events {
		if ev.Kind == "press" && ev.Mods != 0 {
			combos++
		}
	}
	if combos < 2 {
		t.Fatalf("combos=%d events=%+v", combos, rec.Events)
	}
}

func TestDS3HoldReleaseReset(t *testing.T) {
	rec, _ := runSrc(t, "HOLD A\nRELEASE A\nHOLD SHIFT\nRELEASE SHIFT\nRESET", nil)
	var down, up, release int
	for _, ev := range rec.Events {
		switch ev.Kind {
		case "down":
			down++
		case "up":
			up++
		case "release":
			release++
		}
	}
	if down != 2 || up != 2 || release < 1 {
		t.Fatalf("down=%d up=%d release=%d", down, up, release)
	}
}

func TestDS3RandomAndMouse(t *testing.T) {
	rec, _ := runSrc(t, `
RANDOM_LOWERCASE_LETTER
RANDOM_UPPERCASE_LETTER
RANDOM_LETTER
RANDOM_NUMBER
RANDOM_SPECIAL
RANDOM_CHAR
MOUSE_MOVE 5 -6
MOUSE_CLICK right
MOUSE_DOWN
MOUSE_UP
MOUSE_SCROLL 2
MOUSE_ACCEL 8
`, nil)
	var mouse int
	for _, ev := range rec.Events {
		if ev.Kind == "mouse" {
			mouse++
		}
	}
	if len(pressEvents(rec)) < 6 || mouse < 5 {
		t.Fatalf("presses=%d mouse=%d", len(pressEvents(rec)), mouse)
	}
}

func TestDS3LEDAndAttackMode(t *testing.T) {
	var leds []string
	var modes []string
	_, e := runSrc(t, "LED_R\nLED_G\nLED_OFF\nATTACKMODE HID STORAGE\nSAVE_ATTACKMODE\nATTACKMODE OFF\nRESTORE_ATTACKMODE", func(e *Exec) {
		e.OnLED = func(s string) { leds = append(leds, s) }
		e.OnAttackMode = func(s string) { modes = append(modes, s) }
	})
	if len(leds) != 3 || len(modes) < 2 {
		t.Fatalf("leds=%v modes=%v", leds, modes)
	}
	if e.Vars["$_CURRENT_ATTACKMODE"] == 0 {
		t.Fatalf("save/restore failed: %v", e.Vars)
	}
}

func TestDS3ExfilButtonLog(t *testing.T) {
	var buf bytes.Buffer
	_, e := runSrc(t, "DISABLE_BUTTON\nENABLE_BUTTON\nWAIT_FOR_BUTTON_PRESS\nEXFIL 65\nLOG hello\nWAIT_MS 1", func(e *Exec) {
		e.Exfil = &buf
		e.OnButtonWait = func() bool { return true }
	})
	if buf.Len() != 1 || buf.Bytes()[0] != 65 {
		t.Fatalf("exfil=%q", buf.Bytes())
	}
	if e.Vars["$_BUTTON_ENABLED"] != 1 {
		t.Fatalf("button var=%d", e.Vars["$_BUTTON_ENABLED"])
	}
}

func TestDS3StopPayload(t *testing.T) {
	rec, _ := runSrc(t, "STRING a\nSTOP_PAYLOAD\nSTRING b", nil)
	if len(pressEvents(rec)) != 1 {
		t.Fatalf("stop failed: %d", len(pressEvents(rec)))
	}
}

func TestDS3UnknownStatement(t *testing.T) {
	_, _, err := Parse("NOT_A_COMMAND foo")
	if err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("expected unknown error, got %v", err)
	}
}
