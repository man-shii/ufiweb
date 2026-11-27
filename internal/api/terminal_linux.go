//go:build linux

package api

import (
	"os"
	"os/exec"

	"github.com/creack/pty"
)

func startShell(cols, rows uint16) (*os.File, *exec.Cmd, error) {
	cmd := exec.Command("/bin/bash", "-l")
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "LANG=C.UTF-8")
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: cols, Rows: rows})
	if err != nil {
		return nil, nil, err
	}
	return f, cmd, nil
}

func resizeShell(f *os.File, cols, rows uint16) error {
	return pty.Setsize(f, &pty.Winsize{Cols: cols, Rows: rows})
}
