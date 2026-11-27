package ducky

// Writer 是 HID 输出抽象：真实设备写 /dev/hidg0，测试用 Recorder。
type Writer interface {
	Press(mods, code byte) error
	Down(mods, code byte) error
	Up(mods, code byte) error
	Mouse(btn byte, dx, dy, wheel int8) error
	ReleaseAll() error
}

// Recorder 记录事件，用于干跑与单测。
type Event struct {
	Kind  string // press/down/up/mouse/release
	Mods  byte
	Code  byte
	Btn   byte
	DX    int8
	DY    int8
	Wheel int8
}

type Recorder struct {
	Events []Event
}

func (r *Recorder) Press(mods, code byte) error {
	r.Events = append(r.Events, Event{Kind: "press", Mods: mods, Code: code})
	return nil
}
func (r *Recorder) Down(mods, code byte) error {
	r.Events = append(r.Events, Event{Kind: "down", Mods: mods, Code: code})
	return nil
}
func (r *Recorder) Up(mods, code byte) error {
	r.Events = append(r.Events, Event{Kind: "up", Mods: mods, Code: code})
	return nil
}
func (r *Recorder) Mouse(btn byte, dx, dy, wheel int8) error {
	r.Events = append(r.Events, Event{Kind: "mouse", Btn: btn, DX: dx, DY: dy, Wheel: wheel})
	return nil
}
func (r *Recorder) ReleaseAll() error {
	r.Events = append(r.Events, Event{Kind: "release"})
	return nil
}

type nopWriter struct{}

func (nopWriter) Press(byte, byte) error             { return nil }
func (nopWriter) Down(byte, byte) error              { return nil }
func (nopWriter) Up(byte, byte) error                { return nil }
func (nopWriter) Mouse(byte, int8, int8, int8) error { return nil }
func (nopWriter) ReleaseAll() error                  { return nil }
