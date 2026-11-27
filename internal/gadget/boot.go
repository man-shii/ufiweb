package gadget

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

func rebootNow() {
	_ = exec.Command("/usr/bin/systemctl", "reboot", "--no-block").Run()
}

const PresetFile = "/etc/ufiweb/gadget.preset"

// 本机 ci_hdrc 对 P7（RNDIS+HID+MSD）/P8（全关）不可靠，产品层禁用
func supported(preset string) bool {
	return preset != "p7" && preset != "p8"
}

// SetPreset 记录“下次启动使用的组合”；重启后由 ufiweb-gadget.service 首次绑定。
func SetPreset(preset string) error {
	if _, err := specFor(preset); err != nil {
		return err
	}
	if !supported(preset) {
		return errors.New("p7/p8 unsupported on this controller")
	}
	if err := os.MkdirAll("/etc/ufiweb", 0o755); err != nil {
		return err
	}
	// 不 disable/mask mobian：由 ufiweb-gadget 的 Conflicts/Before 抢占；
	// 失败回退时 mobian 仍能正常接管 P0，避免“无 USB 也无热点”的死局。
	return os.WriteFile(PresetFile, []byte(preset+"\n"), 0o644)
}

func ResetPreset() {
	_ = os.Remove(PresetFile)
}

func PendingPreset() string {
	b, err := os.ReadFile(PresetFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Boot 在开机时执行：有预设文件就做首次绑定；失败则清除预设并重启回 mobian P0。
func Boot() error {
	preset := PendingPreset()
	if preset == "" {
		return nil // 交给 mobian-usb-gadget（P0）
	}
	if !supported(preset) {
		// 旧版可能留下 p7/p8；清除后重启，让 mobian 接管 P0
		ResetPreset()
		rebootNow()
		return errors.New("unsupported preset " + preset + ", rolled back to P0")
	}
	if _, err := specFor(preset); err != nil {
		ResetPreset()
		rebootNow()
		return nil
	}
	if err := NewManager().ApplySync(preset); err != nil {
		_ = os.WriteFile("/var/lib/ufiweb/state/last-failure",
			[]byte(time.Now().Format(time.RFC3339)+" boot "+preset+": "+err.Error()+"\n"), 0o644)
		ResetPreset()
		// 同步触发重启：Boot 返回后 CLI 会 log.Fatalf 退出，goroutine 会被一起杀掉
		rebootNow()
		return err
	}
	// 180s 内没有管理端请求则自动回退，避免错误 PID/组合把设备锁死
	_ = exec.Command("/usr/bin/systemd-run", "--collect", "--unit=ufiweb-gadget-confirm",
		"--on-active=180", "/usr/local/lib/ufiweb/confirm-check.sh").Run()
	return nil
}
