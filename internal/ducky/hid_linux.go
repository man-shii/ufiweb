//go:build linux

package ducky

import (
	"os"
	"time"
)

// HID 写 /dev/hidg0（Report ID 1=键盘，2=鼠标）。
type HID struct {
	f        *os.File
	KeyDelay time.Duration
}

func OpenHID(path string) (*HID, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return &HID{f: f, KeyDelay: 18 * time.Millisecond}, nil
}

func (h *HID) Close() error { return h.f.Close() }

func (h *HID) write(b []byte) error {
	_, err := h.f.Write(b)
	return err
}

func (h *HID) Press(mods, code byte) error {
	if err := h.write([]byte{1, mods, 0, code, 0, 0, 0, 0, 0}); err != nil {
		return err
	}
	time.Sleep(h.KeyDelay)
	if err := h.write([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0}); err != nil {
		return err
	}
	// 给主机一个轮询周期，避免下一个报告覆盖尚未取走的按键
	time.Sleep(4 * time.Millisecond)
	return nil
}

func (h *HID) Down(mods, code byte) error {
	return h.write([]byte{1, mods, 0, code, 0, 0, 0, 0, 0})
}

func (h *HID) Up(_, _ byte) error {
	return h.write([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0})
}

func (h *HID) Mouse(btn byte, dx, dy, wheel int8) error {
	return h.write([]byte{2, btn, byte(dx), byte(dy), byte(wheel), 0})
}

func (h *HID) ReleaseAll() error {
	return h.write([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0})
}
