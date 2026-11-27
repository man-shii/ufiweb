package ducky

import (
	"testing"
	"time"
)

func run(t *testing.T, src string) ([]Event, *Exec) {
	t.Helper()
	events, e, err := DryRun(src)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	return presses(events), e
}

func presses(events []Event) []Event {
	out := make([]Event, 0, len(events))
	for _, e := range events {
		if e.Kind == "press" {
			out = append(out, e)
		}
	}
	return out
}

func TestHelloWorld(t *testing.T) {
	events, _ := run(t, "STRING Hello")
	if len(events) != 5 {
		t.Fatalf("want 5 presses, got %d: %+v", len(events), events)
	}
	if events[0].Mods != 0x02 || events[0].Code != 0x0b { // Shift+h
		t.Fatalf("first event = %+v", events[0])
	}
	if events[1].Mods != 0 || events[1].Code != 0x08 { // e
		t.Fatalf("second event = %+v", events[1])
	}
}

func TestDefineAndStringLn(t *testing.T) {
	src := "DEFINE #NAME World\nSTRING Hello #NAME\nSTRINGLN done\n"
	events, _ := run(t, src)
	// "Hello World" = 11 + "done" = 4 + ENTER = 16
	if len(events) != 16 {
		t.Fatalf("want 16 presses, got %d", len(events))
	}
	if events[15].Code != 0x28 {
		t.Fatalf("last should be ENTER, got %+v", events[15])
	}
}

func TestLoopAndAssignment(t *testing.T) {
	src := `
VAR $N = 3
WHILE ($N > 0)
  STRING a
  $N = ($N - 1)
END_WHILE
`
	events, e := run(t, src)
	if len(events) != 3 {
		t.Fatalf("want 3 presses, got %d", len(events))
	}
	if got := e.getVar("$N"); got != 0 {
		t.Fatalf("N=%d", got)
	}
}

func TestFunctionReturn(t *testing.T) {
	src := `
FUNCTION ADD($A, $B)
  RETURN ($A + $B)
END_FUNCTION
VAR $X = ADD(2, 3)
`
	_, e := run(t, src)
	if got := e.getVar("$X"); got != 5 {
		t.Fatalf("X=%d, want 5", got)
	}
}

func TestIfElse(t *testing.T) {
	src := `
VAR $A = 1
IF ($A == 1) THEN
  STRING y
ELSE
  STRING n
END_IF
`
	events, _ := run(t, src)
	if len(events) != 1 || events[0].Code != 0x1c { // 'y'
		t.Fatalf("events=%+v", events)
	}
}

func TestElseIf(t *testing.T) {
	src := `
VAR $A = 2
IF ($A == 1) THEN
  STRING a
ELSE IF ($A == 2) THEN
  STRING b
ELSE
  STRING c
END_IF
`
	events, _ := run(t, src)
	if len(events) != 1 || events[0].Code != 0x05 { // 'b'
		t.Fatalf("events=%+v", events)
	}
}

func TestCombo(t *testing.T) {
	events, _ := run(t, "CTRL ALT DELETE")
	if len(events) != 1 {
		t.Fatalf("events=%+v", events)
	}
	if events[0].Mods != 0x05 || events[0].Code != 0x4c {
		t.Fatalf("event=%+v", events[0])
	}
}

func TestRepeat(t *testing.T) {
	events, _ := run(t, "STRING a\nREPEAT 2")
	if len(events) != 3 {
		t.Fatalf("want 3, got %d", len(events))
	}
}

func TestAttackMode(t *testing.T) {
	var mode string
	nodes, funcs, err := Parse("ATTACKMODE HID STORAGE")
	if err != nil {
		t.Fatal(err)
	}
	e := New(&Recorder{})
	e.Sleep = func(time.Duration) {}
	e.SetFunctions(funcs)
	e.OnAttackMode = func(m string) { mode = m }
	if err := e.Run(nodes); err != nil {
		t.Fatal(err)
	}
	if mode != "HID STORAGE" {
		t.Fatalf("mode=%q", mode)
	}
	if got := e.getVar("$_CURRENT_ATTACKMODE"); got != 3 {
		t.Fatalf("attackmode var=%d", got)
	}
}

func TestDryRunNoSleep(t *testing.T) {
	events, _ := run(t, "DELAY 5000\nSTRING a")
	if len(events) != 1 {
		t.Fatalf("events=%+v", events)
	}
}

func TestUnknown(t *testing.T) {
	if _, _, err := Parse("FOO BAR"); err == nil {
		t.Fatal("expected error")
	}
}
