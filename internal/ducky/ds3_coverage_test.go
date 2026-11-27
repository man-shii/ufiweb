package ducky

import "testing"

func TestDS3StatementCoverage(t *testing.T) {
	cases := map[string]string{
		"rem":             "REM hello",
		"rem_block":       "REM_BLOCK\nx\nEND_REM",
		"string":          "STRING hi $X",
		"stringln":        "STRINGLN hi",
		"string_block":    "STRING\na\nb\nEND_STRING",
		"stringln_block":  "STRINGLN\na\nEND_STRINGLN",
		"delay":           "DELAY 10",
		"wait_ms":         "WAIT_MS 10",
		"default_delay":   "DEFAULT_DELAY 10",
		"defaultdelay":    "DEFAULTDELAY 10",
		"repeat":          "STRING a\nREPEAT 2",
		"attackmode_hid":  "ATTACKMODE HID",
		"attackmode_msd":  "ATTACKMODE STORAGE",
		"attackmode_both": "ATTACKMODE HID STORAGE",
		"attackmode_off":  "ATTACKMODE OFF",
		"attackmode_vid":  "ATTACKMODE VID_1234 PID_5678 MAN_UFI PROD_TEST SERIAL_01",
		"save_attackmode": "SAVE_ATTACKMODE",
		"restore_mode":    "RESTORE_ATTACKMODE",
		"inject_mod":      "INJECT_MOD SHIFT",
		"hold":            "HOLD A",
		"release":         "RELEASE A",
		"capslock":        "CAPSLOCK",
		"numlock":         "NUMLOCK",
		"scrollock":       "SCROLLOCK",
		"random_lower":    "RANDOM_LOWERCASE_LETTER",
		"random_upper":    "RANDOM_UPPERCASE_LETTER",
		"random_letter":   "RANDOM_LETTER",
		"random_number":   "RANDOM_NUMBER",
		"random_special":  "RANDOM_SPECIAL",
		"random_char":     "RANDOM_CHAR",
		"led_r":           "LED_R",
		"led_g":           "LED_G",
		"led_off":         "LED_OFF",
		"stop":            "STOP_PAYLOAD",
		"restart":         "RESTART_PAYLOAD",
		"reset":           "RESET",
		"hide_payload":    "HIDE_PAYLOAD",
		"restore_payload": "RESTORE_PAYLOAD",
		"exfil":           "EXFIL 65",
		"wait_button":     "WAIT_FOR_BUTTON_PRESS",
		"disable_button":  "DISABLE_BUTTON",
		"enable_button":   "ENABLE_BUTTON",
		"wait_caps":       "WAIT_FOR_CAPS_ON",
		"wait_num":        "WAIT_FOR_NUM_CHANGE",
		"wait_scroll":     "WAIT_FOR_SCROLL_OFF",
		"save_lock":       "SAVE_HOST_KEYBOARD_LOCK_STATE",
		"restore_lock":    "RESTORE_HOST_KEYBOARD_LOCK_STATE",
		"mouse_move":      "MOUSE_MOVE 1 2",
		"mouse_click":     "MOUSE_CLICK left",
		"mouse_down":      "MOUSE_DOWN",
		"mouse_up":        "MOUSE_UP",
		"mouse_scroll":    "MOUSE_SCROLL 1",
		"mouse_accel":     "MOUSE_ACCEL 8",
		"keycode":         "KEYCODE 4",
		"log":             "LOG hello",
		"define":          "DEFINE #X 1",
		"var":             "VAR $X = 1",
		"if":              "IF (1) THEN\nEND_IF",
		"while":           "WHILE (0)\nEND_WHILE",
		"function":        "FUNCTION f()\nEND_FUNCTION",
		"call":            "CALL f()",
		"button_def":      "BUTTON_DEF\nEND_BUTTON",
	}
	for name, src := range cases {
		src := src
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, _, err := Parse(src); err != nil {
				t.Fatalf("parse: %v", err)
			}
		})
	}
}

func TestDS3StringInterpolation(t *testing.T) {
	rec, _ := runSrc(t, "DEFINE #N world\nVAR $V = 42\nSTRING hi #N $V", nil)
	if len(pressEvents(rec)) == 0 {
		t.Fatal("no keys")
	}
}

func TestDS3HostLockSaveRestore(t *testing.T) {
	_, e := runSrc(t, "CAPSLOCK\nSAVE_HOST_KEYBOARD_LOCK_STATE\nCAPSLOCK\nRESTORE_HOST_KEYBOARD_LOCK_STATE", nil)
	if e.Vars["$_SAVED_CAPSLOCK_ON"] != 1 || e.Vars["$_CAPSLOCK_ON"] != 1 {
		t.Fatalf("lock vars=%v", e.Vars)
	}
}

func TestDS3ButtonDef(t *testing.T) {
	_, e := runSrc(t, "BUTTON_DEF\nSTRING x\nEND_BUTTON", nil)
	if e.Vars["$_BUTTON_USER_DEFINED"] != 1 {
		t.Fatalf("button def not recorded: %v", e.Vars)
	}
}
