package gadget

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ufiweb/internal/storage"
)

const (
	root       = "/sys/kernel/config/usb_gadget/g1"
	stateDir   = "/var/lib/ufiweb/state"
	runDir     = "/run/ufiweb"
	imagesDir  = "/var/lib/ufiweb/images"
	ffsMount   = "/dev/usb-ffs/adb"
	defaultUDC = "ci_hdrc.0"
)

// HID 报告描述符：键盘(ID1, 8B) + 鼠标(ID2, 5B) + 多媒体(ID3, 2B)，共 154 字节。
const hidHex = "05 01 09 06 a1 01 85 01 05 07 19 e0 29 e7 15 00 25 01 75 01 95 08 81 02 " +
	"95 01 75 08 81 01 95 06 75 08 15 00 25 65 05 07 19 00 29 65 81 00 " +
	"05 08 19 01 29 05 95 05 75 01 91 02 95 01 75 03 91 01 c0 " +
	"05 01 09 02 a1 01 85 02 09 01 a1 00 05 09 19 01 29 03 15 00 25 01 95 03 75 01 81 02 " +
	"95 01 75 05 81 01 05 01 09 30 09 31 15 81 25 7f 75 08 95 02 81 06 " +
	"09 38 15 81 25 7f 75 08 95 01 81 06 c0 c0 " +
	"05 0c 09 01 a1 01 85 03 15 00 26 ff 03 19 00 2a ff 03 75 10 95 01 81 00 c0"

type spec struct {
	vid, pid string
	man      string
	prod     string
	serial   string
	ffs      bool
	msd      bool
	hid      bool
	rndis    bool
	hidNoOut bool
}

func specFor(p string) (spec, error) {
	switch p {
	case "p0":
		return spec{vid: "0x05c6", pid: "0x9018", man: "UFIWeb", prod: "UFIWeb P0", serial: "UFIWEBP0", ffs: true, rndis: true}, nil
	case "p1":
		return spec{vid: "0x05c6", pid: "0x9018", man: "UFIWeb", prod: "UFIWeb P1", serial: "UFIWEB0001", ffs: true, msd: true}, nil
	case "p2":
		return spec{vid: "0x05c6", pid: "0x9018", man: "UFIWeb", prod: "UFIWeb P2", serial: "UFIWEB0002", ffs: true, hid: true}, nil
	case "p3":
		return spec{vid: "0x05c6", pid: "0x9018", man: "UFIWeb", prod: "UFIWeb P3", serial: "UFIWEB0003", ffs: true, msd: true, hid: true, hidNoOut: true}, nil
	case "p4":
		return spec{vid: "0x1d6b", pid: "0x0104", man: "UFIWeb", prod: "UFIWeb P4", serial: "UFIWEB0004", msd: true, hid: true}, nil
	case "p5":
		return spec{vid: "0x1d6b", pid: "0x0104", man: "UFIWeb", prod: "UFIWeb P5", serial: "UFIWEB0005", hid: true}, nil
	case "p6":
		return spec{vid: "0x1d6b", pid: "0x0104", man: "UFIWeb", prod: "UFIWeb P6", serial: "UFIWEB0006", msd: true}, nil
	case "p7":
		return spec{vid: "0x1d6b", pid: "0x0104", man: "UFIWeb", prod: "UFIWeb P7", serial: "UFIWEB0007", rndis: true, msd: true, hid: true, hidNoOut: true}, nil
	case "p8":
		return spec{vid: "0x1d6b", pid: "0x0104", man: "UFIWeb", prod: "UFIWeb P8", serial: "UFIWEB0008"}, nil
	default:
		return spec{}, fmt.Errorf("unknown preset %q", p)
	}
}

type Manager struct {
	mu       sync.Mutex
	UDC      string
	Image    string
	applying bool
	LastErr  string
}

func NewManager() *Manager {
	return &Manager{UDC: defaultUDC, Image: filepath.Join(imagesDir, "usb.img")}
}

type pending struct {
	Prev     string `json:"prev"`
	Next     string `json:"next"`
	Started  int64  `json:"started"`
	Deadline int64  `json:"deadline"`
}

type state struct {
	Preset  string `json:"preset"`
	UDC     string `json:"udc"`
	Updated int64  `json:"updated"`
}

