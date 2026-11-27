package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateFAT32(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "t.img")
	if err := CreateFAT32(p, 64<<20, "TEST"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil || info.Size() != 64<<20 {
		t.Fatalf("size=%v err=%v", info, err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if b[510] != 0x55 || b[511] != 0xAA {
		t.Fatalf("bad boot signature %x %x", b[510], b[511])
	}
	if string(b[82:90]) != "FAT32   " {
		t.Fatalf("fstype = %q", string(b[82:90]))
	}
	if string(b[71:76]) != "TEST " {
		t.Fatalf("label = %q", string(b[71:82]))
	}
}

func TestImages(t *testing.T) {
	dir := t.TempDir()
	name, err := CreateImage(dir, "usb", 64)
	if err != nil {
		t.Fatal(err)
	}
	if name != "usb.img" {
		t.Fatalf("name=%q", name)
	}
	list, err := ListImages(dir)
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if err := DeleteImage(dir, name); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateImage(dir, "../evil", 64); err == nil {
		t.Fatal("path traversal must fail")
	}
}
