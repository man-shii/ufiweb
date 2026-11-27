package api

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSSHKeys(t *testing.T) {
	dir := t.TempDir()
	old := sshAuthorizedKeys
	sshAuthorizedKeys = filepath.Join(dir, "authorized_keys")
	defer func() { sshAuthorizedKeys = old }()

	if readKeys() == nil {
		t.Fatal("readKeys should return empty slice")
	}
	if validSSHKey("bad key") {
		t.Fatal("bad key accepted")
	}
	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestKeyForUnitTestingOnly000000000000000000 test@host"
	if !validSSHKey(key) {
		t.Fatal("valid key rejected")
	}
	if err := appendKey(key); err != nil {
		t.Fatal(err)
	}
	if got := readKeys(); len(got) != 1 || got[0] != key {
		t.Fatalf("keys=%v", got)
	}
	if err := removeKey(key); err != nil {
		t.Fatal(err)
	}
	if got := readKeys(); len(got) != 0 {
		t.Fatalf("keys not removed: %v", got)
	}
	if _, err := os.Stat(sshAuthorizedKeys); err != nil {
		t.Fatal(err)
	}
}