func (m *Manager) Applying() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applying
}

func (m *Manager) Error() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.LastErr
}

// ApplySync 供 CLI/救援使用。
func (m *Manager) ApplySync(preset string) error {
	return m.apply(preset, currentPreset())
}

// ApplyAsync 在后台切换组合；立即返回，避免 adbd 重启打断 HTTP 响应。
func (m *Manager) ApplyAsync(preset string) error {
	if _, err := specFor(preset); err != nil {
		return err
	}
	m.mu.Lock()
	if m.applying {
		m.mu.Unlock()
		return errors.New("busy")
	}
	m.applying = true
	prev := currentPreset()
	m.mu.Unlock()

	go func() {
		// 给 HTTP 响应留出时间，避免 adbd 重启时把 202 响应掐断
		time.Sleep(800 * time.Millisecond)
		err := m.apply(preset, prev)
		m.mu.Lock()
		m.applying = false
		if err != nil {
			m.LastErr = err.Error()
		} else {
			m.LastErr = ""
		}
		m.mu.Unlock()
	}()
	return nil
}

func (m *Manager) apply(preset, prev string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	_ = os.MkdirAll(runDir, 0o755)
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.MkdirAll(imagesDir, 0o755)
	m.step("apply %s (prev=%s)", preset, prev)
	writePending(pending{Prev: prev, Next: preset, Started: time.Now().Unix(), Deadline: time.Now().Unix() + 45})

	if m.isCurrent(preset) {
		m.step("already %s, skip", preset)
		writeState(preset, m.UDC)
		_ = os.Remove(filepath.Join(runDir, "pending.json"))
		return nil
	}

	sp, err := specFor(preset)
	if err != nil {
		return err
	}
	b, _ := os.ReadFile(filepath.Join(root, "UDC"))
	m.step("start preset=%s udc=%q", preset, strings.TrimSpace(string(b)))
	m.unbind()
	m.step("unbound")
	m.waitIfaceGone("usb0", 3*time.Second)

	if err := m.recompose(sp); err != nil {
		if rbErr := m.rollback(prev); rbErr != nil {
			m.reboot(fmt.Sprintf("build failed: %v; rollback: %v", err, rbErr))
		}
		return fmt.Errorf("build: %w", err)
	}
	m.step("built")
	if err := m.bind(); err != nil {
		if rbErr := m.rollback(prev); rbErr != nil {
			m.reboot(fmt.Sprintf("bind failed: %v; rollback: %v", err, rbErr))
		}
		return fmt.Errorf("bind: %w", err)
	}
	m.step("bound")
	writeState(preset, m.UDC)
	_ = os.Remove(filepath.Join(runDir, "pending.json"))
	m.step("ok %s", preset)
	return nil
}

