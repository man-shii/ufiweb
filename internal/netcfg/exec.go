package netcfg

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// runFn 可在测试中替换。
var runFn = runCmd

func runCmd(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func nmcli(timeout time.Duration, args ...string) (string, error) {
	return runFn(timeout, "nmcli", args...)
}

// splitNmcli 解析 nmcli -t 输出：分隔符为未转义的 ':'，支持 '\:' 与 '\\'。
func splitNmcli(line string) []string {
	var out []string
	var b strings.Builder
	esc := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if esc {
			b.WriteByte(c)
			esc = false
			continue
		}
		switch c {
		case '\\':
			esc = true
		case ':':
			out = append(out, b.String())
			b.Reset()
		default:
			b.WriteByte(c)
		}
	}
	out = append(out, b.String())
	return out
}
