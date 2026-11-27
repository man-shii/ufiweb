//go:build !linux

package api

import (
	"errors"
	"os"
	"os/exec"
)

func startShell(uint16, uint16) (*os.File, *exec.Cmd, error) {
	return nil, nil, errors.New("terminal is linux-only")
}

func resizeShell(*os.File, uint16, uint16) error { return nil }