func (m *Manager) step(format string, args ...any) {
	_ = os.MkdirAll(stateDir, 0o755)
	f, err := os.OpenFile(filepath.Join(stateDir, "apply.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

// isCurrent 判断当前目标面是否已经等价于指定预设（跨 mobian 的 rndis.rndis.1 命名兼容）。
func (m *Manager) isCurrent(preset string) bool {
	b, err := os.ReadFile(filepath.Join(root, "UDC"))
	if err != nil || strings.TrimSpace(string(b)) != m.UDC {
		return false
	}
	configs, _ := os.ReadDir(filepath.Join(root, "configs"))
	has := map[string]bool{}
	for _, c := range configs {
		links, _ := os.ReadDir(filepath.Join(root, "configs", c.Name()))
		for _, l := range links {
			if l.Type()&os.ModeSymlink != 0 {
				has[l.Name()] = true
			}
		}
	}
	cur := ""
	switch {
	case has["ffs.adb"] && (has["rndis.0"] || has["rndis.1"]):
		cur = "p0"
	case has["ffs.adb"] && has["mass_storage.0"] && has["hid.usb0"]:
		cur = "p3"
	case has["ffs.adb"] && has["mass_storage.0"]:
		cur = "p1"
	case has["ffs.adb"] && has["hid.usb0"]:
		cur = "p2"
	case has["mass_storage.0"] && has["hid.usb0"]:
		cur = "p4"
	case has["mass_storage.0"]:
		cur = "p6"
	case has["hid.usb0"]:
		cur = "p5"
	}
	return cur == preset
}

func (m *Manager) waitIfaceGone(name string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat("/sys/class/net/" + name); err != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (m *Manager) rollback(prev string) error {
	if prev == "" {
		prev = "p0"
	}
	sp, err := specFor(prev)
	if err != nil {
		return err
	}
	m.unbind()
	m.waitIfaceGone("usb0", 3*time.Second)
	if err := m.recompose(sp); err != nil {
		return err
	}
	if err := m.bind(); err != nil {
		return err
	}
	writeState(prev, m.UDC)
	_ = os.Remove(filepath.Join(runDir, "pending.json"))
	return nil
}

// recompose 增量组合：保留 ffs + 运行中的 adbd，只增删其它功能，避免重枚举失败。
func (m *Manager) recompose(sp spec) error {
	keepFFS := sp.ffs && m.adbReady()
	m.step("recompose ffs=%v keepFFS=%v", sp.ffs, keepFFS)
	if !keepFFS {
		m.stopADB()
	}
	m.step("remove links/configs")
	m.removeLinksAndConfigs()
	m.step("remove functions")
	m.removeFunctionsExcept(keepFFS)
	m.step("base")
	if err := m.base(sp); err != nil {
		return err
	}
	m.step("functions start")
	if sp.ffs {
		if keepFFS {
			// 链接在最后统一处理
		} else if err := m.addFFS(); err != nil {
			return err
		}
		m.step("ffs ready")
	}
	if sp.rndis {
		m.step("add rndis")
		if err := m.addRNDIS(); err != nil {
			return err
		}
	}
	if sp.msd {
		m.step("add msd")
		if err := m.addMSD(); err != nil {
			m.step("add msd error: %v", err)
			return err
		}
		m.step("msd ready")
	}
	if sp.hid {
		m.step("add hid")
		if err := m.addHID(sp.hidNoOut); err != nil {
			m.step("add hid error: %v", err)
			return err
		}
	}
	// 链接顺序：非 ADB 接口在前，ffs 插到第 2 个位置（ADB = MI_01，匹配 Windows INF）
	var order []string
	if sp.msd {
		order = append(order, "mass_storage.0")
	}
	if sp.hid {
		order = append(order, "hid.usb0")
	}
	if sp.rndis {
		order = append(order, "rndis.0")
	}
	if sp.ffs {
		pos := 1
		if len(order) < pos {
			pos = len(order)
		}
		order = append(order[:pos], append([]string{"ffs.adb"}, order[pos:]...)...)
	}
	for _, name := range order {
		if err := link(filepath.Join(root, "functions", name), name); err != nil {
			return err
		}
	}
	m.step("recompose done")
	return nil
}

func (m *Manager) adbReady() bool {
	return mounted(ffsMount) && processAlive("adbd")
}

func (m *Manager) removeLinksAndConfigs() {
	if configs, err := os.ReadDir(filepath.Join(root, "configs")); err == nil {
		for _, c := range configs {
			dir := filepath.Join(root, "configs", c.Name())
			if ents, err := os.ReadDir(dir); err == nil {
				for _, e := range ents {
					if e.Type()&os.ModeSymlink != 0 {
						_ = os.Remove(filepath.Join(dir, e.Name()))
					}
				}
			}
			removeConfigDir(dir)
		}
	}
	if ents, err := os.ReadDir(filepath.Join(root, "os_desc")); err == nil {
		for _, e := range ents {
			if e.Type()&os.ModeSymlink != 0 {
				_ = os.Remove(filepath.Join(root, "os_desc", e.Name()))
			}
		}
	}
}

func (m *Manager) removeFunctionsExcept(keepFFS bool) {
	ents, err := os.ReadDir(filepath.Join(root, "functions"))
	if err != nil {
		return
	}
	for _, e := range ents {
		if keepFFS && e.Name() == "ffs.adb" {
			continue
		}
		removeFunction(filepath.Join(root, "functions", e.Name()))
	}
}

// reboot 是最后兜底：重启后 mobian-usb-gadget 会恢复 P0，adb 随之回来。
func (m *Manager) reboot(reason string) {
	_ = os.MkdirAll(stateDir, 0o755)
	_ = os.WriteFile(filepath.Join(stateDir, "last-failure"),
		[]byte(time.Now().Format(time.RFC3339)+" "+reason+"\n"), 0o644)
	_ = exec.Command("/usr/bin/systemctl", "reboot").Start()
}

func (m *Manager) build(preset string) error {
	sp, err := specFor(preset)
	if err != nil {
		return err
	}
	if err := m.base(sp); err != nil {
		return err
	}
	if sp.rndis {
		if err := m.addRNDIS(); err != nil {
			return err
		}
	}
	if sp.msd {
		if err := m.addMSD(); err != nil {
			return err
		}
	}
	if sp.hid {
		if err := m.addHID(sp.hidNoOut); err != nil {
			return err
		}
	}
	if sp.ffs {
		if err := m.addFFS(); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) base(sp spec) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	for _, d := range []string{"strings/0x409", "configs/c.1"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			// 旧 config 未清干净（重复 ID）时强制清一次再试
			if ents, derr := os.ReadDir(filepath.Join(root, "configs")); derr == nil {
				for _, c := range ents {
					removeConfigDir(filepath.Join(root, "configs", c.Name()))
				}
			}
			if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
				return fmt.Errorf("mkdir %s: %w", d, err)
			}
		}
	}
	attrs := map[string]string{
		"idVendor":                   sp.vid,
		"idProduct":                  sp.pid,
		"bcdUSB":                     "0x0200",
		"bcdDevice":                  "0x0100",
		"bDeviceClass":               "0x00",
		"bDeviceSubClass":            "0x00",
		"bDeviceProtocol":            "0x00",
		"configs/c.1/MaxPower":       "250",
		"configs/c.1/bmAttributes":   "0x80",
		"strings/0x409/serialnumber": sp.serial,
		"strings/0x409/manufacturer": sp.man,
		"strings/0x409/product":      sp.prod,
	}
	for k, v := range attrs {
		if err := writeAttr(filepath.Join(root, k), v); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	return nil
}

func (m *Manager) addRNDIS() error {
	m.waitIfaceGone("usb0", 10*time.Second)
	fn, err := m.mkFunc("rndis.0")
	if err != nil {
		return err
	}
	for i := 0; i < 20; i++ {
		if err := writeAttr(fn+"/ifname", "usb0"); err == nil {
			break
		} else if i == 19 {
			// 部分内核在函数已分配默认名时对 ifname 返回 EINVAL；
			// 这里不阻断绑定，内核会用 usb0/其它默认名创建接口。
			break
		}
		m.waitIfaceGone("usb0", time.Second)
		time.Sleep(300 * time.Millisecond)
	}
	_ = writeAttr(fn+"/qmult", "5")
	// 本机内核 rndis 默认描述符是 02/06/00（CDC ECM），Windows 只认 E0/01/03。
	_ = writeAttr(fn+"/class", "e0")
	_ = writeAttr(fn+"/subclass", "01")
	_ = writeAttr(fn+"/protocol", "03")
	if err := link(fn, "rndis.0"); err != nil {
		return err
	}
	// Windows 复合设备 OS 描述符（失败不影响 Linux/macOS）
	osd := filepath.Join(root, "os_desc")
	_ = os.MkdirAll(osd, 0o755)
	_ = writeAttr(osd+"/use", "1")
	_ = writeAttr(osd+"/b_vendor_code", "0xcd")
	_ = writeAttr(osd+"/qw_sign", "MSFT100")
	_ = os.Symlink(filepath.Join(root, "configs/c.1"), osd+"/c.1")
	_ = writeAttr(fn+"/os_desc/interface.rndis/compatible_id", "RNDIS")
	_ = writeAttr(fn+"/os_desc/interface.rndis/sub_compatible_id", "5162001")
	return nil
}

func (m *Manager) addMSD() error {
	if err := os.MkdirAll(imagesDir, 0o755); err != nil {
		return err
	}
	if err := storage.EnsureMSDImage(m.Image, storage.LoadMSD().SizeMB); err != nil {
		return fmt.Errorf("ensure image: %w", err)
	}
	fn := filepath.Join(root, "functions", "mass_storage.0")
	// 复用/重建前先 detach，否则 ro/removable 写入会 EBUSY
	clearMassStorage(fn)
	if err := os.MkdirAll(fn, 0o755); err != nil {
		return err
	}
	attrs := map[string]string{
		"lun.0/removable":      "1",
		"lun.0/ro":             "0",
		"lun.0/cdrom":          "0",
		"lun.0/nofua":          "0",
		"lun.0/inquiry_string": "UFIWeb UDISK",
	}
	for k, v := range attrs {
		if err := writeAttr(filepath.Join(fn, k), v); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	if err := writeAttr(filepath.Join(fn, "lun.0/file"), m.Image); err != nil {
		return fmt.Errorf("attach image: %w", err)
	}
	return link(fn, "mass_storage.0")
}

func clearMassStorage(fn string) {
	// 先卸下镜像，再删 lun.0；失败也继续，交给后续 rmdir 重试
	_ = writeAttr(filepath.Join(fn, "lun.0/file"), "")
	time.Sleep(50 * time.Millisecond)
	_ = os.Remove(filepath.Join(fn, "lun.0"))
}

func (m *Manager) addHID(noOut bool) error {
	fn, err := m.mkFunc("hid.usb0")
	if err != nil {
		return err
	}
	desc, err := hex.DecodeString(strings.ReplaceAll(hidHex, " ", ""))
	if err != nil {
		return err
	}
	attrs := map[string]string{"subclass": "0", "protocol": "0", "report_length": "64"}
	if noOut {
		attrs["no_out_endpoint"] = "1"
	} else {
		attrs["no_out_endpoint"] = "0"
	}
	for k, v := range attrs {
		if err := writeAttr(filepath.Join(fn, k), v); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	if err := os.WriteFile(filepath.Join(fn, "report_desc"), desc, 0o644); err != nil {
		return err
	}
	return link(fn, "hid.usb0")
}

func (m *Manager) addFFS() error {
	fn, err := m.mkFunc("ffs.adb")
	if err != nil {
		return err
	}
	if err := link(fn, "ffs.adb"); err != nil {
		return err
	}
	return m.startADB()
}

func (m *Manager) mkFunc(name string) (string, error) {
	fn := filepath.Join(root, "functions", name)
	if err := os.MkdirAll(fn, 0o755); err != nil {
		return "", err
	}
	return fn, nil
}

func link(fn, name string) error {
	l := filepath.Join(root, "configs/c.1", name)
	_ = os.Remove(l)
	return os.Symlink(fn, l)
}

func (m *Manager) bind() error {
	// 给主机足够时间感知断开，避免 Windows 端口去抖导致不重枚举
	m.step("delay before bind")
	time.Sleep(2 * time.Second)
	if err := writeAttr(filepath.Join(root, "UDC"), m.UDC); err != nil {
		return err
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(filepath.Join(root, "UDC"))
		if err == nil && strings.TrimSpace(string(b)) == m.UDC {
			time.Sleep(300 * time.Millisecond)
			st, _ := os.ReadFile("/sys/class/udc/" + m.UDC + "/state")
			m.step("udc state=%s", strings.TrimSpace(string(st)))
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("UDC did not stay bound")
}

func (m *Manager) unbind() {
	if _, err := os.Stat(filepath.Join(root, "UDC")); err == nil {
		for i := 0; i < 5; i++ {
			_ = writeAttr(filepath.Join(root, "UDC"), "")
			b, err := os.ReadFile(filepath.Join(root, "UDC"))
			if err == nil && strings.TrimSpace(string(b)) == "" {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	m.step("warn: UDC still bound after unbind")
}

func (m *Manager) clean() {
	// 配置：先删函数链接，再删 strings/0x409，最后删 config 目录（否则 rmdir 会 EBUSY）
	configs, _ := os.ReadDir(filepath.Join(root, "configs"))
	for _, c := range configs {
		dir := filepath.Join(root, "configs", c.Name())
		if ents, err := os.ReadDir(dir); err == nil {
			for _, e := range ents {
				if e.Type()&os.ModeSymlink != 0 {
					_ = os.Remove(filepath.Join(dir, e.Name()))
				}
			}
		}
		removeConfigDir(dir)
	}
	// os_desc 链接
	if ents, err := os.ReadDir(filepath.Join(root, "os_desc")); err == nil {
		for _, e := range ents {
			if e.Type()&os.ModeSymlink != 0 {
				_ = os.Remove(filepath.Join(root, "os_desc", e.Name()))
			}
		}
	}
	// 函数
	if ents, err := os.ReadDir(filepath.Join(root, "functions")); err == nil {
		for _, e := range ents {
			removeFunction(filepath.Join(root, "functions", e.Name()))
		}
	}
}

func removeConfigDir(dir string) {
	for i := 0; i < 3; i++ {
		_ = os.Remove(filepath.Join(dir, "strings", "0x409"))
		_ = os.Remove(filepath.Join(dir, "strings"))
		if err := os.Remove(dir); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func removeFunction(p string) {
	if strings.Contains(filepath.Base(p), "mass_storage") {
		clearMassStorage(p)
	}
	for i := 0; i < 3; i++ {
		if err := os.Remove(p); err == nil {
			return
		}
		if ents, err := os.ReadDir(p); err == nil {
			for _, e := range ents {
				if e.IsDir() {
					_ = os.Remove(filepath.Join(p, e.Name()))
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (m *Manager) stopADB() {
	m.step("stop adbd")
	_, _ = runCmd(3*time.Second, "/usr/bin/pkill", "-x", "adbd")
	for i := 0; i < 10; i++ {
		if !processAlive("adbd") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if processAlive("adbd") {
		_, _ = runCmd(3*time.Second, "/usr/bin/pkill", "-9", "-x", "adbd")
	}
	m.step("umount ffs")
	for i := 0; i < 10; i++ {
		if !mounted(ffsMount) {
			break
		}
		_, _ = runCmd(3*time.Second, "/usr/bin/umount", "-l", ffsMount)
		time.Sleep(100 * time.Millisecond)
	}
}

func (m *Manager) startADB() error {
	if err := os.MkdirAll(ffsMount, 0o755); err != nil {
		return err
	}
	m.step("mount functionfs")
	var lastErr error
	for i := 0; i < 3; i++ {
		if mounted(ffsMount) {
			lastErr = nil
			break
		}
		out, err := runCmd(5*time.Second, "/usr/bin/mount", "-t", "functionfs", "adb", ffsMount)
		if err == nil {
			lastErr = nil
			break
		}
		lastErr = fmt.Errorf("mount functionfs: %s: %w", out, err)
		time.Sleep(200 * time.Millisecond)
	}
	if lastErr != nil {
		return lastErr
	}
	m.step("start adbd")
	for i := 0; i < 3; i++ {
		cmd := exec.Command("/usr/bin/setsid", "/usr/bin/adbd", "-D")
		cmd.Stdout = nil
		cmd.Stderr = nil
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start adbd: %w", err)
		}
		time.Sleep(250 * time.Millisecond)
		if processAlive("adbd") {
			return nil
		}
	}
	return errors.New("adbd did not stay running")
}

func processAlive(name string) bool {
	_, err := runCmd(2*time.Second, "/usr/bin/pgrep", "-x", name)
	return err == nil
}

func runCmd(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func mounted(path string) bool {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[1] == path {
			return true
		}
	}
	return false
}

func writeAttr(path, value string) error {
	return os.WriteFile(path, []byte(value+"\n"), 0o644)
}

func writePending(p pending) {
	_ = os.MkdirAll(runDir, 0o755)
	b, _ := json.Marshal(p)
	_ = os.WriteFile(filepath.Join(runDir, "pending.json"), b, 0o644)
}

func writeState(preset, udc string) {
	_ = os.MkdirAll(stateDir, 0o755)
	b, _ := json.Marshal(state{Preset: preset, UDC: udc, Updated: time.Now().Unix()})
	_ = os.WriteFile(filepath.Join(stateDir, "gadget.json"), b, 0o644)
}

func currentPreset() string {
	b, err := os.ReadFile(filepath.Join(stateDir, "gadget.json"))
	if err != nil {
		return ""
	}
	var s state
	if json.Unmarshal(b, &s) != nil {
		return ""
	}
	return s.Preset
}
