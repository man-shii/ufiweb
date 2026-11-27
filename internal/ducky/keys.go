package ducky

import "strings"

var modifierCodes = map[string]byte{
	"CTRL": 0x01, "CONTROL": 0x01,
	"SHIFT": 0x02,
	"ALT":   0x04, "OPTION": 0x04,
	"GUI": 0x08, "WINDOWS": 0x08, "COMMAND": 0x08, "CMD": 0x08,
}

var namedKeys = map[string]byte{
	"ENTER": 0x28, "RETURN": 0x28,
	"ESC": 0x29, "ESCAPE": 0x29,
	"BACKSPACE": 0x2a, "BKSP": 0x2a,
	"TAB":      0x2b,
	"SPACE":    0x2c,
	"CAPSLOCK": 0x39, "CAPS": 0x39,
	"F1": 0x3a, "F2": 0x3b, "F3": 0x3c, "F4": 0x3d, "F5": 0x3e, "F6": 0x3f,
	"F7": 0x40, "F8": 0x41, "F9": 0x42, "F10": 0x43, "F11": 0x44, "F12": 0x45,
	"PRINTSCREEN": 0x46, "PRTSC": 0x46,
	"SCROLLLOCK": 0x47, "SCROLLOCK": 0x47,
	"PAUSE": 0x48, "BREAK": 0x48,
	"INSERT": 0x49, "INS": 0x49,
	"HOME":   0x4a,
	"PAGEUP": 0x4b, "PGUP": 0x4b,
	"DELETE": 0x4c, "DEL": 0x4c,
	"END":      0x4d,
	"PAGEDOWN": 0x4e, "PGDN": 0x4e,
	"RIGHT": 0x4f, "RIGHTARROW": 0x4f,
	"LEFT": 0x50, "LEFTARROW": 0x50,
	"DOWN": 0x51, "DOWNARROW": 0x51,
	"UP": 0x52, "UPARROW": 0x52,
	"NUMLOCK": 0x53,
	"MENU":    0x65, "APP": 0x65,
}

var shiftChars = map[rune]byte{
	'A': 'a', 'B': 'b', 'C': 'c', 'D': 'd', 'E': 'e', 'F': 'f', 'G': 'g', 'H': 'h',
	'I': 'i', 'J': 'j', 'K': 'k', 'L': 'l', 'M': 'm', 'N': 'n', 'O': 'o', 'P': 'p',
	'Q': 'q', 'R': 'r', 'S': 's', 'T': 't', 'U': 'u', 'V': 'v', 'W': 'w', 'X': 'x',
	'Y': 'y', 'Z': 'z',
}

var baseChars = map[rune]byte{
	'a': 0x04, 'b': 0x05, 'c': 0x06, 'd': 0x07, 'e': 0x08, 'f': 0x09, 'g': 0x0a,
	'h': 0x0b, 'i': 0x0c, 'j': 0x0d, 'k': 0x0e, 'l': 0x0f, 'm': 0x10, 'n': 0x11,
	'o': 0x12, 'p': 0x13, 'q': 0x14, 'r': 0x15, 's': 0x16, 't': 0x17, 'u': 0x18,
	'v': 0x19, 'w': 0x1a, 'x': 0x1b, 'y': 0x1c, 'z': 0x1d,
	'1': 0x1e, '2': 0x1f, '3': 0x20, '4': 0x21, '5': 0x22, '6': 0x23, '7': 0x24,
	'8': 0x25, '9': 0x26, '0': 0x27,
	' ': 0x2c, '-': 0x2d, '=': 0x2e, '[': 0x2f, ']': 0x30, '\\': 0x31,
	';': 0x33, '\'': 0x34, '`': 0x35, ',': 0x36, '.': 0x37, '/': 0x38,
}

var shiftSymbols = map[rune]rune{
	'!': '1', '@': '2', '#': '3', '$': '4', '%': '5', '^': '6', '&': '7',
	'*': '8', '(': '9', ')': '0', '_': '-', '+': '=', '{': '[', '}': ']',
	'|': '\\', ':': ';', '"': '\'', '~': '`', '<': ',', '>': '.', '?': '/',
}

// charKey 把 US 布局下的一个字符映射成 (mods,keycode)。
func charKey(r rune) (byte, byte, bool) {
	if low, ok := shiftChars[r]; ok {
		return 0x02, baseChars[rune(low)], true
	}
	if base, ok := baseChars[r]; ok {
		return 0, base, true
	}
	if base, ok := shiftSymbols[r]; ok {
		return 0x02, baseChars[base], true
	}
	switch r {
	case '\n':
		return 0, 0x28, true
	case '\t':
		return 0, 0x2b, true
	case '\r':
		return 0, 0, false
	}
	return 0, 0, false
}

// parseKeyToken 解析单个键名（CTRL/SHIFT/字母/名字）。
func parseKeyToken(tok string) (mod byte, code byte, isMod bool, ok bool) {
	up := strings.ToUpper(tok)
	if m, exists := modifierCodes[up]; exists {
		return m, 0, true, true
	}
	if c, exists := namedKeys[up]; exists {
		return 0, c, false, true
	}
	rs := []rune(tok)
	if len(rs) == 1 {
		if m, c, exists := charKey(rs[0]); exists {
			return m, c, false, true
		}
	}
	return 0, 0, false, false
}

// parseCombo 解析 "CTRL ALT DELETE" / "GUI r"。
func parseCombo(tokens []string) (mods byte, code byte, ok bool) {
	if len(tokens) == 0 {
		return 0, 0, false
	}
	var keyCode byte
	var haveKey bool
	for _, t := range tokens {
		m, c, isMod, valid := parseKeyToken(t)
		if !valid {
			return 0, 0, false
		}
		if isMod {
			mods |= m
		} else {
			if haveKey {
				return 0, 0, false // 只允许一个主键
			}
			keyCode = c
			haveKey = true
			mods |= m
		}
	}
	return mods, keyCode, haveKey
}
