package ducky

import (
	"fmt"
	"io"
	"math/rand"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type Exec struct {
	W Writer

	Vars  map[string]int64
	funcs map[string]*FuncNode

	KeyDelay     time.Duration
	DefaultDelay time.Duration
	Sleep        func(time.Duration)

	Steps    int
	MaxSteps int
	stop     atomic.Bool
	Restart  bool

	Rand *rand.Rand

	OnAttackMode func(mode string)
	OnLED        func(which string)
	OnButtonWait func() bool
	OnLog        func(string)
	Exfil        io.Writer

	last     Node
	depth    int
	saved    map[string]string
	button   *ButtonDefNode
	keyState map[string]byte
}

func New(w Writer) *Exec {
	if w == nil {
		w = nopWriter{}
	}
	e := &Exec{
		W:        w,
		Vars:     map[string]int64{},
		KeyDelay: 8 * time.Millisecond,
		MaxSteps: 500000,
		Sleep:    time.Sleep,
		Rand:     rand.New(rand.NewSource(time.Now().UnixNano())),
		keyState: map[string]byte{},
	}
	e.initVars()
	return e
}

func (e *Exec) initVars() {
	def := map[string]int64{
		"$_BUTTON_ENABLED": 1, "$_BUTTON_USER_DEFINED": 0, "$_BUTTON_PUSH_RECEIVED": 0,
		"$_BUTTON_TIMEOUT":      1000,
		"$_SYSTEM_LEDS_ENABLED": 1, "$_STORAGE_LEDS_ENABLED": 1,
		"$_LED_CONTINUOUS_SHOW_STORAGE_ACTIVITY": 1, "$_INJECTING_LEDS_ENABLED": 1,
		"$_EXFIL_LEDS_ENABLED": 1, "$_LED_SHOW_CAPS": 0, "$_LED_SHOW_NUM": 0, "$_LED_SHOW_SCROLL": 0,
		"$_CURRENT_ATTACKMODE": 1,
		"$_RANDOM_MIN":         0, "$_RANDOM_MAX": 9,
		"$_JITTER_ENABLED": 0, "$_JITTER_MAX": 20,
		"$_CAPSLOCK_ON": 0, "$_NUMLOCK_ON": 0, "$_SCROLLLOCK_ON": 0,
		"$_SAVED_CAPSLOCK_ON": 0, "$_SAVED_NUMLOCK_ON": 0, "$_SAVED_SCROLLLOCK_ON": 0,
		"$_RECEIVED_HOST_LOCK_LED_REPLY":     0,
		"$_STORAGE_ACTIVITY_TIMEOUT":         1000,
		"$_EXFIL_MODE_ENABLED":               0,
		"$_HOST_CONFIGURATION_REQUEST_COUNT": 0,
	}
	for k, v := range def {
		e.Vars[k] = v
	}
}

func (e *Exec) SetFunctions(f map[string]*FuncNode) { e.funcs = f }

// StopExec 可被其它 goroutine 调用。
func (e *Exec) StopExec() { e.stop.Store(true) }

func (e *Exec) stopped() bool { return e.stop.Load() }

func (e *Exec) getVar(name string) int64 {
	if v, ok := e.Vars[name]; ok {
		return v & 0xFFFF
	}
	return 0
}

func (e *Exec) setVar(name string, v int64) { e.Vars[name] = v & 0xFFFF }

// Run 执行解析后的节点；支持 RESTART_PAYLOAD。
func (e *Exec) Run(nodes []Node) error {
	defer func() { _ = e.W.ReleaseAll() }()
	for {
		e.Restart = false
		if _, _, err := e.execBlock(nodes); err != nil {
			return err
		}
		if !e.Restart {
			return nil
		}
	}
}

func (e *Exec) execBlock(nodes []Node) (bool, int64, error) {
	for _, n := range nodes {
		e.Steps++
		if e.Steps > e.MaxSteps {
			return false, 0, fmt.Errorf("step limit exceeded")
		}
		if e.stopped() {
			return false, 0, nil
		}
		ret, val, err := e.execNode(n)
		if err != nil || ret {
			return ret, val, err
		}
	}
	return false, 0, nil
}

func (e *Exec) execNode(n Node) (bool, int64, error) {
	switch v := n.(type) {
	case *TextNode:
		e.last = n
		if err := e.typeText(e.interpolate(v.Text)); err != nil {
			return false, 0, err
		}
		if v.Newline {
			if err := e.tap(0, 0x28); err != nil {
				return false, 0, err
			}
		}
	case *DelayNode:
		e.last = n
		ms, err := v.Expr.eval(e)
		if err != nil {
			return false, 0, err
		}
		e.sleepMS(ms)
	case *ComboNode:
		e.last = n
		if err := e.tap(v.Mods, v.Code); err != nil {
			return false, 0, err
		}
	case *CmdNode:
		prev := e.last
		e.last = n
		return e.execCmd(v, prev)
	case *IfNode:
		cond, err := v.Cond.eval(e)
		if err != nil {
			return false, 0, err
		}
		if cond != 0 {
			return e.execBlock(v.Then)
		}
		return e.execBlock(v.Else)
	case *WhileNode:
		for {
			e.Steps++
			if e.Steps > e.MaxSteps {
				return false, 0, fmt.Errorf("while step limit exceeded")
			}
			cond, err := v.Cond.eval(e)
			if err != nil {
				return false, 0, err
			}
			if cond == 0 || e.stopped() {
				return false, 0, nil
			}
			if ret, val, err := e.execBlock(v.Body); err != nil || ret {
				return ret, val, err
			}
		}
	case *FuncNode:
		if e.funcs == nil {
			e.funcs = map[string]*FuncNode{}
		}
		e.funcs[v.Name] = v
	case *VarNode:
		val, err := v.Expr.eval(e)
		if err != nil {
			return false, 0, err
		}
		e.setVar(v.Name, val)
	case *AssignNode:
		val, err := v.Expr.eval(e)
		if err != nil {
			return false, 0, err
		}
		e.setVar(v.Name, val)
	case *ReturnNode:
		if v.Expr == nil {
			return true, 0, nil
		}
		val, err := v.Expr.eval(e)
		if err != nil {
			return false, 0, err
		}
		return true, val, nil
	case *CallNode:
		_, err := v.Call.eval(e)
		if err != nil {
			return false, 0, err
		}
	case *ButtonDefNode:
		e.button = v
		e.Vars["$_BUTTON_USER_DEFINED"] = 1
	}
	return false, 0, nil
}

func (e *Exec) execCmd(c *CmdNode, prev Node) (bool, int64, error) {
	arg := func(i int) string {
		if i < len(c.Args) {
			return c.Args[i]
		}
		return ""
	}
	switch c.Name {
	case "DEFAULT_DELAY", "DEFAULTDELAY":
		v, err := parseExpr(arg(0))
		if err != nil {
			return false, 0, err
		}
		n, _ := v.eval(e)
		e.DefaultDelay = time.Duration(n) * time.Millisecond
	case "REPEAT":
		if prev == nil {
			return false, 0, nil
		}
		v, err := parseExpr(arg(0))
		if err != nil {
			return false, 0, err
		}
		n, _ := v.eval(e)
		for i := int64(0); i < n; i++ {
			if e.stopped() {
				break
			}
			if _, _, err := e.execNode(prev); err != nil {
				return false, 0, err
			}
		}
	case "ATTACKMODE":
		e.applyAttackMode(c.Args)
	case "SAVE_ATTACKMODE":
		if e.saved == nil {
			e.saved = map[string]string{}
		}
		e.saved["mode"] = strconv.FormatInt(e.Vars["$_CURRENT_ATTACKMODE"], 10)
		e.saved["vid"] = strconv.FormatInt(e.Vars["$_CURRENT_VID"], 10)
		e.saved["pid"] = strconv.FormatInt(e.Vars["$_CURRENT_PID"], 10)
	case "RESTORE_ATTACKMODE":
		if e.saved != nil {
			if m, ok := e.saved["mode"]; ok {
				e.Vars["$_CURRENT_ATTACKMODE"], _ = strconv.ParseInt(m, 10, 64)
			}
			if v, ok := e.saved["vid"]; ok {
				e.Vars["$_CURRENT_VID"], _ = strconv.ParseInt(v, 10, 64)
			}
			if p, ok := e.saved["pid"]; ok {
				e.Vars["$_CURRENT_PID"], _ = strconv.ParseInt(p, 10, 64)
			}
		}
	case "INJECT_MOD":
		if m, _, isMod, ok := parseKeyToken(arg(0)); ok && isMod {
			if err := e.W.Down(m, 0); err != nil {
				return false, 0, err
			}
			e.sleepMS(50)
			if err := e.W.Up(m, 0); err != nil {
				return false, 0, err
			}
		}
	case "HOLD":
		if m, code, _, ok := parseKeyToken(arg(0)); ok {
			if err := e.W.Down(m, code); err != nil {
				return false, 0, err
			}
			e.keyState[strings.ToUpper(arg(0))] = m
		}
	case "RELEASE":
		if m, code, _, ok := parseKeyToken(arg(0)); ok {
			if err := e.W.Up(m, code); err != nil {
				return false, 0, err
			}
			delete(e.keyState, strings.ToUpper(arg(0)))
		}
	case "CAPSLOCK", "NUMLOCK", "SCROLLOCK":
		var v string
		switch c.Name {
		case "CAPSLOCK":
			v = "$_CAPSLOCK_ON"
		case "NUMLOCK":
			v = "$_NUMLOCK_ON"
		default:
			v = "$_SCROLLLOCK_ON"
		}
		e.Vars[v] = 1 - e.Vars[v]
		code := byte(0x39)
		if c.Name == "NUMLOCK" {
			code = 0x53
		} else if c.Name == "SCROLLOCK" {
			code = 0x47
		}
		return false, 0, e.tap(0, code)
	case "RANDOM_LOWERCASE_LETTER":
		return false, 0, e.typeText(string(rune('a' + e.Rand.Intn(26))))
	case "RANDOM_UPPERCASE_LETTER":
		return false, 0, e.typeText(string(rune('A' + e.Rand.Intn(26))))
	case "RANDOM_LETTER":
		const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
		return false, 0, e.typeText(string(letters[e.Rand.Intn(len(letters))]))
	case "RANDOM_NUMBER":
		return false, 0, e.typeText(string(rune('0' + e.Rand.Intn(10))))
	case "RANDOM_SPECIAL":
		const special = "!@#$%^&*()"
		return false, 0, e.typeText(string(special[e.Rand.Intn(len(special))]))
	case "RANDOM_CHAR":
		const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*()"
		return false, 0, e.typeText(string(chars[e.Rand.Intn(len(chars))]))
	case "LED_R", "LED_G", "LED_OFF":
		if e.OnLED != nil {
			e.OnLED(c.Name)
		}
	case "STOP_PAYLOAD":
		e.stop.Store(true)
	case "RESTART_PAYLOAD":
		e.Restart = true
		e.stop.Store(true)
	case "RESET":
		if err := e.W.ReleaseAll(); err != nil {
			return false, 0, err
		}
	case "HIDE_PAYLOAD", "RESTORE_PAYLOAD":
		// payload 不在共享镜像内，语义等价，直接成功
	case "EXFIL":
		v, err := parseExpr(arg(0))
		if err != nil {
			return false, 0, err
		}
		n, _ := v.eval(e)
		b := []byte{byte(n)}
		if e.Exfil != nil {
			_, _ = e.Exfil.Write(b)
		}
	case "WAIT_FOR_BUTTON_PRESS":
		if e.Vars["$_BUTTON_ENABLED"] == 0 {
			break
		}
		if e.OnButtonWait != nil && !e.OnButtonWait() {
			e.stop.Store(true)
		}
	case "DISABLE_BUTTON":
		e.Vars["$_BUTTON_ENABLED"] = 0
	case "ENABLE_BUTTON":
		e.Vars["$_BUTTON_ENABLED"] = 1
	case "WAIT_FOR_CAPS_ON", "WAIT_FOR_CAPS_OFF", "WAIT_FOR_CAPS_CHANGE",
		"WAIT_FOR_NUM_ON", "WAIT_FOR_NUM_OFF", "WAIT_FOR_NUM_CHANGE",
		"WAIT_FOR_SCROLL_ON", "WAIT_FOR_SCROLL_OFF", "WAIT_FOR_SCROLL_CHANGE":
		// 无 HID OUT 时退化为立即继续（设计文档 §3.15）
		e.sleepMS(20)
	case "SAVE_HOST_KEYBOARD_LOCK_STATE":
		e.Vars["$_SAVED_CAPSLOCK_ON"] = e.Vars["$_CAPSLOCK_ON"]
		e.Vars["$_SAVED_NUMLOCK_ON"] = e.Vars["$_NUMLOCK_ON"]
		e.Vars["$_SAVED_SCROLLLOCK_ON"] = e.Vars["$_SCROLLLOCK_ON"]
	case "RESTORE_HOST_KEYBOARD_LOCK_STATE":
		e.Vars["$_CAPSLOCK_ON"] = e.Vars["$_SAVED_CAPSLOCK_ON"]
		e.Vars["$_NUMLOCK_ON"] = e.Vars["$_SAVED_NUMLOCK_ON"]
		e.Vars["$_SCROLLLOCK_ON"] = e.Vars["$_SAVED_SCROLLLOCK_ON"]
	case "MOUSE_MOVE":
		dx, _ := strconv.Atoi(arg(0))
		dy, _ := strconv.Atoi(arg(1))
		return false, 0, e.W.Mouse(0, int8(clamp(dx, -127, 127)), int8(clamp(dy, -127, 127)), 0)
	case "MOUSE_CLICK":
		btn := byte(1)
		switch strings.ToLower(arg(0)) {
		case "right":
			btn = 2
		case "middle":
			btn = 4
		}
		return false, 0, e.W.Mouse(btn, 0, 0, 0)
	case "MOUSE_DOWN":
		return false, 0, e.W.Mouse(1, 0, 0, 0)
	case "MOUSE_UP":
		return false, 0, e.W.Mouse(0, 0, 0, 0)
	case "MOUSE_SCROLL":
		n, _ := strconv.Atoi(arg(0))
		return false, 0, e.W.Mouse(0, 0, 0, int8(clamp(n, -127, 127)))
	case "MOUSE_ACCEL":
		// 预留：当前按 1 像素步进
	case "KEYCODE":
		n, _ := strconv.ParseInt(arg(0), 0, 16)
		return false, 0, e.tap(0, byte(n))
	case "LOG":
		if e.OnLog != nil {
			e.OnLog(arg(0))
		}
	default:
		return false, 0, fmt.Errorf("unsupported command %s", c.Name)
	}
	return false, 0, nil
}

func (e *Exec) applyAttackMode(args []string) {
	mode := int64(0)
	var vid, pid string
	for _, a := range args {
		up := strings.ToUpper(a)
		switch up {
		case "HID":
			mode |= 1
		case "STORAGE":
			mode |= 2
		case "OFF":
			mode = 0
		}
		if strings.HasPrefix(up, "VID_") {
			vid = up[4:]
		}
		if strings.HasPrefix(up, "PID_") {
			pid = up[4:]
		}
	}
	e.Vars["$_CURRENT_ATTACKMODE"] = mode
	if vid != "" {
		if v, err := strconv.ParseInt(vid, 16, 64); err == nil {
			e.Vars["$_CURRENT_VID"] = v
		}
	}
	if pid != "" {
		if v, err := strconv.ParseInt(pid, 16, 64); err == nil {
			e.Vars["$_CURRENT_PID"] = v
		}
	}
	if e.OnAttackMode != nil {
		name := ""
		if mode&1 != 0 {
			name = "HID"
		}
		if mode&2 != 0 {
			if name != "" {
				name += " "
			}
			name += "STORAGE"
		}
		if mode == 0 {
			name = "OFF"
		}
		e.OnAttackMode(name)
	}
}

func (e *Exec) tap(mods, code byte) error {
	if err := e.W.Press(mods, code); err != nil {
		return err
	}
	if e.Vars["$_JITTER_ENABLED"] != 0 {
		max := e.Vars["$_JITTER_MAX"]
		if max > 0 {
			e.sleepMS(e.Rand.Int63n(max + 1))
		}
	}
	e.sleepMS(int64(e.KeyDelay / time.Millisecond))
	return nil
}

func (e *Exec) typeText(s string) error {
	for _, r := range s {
		mods, code, ok := charKey(r)
		if !ok {
			return fmt.Errorf("unsupported character %q", string(r))
		}
		if err := e.tap(mods, code); err != nil {
			return err
		}
		if e.DefaultDelay > 0 {
			e.Sleep(e.DefaultDelay)
		}
	}
	return nil
}

func (e *Exec) interpolate(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '$' && i+1 < len(s) {
			j := i + 1
			for j < len(s) && (isAlnum(s[j]) || s[j] == '_') {
				j++
			}
			name := s[i:j]
			if _, ok := e.Vars[name]; ok {
				b.WriteString(strconv.FormatInt(e.getVar(name), 10))
				i = j - 1
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (e *Exec) sleepMS(ms int64) {
	if ms < 0 {
		ms = 0
	}
	if ms > 3600000 {
		ms = 3600000
	}
	if e.Sleep != nil {
		e.Sleep(time.Duration(ms) * time.Millisecond)
	}
}

func (e *Exec) callFunction(name string, args []int64) (int64, error) {
	fn := e.funcs[name]
	if fn == nil {
		return 0, fmt.Errorf("undefined function %s", name)
	}
	if e.depth >= 32 {
		return 0, fmt.Errorf("call depth exceeded")
	}
	e.depth++
	defer func() { e.depth-- }()

	saved := map[string]int64{}
	for i, p := range fn.Params {
		saved[p] = e.Vars[p]
		if i < len(args) {
			e.Vars[p] = args[i] & 0xFFFF
		} else {
			e.Vars[p] = 0
		}
	}
	_, val, err := e.execBlock(fn.Body)
	for k, v := range saved {
		e.Vars[k] = v
	}
	return val, err
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// DryRun 解析并干跑，返回录制事件，不产生真实按键。
func DryRun(src string) ([]Event, *Exec, error) {
	nodes, funcs, err := Parse(src)
	if err != nil {
		return nil, nil, err
	}
	rec := &Recorder{}
	e := New(rec)
	e.Sleep = func(time.Duration) {}
	e.SetFunctions(funcs)
	if err := e.Run(nodes); err != nil {
		return nil, nil, err
	}
	return rec.Events, e, nil
}
