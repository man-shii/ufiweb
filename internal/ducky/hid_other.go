//go:build !linux

package ducky

import "errors"

type HID struct{}

func OpenHID(string) (*HID, error)                { return nil, errors.New("HID writer is linux-only") }
func (h *HID) Close() error                       { return nil }
func (h *HID) Press(byte, byte) error             { return nil }
func (h *HID) Down(byte, byte) error              { return nil }
func (h *HID) Up(byte, byte) error                { return nil }
func (h *HID) Mouse(byte, int8, int8, int8) error { return nil }
func (h *HID) ReleaseAll() error                  { return nil }
