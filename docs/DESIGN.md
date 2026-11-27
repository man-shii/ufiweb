# UFIWeb 设计文档 v1.0

> 目标设备：UFI003（Qualcomm MSM8916 / Snapdragon 410）+ OpenStick（Debian 11 aarch64，`handsomekernel 5.15`）
> 交付形态：**一个 Go 静态二进制 + 内嵌 Web SPA**，systemd 开机自启，经 `adb forward` 或 Wi-Fi 访问。
> 本文所有「实测」均来自本机 `adb` 探针（见 §1），不是纸面推演。

---

## 0. 摘要

| 维度 | 决策 |
| --- | --- |
| 后端 | Go 1.22+，`CGO_ENABLED=0` 交叉编译 `linux/arm64`，单文件约 12–18MB |
| 前端 | SolidJS + Tailwind CSS 4（Kobalte 无样式组件）+ CodeMirror 6/xterm.js，构建产物 `go:embed` 进二进制 |
| USB | 直接读写 `/sys/kernel/config/usb_gadget/g1`（configfs），自研 `gadget` 包；不依赖 `gc`/`mobian-usb-gadget` |
| 管理通道 | ① **无 Wi-Fi 配置时开机自动 AP**（手机直连配置）② `adb forward`（USB 配置）③ Wi-Fi STA（日常）④ 可选 RNDIS |
| 4G | ModemManager D-Bus（`qcom-soc` 插件，QMI）+ NetworkManager `gsm` 连接 |
| Wi-Fi | NetworkManager（STA）+ hostapd（AP），`wcn36xx` |
| 代理 | mihomo（Clash.Meta）TUN/redirect + external-controller API，内嵌 zashboard |
| 路由 | iptables（已装）优先，nftables 可选；dnsmasq 管 DHCP/DNS |
| DuckyScript | 自研 DS3.0 解释器（AST 解释执行），官方语法 100% 覆盖，设备命令映射到真实硬件 |
| 终端 | Web Shell（xterm.js + PTY over WebSocket）+ 内核日志 + 串口 + 可选 SSH + `ufiweb` CLI；详见 [TERMINAL.md](TERMINAL.md) |
| 可靠性 | 切换前写 pending + 独立 systemd timer 45s 超时回滚 + 物理 Restart 键长按回滚 + UART 兜底 |

**一句话**：把「单 USB 口」拆成**管理面**与**目标面**两个平面，用 Wi-Fi 保住管理面，用 configfs 原子切换目标面，所有危险动作都可回滚。

---

## 1. 实测基线（设备画像）

| 项目 | 实测结果 | 对设计的硬影响 |
| --- | --- | --- |
| SoC | MSM8916，4×A53，最高 998MHz | 够跑 Go + mihomo，但别想 Docker/Java |
| 内存 | 总 382MB，可用约 350MB，zram swap 191MB | 常驻总内存预算 ≤220MB；禁止 Python/Node 跑在设备上 |
| 存储 | eMMC 3.7GB，根分区 3.37GB，已用 626MB，**剩 2.4GB**，`mmc0` 是唯一控制器（**无 SD 槽**） | U 盘镜像必须放根分区，默认 512MB，上限建议 1.5GB |
| 系统 | Debian 11 bullseye，mobian 源，systemd 247 | systemd 单元 + apt 可用（需外网） |
| 内核 | `5.15.0-handsomekernel+`（Android BSP 派生） | 已有 `ci_hdrc`、`configfs`、`f_hid/f_mass_storage`、TUN |
| UDC | `ci_hdrc.0`，`current_speed=high-speed` | 480Mbps，MSD 预计 15–30MB/s |
| 现有 gadget | `g1`：`ffs.adb` + `rndis.rndis.1`，VID:PID `18d1:d001`，已绑定 | 我们接管 `g1`；切换必须重启 `adbd` |
| USB 功能 | `F_FS/F_MASS_STORAGE/F_HID/F_RNDIS/F_ECM/F_NCM/F_ACM` 全部 `=y` | 无需装模块，直接 configfs |
| 网络 | `usb0=192.168.68.1/16`（NM shared + dnsmasq，DHCP 68.10–254），`wlan0` down，`wwan0..7` | 管理网已通；建议改 `/24`（可配置） |
| Wi-Fi | `wcn36xx`（WCN3620）固件已加载，2.4GHz；`wpa_supplicant 2.9`；**无 hostapd/iw** | AP 模式需随包带 hostapd；先验证 wcn36xx AP |
| 4G | M8936，固件 `MPSS.DPM.2.0.2`，MM 1.18.4 识别为 `qcom-soc`，端口 `wwan0qmi0(qmi)+wwan0at0(at)`，LTE **B1/3/5/8**，当前 `sim-missing` | 国内优先联通/电信；移动 B39/40/41 缺失 |
| 工具 | 有 `nmcli/mmcli/iptables/dnsmasq/ifconfig/losetup/mkfs.ext4`；**无 iproute2/mkfs.vfat/hostapd/iw/python/node/go/curl/wget/jq** | `ip` 要装；FAT32 格式化需随包带 `mkfs.vfat` |
| 代理基础 | `/dev/net/tun` 存在，`ip_forward=1`，iptables NAT 可用 | mihomo TUN 可直接用 |
| 人机 | `red:os`、`green:internet`、`blue:wifi` LED（trigger 含 `usb-gadget`）；`Restart` 物理键（KEY_RESTART，`/dev/input/event0`） | DS3.0 的 `LED_*`/`BUTTON_*` 有真实落点；长按 = 恢复出厂/回滚 |
| 时间 | 无 RTC 电池，当前时间停在 2021-07-13 | 联网前 TLS 会失败；UI 用 HTTP，联网后 NTP 校时 |
| 端口 | 22 未监听，8080 空闲 | Web 用 8080，避免与 PC 侧工具冲突 |

### 1.1 由实测导出的 7 条硬约束

1. **单 USB 口不可能同时服务「目标主机」和「操作者」** → 管理面必须能走 Wi-Fi。
2. **端点数量有限**（当前 `adb+rndis` 已占约 5 个）→ 不能做「ADB+MSD+HID+RNDIS 全家桶」，必须预设 + 自动降级。
3. **设备上没有运行时** → 后端只能交叉编译静态二进制。
4. **切换 USB 组合会重启 `adbd`，而触发切换的 shell 正跑在 `adb` 上** → 切换必须由独立的 systemd 服务/`systemd-run` 执行。
5. **382MB 内存** → 代理只能选 mihomo/sing-box 这类单进程，且规则集要裁剪。
6. **无 RTC** → 首启 HTTPS/订阅更新会因证书时间失败，必须延时重试 + 时间告警。
7. **无 SD 槽、剩 2.4GB** → 镜像要做配额、稀疏文件与剩余空间保护。

---

## 2. 目标、非目标与验收标准

### 2.1 目标

| 编号 | 能力 | 说明 |
| --- | --- | --- |
| G1 | U 盘模拟 | 镜像创建/上传/挂载管理/只读/光盘(ISO)/可弹出；Web 内管理文件 |
| G2 | 键鼠模拟 | HID 键盘 + 相对鼠标 + 多媒体键；DuckyScript 3.0 编辑器、校验、运行、急停 |
| G3 | Wi-Fi 配置 | 扫描/连接/静态 IP/忘记；AP 热点（SSID/密码/信道）；客户端列表；**无配置时开机自动开热点兜底** |
| G4 | 4G 配置 | SIM/注册/信号/APN 多配置/网络模式/漫游/流量统计/重连 |
| G5 | 代理 | 订阅、节点、规则、TUN/透明代理、DNS、延迟测试 |
| G6 | 路由 | 出口选择、NAT 共享、端口转发、DNS/DHCP、网络诊断 |
| G7 | 系统 | 状态、LED、日志、重启、恢复出厂、升级与回滚 |
| G8 | 开机自启 | 断电重启后 60s 内管理面可达（USB adb 或兜底热点） |
| G9 | 终端管理 | 网页内 root shell；内核日志；串口控制台；可选 SSH（仅公钥） |

### 2.2 非目标（明确不做）

- 不做短信/通话/VoLTE（M8936 的 QMI 语音在 mainline 上不成熟）。
- 不做 Docker、不做 OpenWrt/LuCI（内核是 Android BSP 派生，LuCI 依赖 ubus，移植成本高于收益）。
- 不内置任何攻击载荷库；不提供「一键打靶」。
- 不做多用户/多租户；单管理员。

### 2.3 验收标准（可测量）

| 指标 | 目标 |
| --- | --- |
| 冷启动到 UI 可访问 | ≤60s（不含 4G 注册）；无 Wi-Fi 配置时热点 ≤60s 可连 |
| 热点兜底 | 无已保存 STA 或连接失败 → 自动 AP；配置 STA 成功后 10s 内关闭热点（可配「保持热点」） |
| USB 组合切换成功率 | ≥99%，失败 100% 自动回滚到上一预设 |
| 回滚时延 | ≤45s（timer 兜底） |
| DS3.0 官方语法解析 | 100%（语料：官方 payload 库全量解析） |
| U 盘顺序读写 | ≥10MB/s（USB2.0 HS 实测目标 15MB/s+） |
| HID 击键 | 1000 键无丢键（默认 8ms/键，可调） |
| 终端 | 打开 ≤2s；resize 生效；关闭后无残留 `bash`；第 3 个会话被拒绝 |
| Wi-Fi/4G 切换 | ≤15s |
| 常驻内存（全部服务） | ≤220MB |
| UI 首屏（局域网） | ≤1.5s |

---

## 3. 系统架构

```mermaid
flowchart LR
  subgraph HOST["目标主机（被插的电脑）"]
    H1["Windows / macOS / Linux"]
  end

  subgraph DEV["UFI003 · OpenStick Debian 11"]
    UDC["ci_hdrc.0 (UDC)"]
    CFG["configfs g1<br/>ffs/mass_storage/hid/rndis"]
    ADBD["adbd (ffs)"]
    MSD["LUN 镜像"]
    HIDG["/dev/hidg0"]
    CORE["ufiweb (Go, root)"]
    WEB["SPA (embed)"]
    NM["NetworkManager"]
    MM["ModemManager"]
    MH["mihomo"]
    FW["iptables + dnsmasq"]
    LED["LED / Restart 键"]
  end

  HOST ---|"USB 复合设备"| UDC
  UDC --> CFG
  CFG --> ADBD
  CFG --> MSD
  CFG --> HIDG
  CORE --> CFG
  CORE --> ADBD
  CORE --> HIDG
  CORE --> MSD
  CORE --> NM
  CORE --> MM
  CORE --> MH
  CORE --> FW
  CORE --> LED
  WEB --- CORE
  NM ---|"wlan0 / wwan0"| INT["Wi-Fi / 4G"]
  MH --> INT
  FW --> INT
```

### 3.1 进程与职责

| 进程 | 运行方式 | 职责 | 内存预算 |
| --- | --- | --- | --- |
| `ufiweb` | systemd，root，`Restart=always` | HTTP/WS、USB 组合、DS 解释器、网络编排 | 15MB |
| `adbd` | 由 gadget 脚本拉起 | ADB 通道（仅配置阶段） | 3MB |
| `NetworkManager` | 系统 | 链路管理（Wi-Fi STA、4G、usb0） | 30MB |
| `ModemManager` | 系统 | 4G 模组状态/APN/信号 | 25MB |
| `dnsmasq` | 系统 + ufiweb 实例 | DHCP/DNS（usb0、AP） | 4MB |
| `mihomo` | systemd（可选） | 代理、TUN、分流 | 40–60MB |
| `hostapd` | systemd（AP 时） | 2.4GHz 热点 | 6MB |
| `systemd-journald` | 系统 | 日志 | 12MB |

终端不额外起进程：Web Shell 的 PTY 子进程、`journalctl -kf`、串口 fd 都由 `ufiweb` 托管，每会话约 2MB（最多 2 个），详见 [TERMINAL.md](TERMINAL.md)。

### 3.2 端口与路径

| 用途 | 地址 |
| --- | --- |
| Web UI/API | `0.0.0.0:8080`（防火墙只放行 `wlan0/usb0/lo`） |
| 门户引导 | `0.0.0.0:80`（仅 AP 模式，302 到 `:8080`） |
| mihomo API | `127.0.0.1:9090`（仅本机，后端反代） |
| mihomo 混合代理 | `0.0.0.0:7890`（可选） |
| ADB 通道 | `adb forward tcp:8080 tcp:8080` |
| 配置 | `/etc/ufiweb/config.json` |
| 数据 | `/var/lib/ufiweb/{images,payloads,loot,proxy,state}` |
| 运行时 | `/run/ufiweb/{pending.json,hb,msd.lock}` |
| 控制面 socket | `/run/ufiweb/control.sock`（0600，`ufiweb` CLI） |
| 程序 | `/usr/local/bin/ufiweb`、`/usr/local/lib/ufiweb/` |

---

## 4. USB 设备层（核心）

### 4.1 双平面模型

一个 USB 口只能插一台主机，因此把功能分成两个平面：

| 平面 | 面向 | 功能 | 使用场景 |
| --- | --- | --- | --- |
| **管理面** | 操作者的电脑 | `ffs.adb`（+ 可选 `rndis`） | 首次配置、调试、刷机 |
| **目标面** | 被测试/被控的电脑 | `mass_storage` + `hid` | 插到目标机上执行 U 盘/键鼠 |

- 配置阶段（插自己电脑）：`管理面 + 目标面` 可同时存在（P3），方便边测边调。
- 作战阶段（插目标机）：**只保留目标面**（P4/P5），管理改走 Wi-Fi AP/STA。
- Web UI 上永远显示「当前组合」与「目标机将看到什么」，避免误判。

### 4.2 configfs 树（g1）

```
/sys/kernel/config/usb_gadget/g1
├── idVendor 0x1d6b            # 可按预设/ATTACKMODE 改
├── idProduct 0x0104
├── bcdUSB 0x0200
├── bcdDevice 0x0100
├── bDeviceClass 0x00          # 复合设备
├── strings/0x409/{manufacturer,product,serialnumber}
├── configs/c.1/
│   ├── MaxPower 250           # 500mA（见 §4.8 电源）
│   ├── bmAttributes 0x80
│   └── <symlink> → functions/*
├── functions/
│   ├── ffs.adb                # ADB
│   ├── mass_storage.0/lun.0/  # U 盘
│   └── hid.usb0               # 键盘+鼠标+多媒体
├── os_desc/                   # 仅 RNDIS/WinUSB 时需要
└── UDC                        # 写入 ci_hdrc.0 即绑定
```

### 4.3 三类功能的实现要点

#### 4.3.1 ADB（`ffs.adb`）

- 挂载 `functionfs` 到 `/dev/usb-ffs/adb`，再 `adbd -D`，最后写 `UDC`。
- **每次切换组合都要**：`kill adbd` → `umount /dev/usb-ffs/adb` → 增删 function → 重新 mount → 重新 `adbd -D`。
- 切换动作必须由 `ufiweb` 守护进程或 `systemd-run` 执行；**绝不能直接在 `adb shell` 的进程树里 kill adbd**（会把自己杀掉）。
- 主机侧 `adb forward` 在重枚举后可能失效：提供 `tools/adb-connect.ps1`，自动等待设备并重建 forward。

#### 4.3.2 U 盘（`mass_storage.0`）

- LUN 后端用**普通文件**（内核 5.15 支持 `lun.0/file` 指向 regular file；**本机已实测通过**），文件放 `/var/lib/ufiweb/images/`。
- 关键属性：
  - `removable=1`（Windows 显示为可移动磁盘）
  - `ro`：只读开关
  - `cdrom=1`：把 ISO 当光驱（配合 `ro=1`）
  - `nofua`：默认 0；高吞吐时可开 1（掉电风险换性能，UI 里标注）
- **互斥状态机**：`exported → 挂载给本机管理文件` 不可同时进行。导出前必须 `umount` + `losetup -d`；否则内核和本机文件系统会打架。
- 镜像生命周期：
  1. 创建：`truncate -s <size>` + `mkfs.vfat -F 32`（随包带 `dosfstools`，见 §11.2）。
  2. 本机管理：`losetup -fP --show img` + `mount -t vfat -o utf8,uid=0,gid=0`，Web 文件管理器读写。
  3. 导出：卸载 → 写 `lun.0/file` → 通知主机「已插入」。
  4. 回收：清空 `lun.0/file` → 重新挂载管理。
- 空间保护：镜像大小 ≤ 剩余空间 − 512MB；创建前 `statvfs` 检查；默认 512MB。
- ISO：仅支持上传（不在设备上打包 ISO，避免引入 xorriso）。

#### 4.3.3 HID（`hid.usb0`）

- **单接口 + 多 Report ID**，省端点：
  - Report ID 1：键盘（8 字节：修饰键、保留、6 键码）→ 写入 `[1, mod, 0, k1..k6]`（9 字节）
  - Report ID 2：相对鼠标（5 字节：按键、dx、dy、滚轮、平移）→ `[2, btn, dx, dy, wheel, pan]`
  - Report ID 3：多媒体键（2 字节 usage）→ `[3, lo, hi]`
  - 输出报告：主机下发的 LED 状态（Caps/Num/Scroll），从 `/dev/hidg0` 读取
- 属性：`subclass=0`、`protocol=0`（复合设备不能用 boot 协议）、`report_length=64`。
- 端点取舍：`no_out_endpoint=1` 只占 1 个端点（省 1 个；**实测该内核 f_hid 提供此属性**），但无法读主机 LED 状态，`WAIT_FOR_*`/`SAVE_HOST_KEYBOARD_LOCK_STATE` 退化为超时；P3/P7 默认省，P2/P4/P5 默认开。
- 报告描述符见 [usb-compose.sh](../deploy/scripts/usb-compose.sh)，需用 `hid-gadget-test`/`usbhid-dump` 在 Win/mac/Linux 三端验证。
- 发送节流：默认每键 8ms（可配 2–50ms），`DEFAULT_DELAY` 控制命令间间隔；急停时立即写全 0 报告释放所有键。
- 主机兼容性风险：个别 BIOS/老系统只认 boot keyboard（`protocol=1`）。提供「兼容模式」预设：单独一个纯键盘 function。

### 4.4 组合预设与端点预算

端点按 `ci_hdrc`（实测当前 5 个已够用，上限待枚举测试）估算：

| 预设 | 面向 | functions | 估算 EP | 用途 |
| --- | --- | --- | --- | --- |
| **P0** 管理 | 操作者 | `ffs.adb + rndis` | 5 | **出厂默认**；adb + 192.168.68.1 |
| **P1** U 盘 | 操作者 | `ffs.adb + mass_storage` | 4 | 调试 U 盘 |
| **P2** 键鼠 | 操作者 | `ffs.adb + hid` | 4（省 OUT 3） | 调试 DuckyScript |
| **P3** 开发一体 | 操作者 | `ffs.adb + mass_storage + hid` | 6 / 5（省 OUT） | 边看日志边打键 |
| **P4** 作战 | 目标机 | `mass_storage + hid` | 4 / 3 | **推荐作战组合**，无 ADB 痕迹 |
| **P5** 纯注入 | 目标机 | `hid` | 2 / 1 | 只按键，不挂盘 |
| **P6** 纯 U 盘 | 目标机 | `mass_storage` | 2 | 只当 U 盘 |
| **P7** 网络共享 | 目标机 | `rndis + mass_storage + hid` | 7 / 6 | 目标机无 adb 时用网口管理（少见） |
| **P8** 断开 | — | 无 | 0 | `ATTACKMODE OFF` |

每个 HID 功能默认占 2 个端点（IN + OUT）；`no_out_endpoint=1` 可省 1 个（代价：读不到主机 LED，DS3 的 `WAIT_FOR_*` 退化为超时）。P3 默认省 OUT 正好 5 个端点，若实测控制器端点充裕可打开以支持锁键反馈。

**自动降级策略**（避免切完变砖）：

1. 绑定后 500ms 内检查 `UDC` 目录下 `state=configured` 且各 function 目录存在。
2. 若 `dmesg`/写 `UDC` 返回 `ENODEV`/`-ENOMEM`（端点不足），按 `P3 → P2/P1` 逐级降级并提示。
3. 任何一步失败 → 立即回滚上一预设（见 §4.5）。

### 4.5 切换状态机与回滚（关键可靠性设计）

> **实测修正（2026-11-26）**：本机 `ci_hdrc.0` 一旦解绑 UDC，再次写入 UDC 后 `state` 始终是 `not attached`，`soft_connect disconnect/connect` 也无法恢复；只有重启后的**首次绑定**能枚举。因此实现改为：
> 1. `POST /api/gadget/apply` / `ufiweb gadget set <p>` 只写 `/etc/ufiweb/gadget.preset` 并重启；
> 2. 开机 `ufiweb-gadget.service` 调 `ufiweb gadget boot` 做首次绑定；mobian 服务通过 drop-in `ConditionPathExists=!` 让位；
> 3. 绑定失败或 180s 内无管理端请求 → 删除预设并重启，回退 mobian P0。
> 运行时 `ufiweb gadget apply` 仅保留为调试用途，产品流程不使用。

```
空闲 ──选预设──> 校验(端点/文件/锁) ──> 写 pending.json(prev,next,deadline)
   │                                            │
   │                                   systemd-run 执行 usb-compose.sh
   │                                            │
   │                          unbind UDC → 拆/建 function → bind → 重启 adbd
   │                                            │
   │                              校验 500ms ──失败──> 立即回滚 prev(≤3 次)
   │                                            │成功
   └──────────── 清 pending，状态入库，WS 广播 <────┘
```

三道防线：

1. **进程内**：`ufiweb` 捕获失败立即回滚，并向前端返回错误。
2. **进程外**：`ufiweb-failsafe.timer` 每 5s 检查 `pending.json`；超过 45s 未清除，直接 `usb-compose.sh apply <prev>` 并重启 adbd。**即使 Go 进程崩了也能回滚。**
3. **物理**：长按 `Restart` 键 ≥5s → 强制 P0（adb+rndis）并重启 `ufiweb`；≥10s → 恢复出厂。串口 `ttyMSM0`（115200，测试点）是最终兜底。

另外：`ufiweb.service` 用 `Restart=always` + `StartLimitBurst`；启动失败 3 次自动切 P0。主程序与 failsafe 通过 `/run/ufiweb/compose.lock` 串行化，避免并发切换。

### 4.6 主机兼容性矩阵

| 主机 | MSD | HID | ADB | RNDIS | 备注 |
| --- | --- | --- | --- | --- | --- |
| Windows 10 | ✅ | ✅ | 需 WinUSB 驱动 | ✅ | 操作者电脑已装 adb 驱动 |
| Windows 11 ≤23H2 | ✅ | ✅ | 同上 | ✅ | |
| Windows 11 24H2+ | ✅ | ✅ | 同上 | ⚠️ RNDIS 已移除 | **管理不要依赖 RNDIS**，用 adb/Wi-Fi；可用 NCM 预设 |
| macOS | ✅ | ✅ | 需 platform-tools | ✅(ECM/NCM) | 复合设备正常 |
| Linux | ✅ | ✅ | ✅ | ✅ | |
| BIOS/UEFI | ⚠️ | ⚠️ 仅 boot 协议 | ❌ | ❌ | 提供纯键盘预设 |

### 4.7 DuckyScript `ATTACKMODE` → 组合预设

| DS3.0 | 目标面组合 | 说明 |
| --- | --- | --- |
| `ATTACKMODE HID` | P5（hid） | 纯键盘/鼠标 |
| `ATTACKMODE STORAGE` | P6（msd） | 纯 U 盘 |
| `ATTACKMODE HID STORAGE` | P4（msd+hid） | 默认作战组合 |
| `ATTACKMODE OFF` | P8 | 从目标机「拔掉」 |
| `VID_/PID_/MAN_/PROD_/SERIAL_` | 改 `g1` 字符串/ID | 支持 `*_RANDOM` |
| `SAVE_ATTACKMODE` / `RESTORE_ATTACKMODE` | 保存/恢复上述快照 | 存 `/var/lib/ufiweb/state/attackmode.json` |

> 设计原则：`ATTACKMODE` **只描述目标机看到的东西**，不自动附带 ADB。需要 ADB 的调试场景用 P1/P2/P3，不写进 payload。

### 4.8 电源与散热

- `MaxPower=250`（500mA）。4G 发射瞬间 + Wi-Fi + eMMC 可能超 500mA：出现「枚举后掉线/重启」时优先换**带供电的 USB Hub 或 Y 型线**。
- 温度：`/sys/class/thermal/thermal_zone0/temp` 进 Dashboard；>75°C 提示降速（关 4G 或降 Wi-Fi 功率）。

---

## 5. DuckyScript 3.0 引擎（摘要）

完整命令矩阵见 [DUCKYSCRIPT-3.0.md](DUCKYSCRIPT-3.0.md)。

### 5.1 架构

```
源码 → 预处理(DEFINE #X 文本替换) → 词法 → 递归下降/Pratt 语法 → AST
     → 解释器(带执行上下文) → HID 报告队列 → /dev/hidg0
                              ↘ 变量/函数/随机/抖动
                              ↘ ATTACKMODE → gadget 切换
                              ↘ LED/BUTTON → sysfs/evdev
```

- 变量：`uint16`（0–65535），运算结果按 16 位截断；`TRUE/FALSE` 映射 1/0。
- 值类型：整数、布尔、字符串（`STRING` 目标文本，支持 `#DEFINE` 与 `$VAR` 插值）。
- 执行模型：单线程解释器 + 独立 HID 写协程；每条语句检查 `stop`/`pause` 标志与按钮事件。
- 时间：`DELAY` 最小 20ms（与官方一致）；`DEFAULT_DELAY`/`REPEAT` 兼容 1.0。
- 随机：`RANDOM_*` 命令、`$_RANDOM_*` 内部变量、`*_RANDOM` 的 VID/PID/字符串。
- 抖动：`$_JITTER_ENABLED`/`$_JITTER_MAX`，在每次按键前后加 0–N ms。
- 安全：`STOP_PAYLOAD`、`RESET`、UI 急停、拔盘/停止时强制释放所有键。

### 5.2 设备相关命令的真实映射

| 命令 | 映射到 |
| --- | --- |
| `ATTACKMODE` | USB 组合预设（§4.7） |
| `LED_R` / `LED_G` / `LED_OFF` | `red:os` / `green:internet` / 全灭 |
| `WAIT_FOR_BUTTON_PRESS` / `BUTTON_DEF` | `/dev/input/event0`（KEY_RESTART）+ Web「虚拟按键」 |
| `WAIT_FOR_CAPS_*` / `SAVE_HOST_KEYBOARD_LOCK_STATE` | HID OUT 报告（`/dev/hidg0` 读） |
| `HIDE_PAYLOAD` / `RESTORE_PAYLOAD` | payload 本就不在共享镜像内 → 语义等价，返回成功 |
| `EXFIL` / `$_EXFIL_MODE_ENABLED` / `loot.bin` | HID OUT 翻转解析 → `/var/lib/ufiweb/loot/loot.bin` |
| `$_CURRENT_ATTACKMODE` | 0/1/2/3（OFF/HID/STORAGE/HID+STORAGE） |
| `EXTENSION` / `OS_DETECT` | 编辑器片段（不参与运行）；OS 探测可选实现 |

### 5.3 编辑器

- CodeMirror 6 自定义 StreamLanguage：关键字、按键名、`$变量`、`#常量`、字符串、注释高亮。
- 后端权威校验：`POST /api/ducky/validate`（防抖 300ms），返回行/列错误、未定义变量/函数、无限循环警告。
- 补全：命令、按键别名、已定义变量/函数、常用片段（开 PowerShell、锁屏、下载执行等，**仅模板，不含成品攻击载荷**）。
- 干跑：`POST /api/ducky/dry-run` 返回展开后的按键序列与预计耗时（不含真实注入）。
- 运行：`POST /api/ducky/run`（body 或文件 id），WS 推送 `ducky.log` / `ducky.done`；任一时刻只允许一个运行。

### 5.4 超出 DS3.0 的鼠标扩展（明确标注）

DS3.0 官方语言没有鼠标命令；为满足「键鼠模拟」，增加扩展（编辑器里标 `ext`）：

| 命令 | 说明 |
| --- | --- |
| `MOUSE_MOVE dx dy` | 相对移动 |
| `MOUSE_CLICK [left\|right\|middle]` | 单击 |
| `MOUSE_DOWN/UP [button]` | 按下/释放 |
| `MOUSE_SCROLL n` | 滚轮（正上负下） |
| `MOUSE_ACCEL n` | 每步像素（默认 8） |

> 这些是 UFIWeb 扩展，不是 Hak5 语法；导入官方 payload 时不会出现，不影响兼容性。

---

## 6. 网络子系统

### 6.1 Wi-Fi

| 模式 | 实现 | 细节 |
| --- | --- | --- |
| STA | NetworkManager（`nmcli` 或 D-Bus） | 扫描 `device wifi list --rescan yes`；WPA2/WPA3 由 wpa_supplicant 支持；静态 IP 用 `ipv4.method manual` |
| AP | hostapd（随包）+ 自带 dnsmasq 实例 | `hw_mode=g`、`channel=6`、`wpa=2`、`wpa_key_mgmt=WPA-PSK`、`country_code=CN`；SSID 默认 `UFIWeb-<后4位>` |
| 并发 | wcn36xx 支持 2 个 vif（2 BSS） | AP+STA 并发为「尽力而为」，失败则 AP-only（4G 上行） |
| 客户端 | `dnsmasq.leases` + `iw`/`hostapd` 事件 | 显示主机名/IP/MAC/信号 |

要点：
- `wcn36xx` 的 AP 模式**必须实测**（WCN3620 固件、hostapd 版本、信道 1–13、国家码）。
- AP 网段默认 `192.168.4.1/24`，与 usb0 的 `192.168.68.0/24` 错开。
- AP 密码策略见 §6.1.1（首次启动随机生成，可在 Wi-Fi 页查看/扫码）。
- 关闭 Wi-Fi 省电：`iw dev wlan0 set power_save off`（`iw` 需随包）。

#### 6.1.1 无 Wi-Fi 配置时的 AP 兜底（开机热点）

**目标**：设备插在充电器或任意 USB 口上，只要没有可用的 Wi-Fi 配置，开机就能用手机连热点完成配置，不再依赖 USB/adb。

```
                 ┌──── 有已保存且 autoconnect 的 STA ────┐
boot → netboot ──┤                                        ├─ 连接成功 → 关热点（可配「保持热点」）
                 └──── 无 STA / 25s 内失败 ────────────────┘
                              → 启动 AP（192.168.4.1）
配置 STA 成功 → 停 AP → 交给 NM 管理 wlan0
STA 掉线 60s 且无 AP → 自动重启 AP（保住管理面）
```

**开机顺序**（独立于 `ufiweb`，即使 Go 崩溃热点也能起来）：

1. `ufiweb-netboot.service`（oneshot）：等 `wlan0`；若有 autoconnect 的 STA，最多等 25s；成功则写 `/run/ufiweb/net-mode=sta` 退出。
2. 否则 `systemctl start ufiweb-ap.service` → `ap-ctl.sh start`：
   - `nmcli device set wlan0 managed no`（避免 NM 抢接口）
   - `ifconfig wlan0 up` → hostapd（WPA2/CCMP，2.4GHz）
   - `ifconfig wlan0 192.168.4.1 netmask 255.255.255.0`
   - 独立 dnsmasq 实例（`bind-interfaces`，DHCP `192.168.4.10–100`）
   - 写 `/run/ufiweb/net-mode=ap`
3. hostapd 失败 → 回退 `nmcli connection add type wifi ... mode ap`（NM 自带 shared/DHCP；此时网段可能是 `10.42.0.1`，以 `nmcli` 实际地址为准）；再失败 → 红灯 + 日志，USB 管理仍在。
4. `ufiweb.service` 启动后读 `net-mode`，UI 显示「热点配置模式」+ SSID/密码/二维码。

**SSID / 密码策略**：

| 项 | 规则 |
| --- | --- |
| SSID | `UFIWeb-<wlan0 MAC 后 4 位>`（如 `UFIWeb-XXXX`），冲突加序号 |
| 默认密码 | 首次启动随机生成 12 位，写入 `/etc/ufiweb/ap.pass`；Wi-Fi 页展示二维码 |
| 首次登录 | 管理密码强制设置；AP 密码首次随机生成，UI 出二维码 `WIFI:T:WPA;S:...;P:...;;` |
| 查看密码 | USB/adb：`cat /etc/ufiweb/ap.pass`；或 UI 热点页 |
| 保持热点 | 默认「STA 成功即关」；可开「保持热点」（AP+STA 尽力并发） |

> 安全权衡：随机 AP 密码首次生成并写入 `/etc/ufiweb/ap.pass`，可在 Wi-Fi 页查看/扫码；AP 仅在无 STA 时启动。管理密码首次访问强制设置。

**门户引导（可选，M3）**：
- dnsmasq 把 `connectivitycheck.gstatic.com`、`captive.apple.com`、`www.msftconnecttest.com`、`detectportal.firefox.com` 解析到 `192.168.4.1`。
- Go 在 `:80` 返回 302 到 `http://192.168.4.1:8080/`，手机连上后自动弹出配置页（HTTPS 探测无法拦截，仍可手动打开）。

**回到 STA**：
- UI 保存 Wi-Fi → `ap-ctl.sh stop` → `nmcli device set wlan0 managed yes` → `nmcli connection up <ssid>` → 拿到 IP 后写 `net-mode=sta`；失败则重新起 AP 并提示。

### 6.2 4G

```
ModemManager (qcom-soc) ── D-Bus ──> ufiweb
   ├─ Modem: state, signal, operator, bands, modes
   ├─ Sim:   present, locked, PIN
   └─ Bearer/NetworkManager gsm 连接: APN/用户名/密码/鉴权/IP 类型
```

| 功能 | 做法 |
| --- | --- |
| APN 配置 | 结构化表单 → 生成 NM `gsm` 连接文件（`/etc/NetworkManager/system-connections/ufiweb-<name>.nmconnection`，0600）→ `nmcli connection reload/up` |
| 多 APN | 列表 + 设默认；切换 = 先 down 旧的再 up 新的 |
| SIM | `mmcli -m 0` 读状态；PIN 解锁用 `mmcli -i 0 --pin=...`；SIM 热插拔靠 MM 的 `Sim` 属性变化 |
| 信号 | `mmcli -m 0 --signal-get`（rssi/rsrp/rsrq/sinr）→ 1s 采样进环形缓冲，uPlot 画 5 分钟曲线 |
| 网络模式 | `mmcli --set-current-modes`（3G/4G 优先）；失败则只读展示 |
| 频段 | `mmcli --set-current-bands`；qcom-soc 插件可能不支持 → 标「尽力」 |
| 流量 | `/sys/class/net/wwan0/statistics/{rx,tx}_bytes` 累计 + 月结存盘 |
| 断线重连 | NM `autoconnect` + ufiweb 每 30s 探活（ping 网关/DNS），连续 3 次失败 → `nmcli connection up` |
| 兼容性 | 该模组 LTE **B1/3/5/8**：联通/电信 4G 友好；移动 B39/40/41 缺失，UI 明确提示 |

> `wwan0qmi0` 是 QMI 控制口，`wwan0at0` 是 AT 口；NM 的 `interface-name` 用 `wwan0qmi0`（与现有 `modem` 连接一致）。

### 6.3 代理（mihomo）

- 二进制：`/usr/local/lib/ufiweb/bin/mihomo`（arm64，随离线包）。
- 配置：`/etc/ufiweb/mihomo/config.yaml`，由结构化设置 + 用户 YAML 覆盖片段渲染。
- 校验：`mihomo -t -f config.yaml` 通过才切换；失败保留旧配置并回滚（软链 `config.yaml -> config.<ts>.yaml`）。
- 运行：`ufiweb-mihomo.service`（`Restart=always`，`MemoryMax=96M`）。
- API：`external-controller: 127.0.0.1:9090` + `secret`；前端经后端 `/api/proxy/*` 反代，不直接暴露 9090。
- 模式：
  - **TUN**（默认）：`tun.enable=true`、`stack=system`、`auto-route=true`、`dns-hijack=[any:53]`；无需 `ip` 命令（Go netlink）。
  - **Redirect**（TUN 不可用时）：`redir-port: 7892` + iptables `REDIRECT`（仅 TCP；UDP 走 TUN 或直接放行）。
- 订阅：后端拉取（带 UA、超时、大小限制 8MB），解析 `proxies/proxy-groups/rules`；每 6h 自动更新；失败保留旧订阅。
- DNS：mihomo `dns.listen=127.0.0.1:1053`，dnsmasq 对 AP 客户端下发 `127.0.0.1#1053`（或 `192.168.x.1`），避免环路。
- Dashboard：内嵌 **zashboard**（MIT）静态文件到 `/proxy/dashboard/`，接口经后端反代。
- 规则：结构化「直连/代理/拦截」+ 规则集 URL + 自定义 YAML；提供「规则测试」输入域名看命中。

### 6.4 路由 / NAT / DNS

| 功能 | 实现 |
| --- | --- |
| 出口选择 | NM 路由 metric：4G 100、Wi-Fi 600；UI 可「锁定某出口」= 调 metric + 策略路由 |
| 共享上网 | `iptables -t nat -A POSTROUTING -o <uplink> -j MASQUERADE`；`FORWARD` 放行 LAN→WAN；按接口生成规则集 |
| 端口转发 | DNAT 表（协议/外部端口/内部 IP:端口），带启用开关 |
| DHCP/DNS | usb0 与 AP 各一个 dnsmasq 实例（`bind-dynamic`，避免与系统 dnsmasq 抢 53） |
| 防火墙 | 默认拒绝 `wwan0` 入站访问 8080；只放行 `wlan0/usb0`；可选「仅允许已登录」 |
| 诊断 | UI 内 ping/DNS 查询/TCP 探测（Go 原生实现，不依赖 `ping`/`curl` 二进制） |
| 持久化 | 规则渲染到 `/etc/ufiweb/firewall/rules.v4`，开机 `iptables-restore`；失败回退空规则并告警 |

> 设备上 `nft` 未安装但内核 nft 模块齐全；MVP 用已装的 `iptables`（legacy），后续可切 nftables。

### 6.5 故障切换

```
优先级：4G(100) > Wi-Fi(600) > 无
探测：每 30s 对 1.1.1.1 / 223.5.5.5 / DNS 做 TCP:53 或 ICMP（Go）
连续 3 次失败 → 若另一出口可用则提升其 metric；否则提示「无外网」
```

---

## 7. Web 前端

### 7.1 设计原则（少字、密度、克制）

- **一屏一个主任务**：总览看状态，USB 页切组合，网络页连网；不把操作堆在首页。
- **状态用「数字 + 颜色 + 图标」**：能用一个数字/色点表达的，不写句子。
- **不写说明文**：页面里不出现副标题、介绍段、营销文案；解释放 `?` 抽屉或 tooltip。
- **标签 ≤4 字，按钮动词 ≤4 字**：`应用`、`导出`、`断开`、`重连`。
- **颜色只表意**：绿=正常/在线、琥珀=注意、红=错误、灰=停用；全站一个强调色（emerald）。
- **数字等宽**：`tabular-nums`，单位小一号、低对比。
- **空状态只有图标 + 一个按钮**；错误只给「原因 + 一个动作」，不显示堆栈。
- **不重复状态**：顶栏只放全局状态，卡片内不再重复同一信息。

### 7.2 信息架构

| 路由 | 页面 | 关键内容 |
| --- | --- | --- |
| `/` | 总览 | 组合状态、目标面预览、CPU/内存/温度/磁盘、4G/Wi-Fi 状态、代理状态、快捷动作 |
| `/usb` | USB | 预设切换（带倒计时回滚）、U 盘镜像列表/创建/上传/挂载管理/导出/只读/ISO、HID 测试面板（单键/组合键/鼠标） |
| `/ducky` | 键鼠脚本 | 编辑器、文件列表、校验/干跑/运行/急停、运行日志、按键预览 |
| `/network/wifi` | Wi-Fi | STA 扫描/连接/静态 IP、AP 设置、客户端列表 |
| `/network/cellular` | 4G | SIM/注册/信号曲线、APN 管理、模式/频段、流量、重连 |
| `/proxy` | 代理 | 订阅、节点/延迟、模式、规则、TUN、仪表盘入口 |
| `/routing` | 路由 | 出口、NAT、端口转发、DHCP/DNS、诊断 |
| `/terminal` | 终端 | Web Shell、内核日志、串口控制台、SSH 开关/公钥、会话状态 |
| `/system` | 系统 | 日志、LED、按钮行为、升级/回滚、恢复出厂、重启、关于 |

### 7.3 技术栈与理由

| 选择 | 理由 |
| --- | --- |
| SolidJS 1.9 | 细粒度响应式、无 VDOM、运行时 ~7KB；低端手机/2.4G 友好 |
| Tailwind CSS 4 | 原子类 + 统一 token，无运行时 CSS；Vite 插件 |
| Kobalte | 无样式可访问组件（Dialog/Select/Tabs/Toast），Tailwind 换肤 |
| lucide-solid | 统一线性图标（1.5px 描边） |
| CodeMirror 6 | DuckyScript 编辑器（≈300KB，按需加载） |
| xterm.js | Web 终端（≈250KB，按需加载） |
| uPlot | 信号/流量曲线（≈40KB） |
| Vite 7 | 构建；产物静态 embed |

### 7.4 布局与交互

- 桌面：左侧图标栏（`md` 72px / `xl` 224px）+ 顶栏 56px + 12 列内容网格；卡片间距 16、圆角 16、1px 白色 6% 边框。
- 移动：隐藏侧栏，底部 5 个 tab（总览/USB/键鼠/网络/更多）；内容单列，底部留 safe-area。
- 危险操作（切组合、导出、恢复出厂）→ 底部抽屉二次确认 + 60s 倒计时，可取消。
- 运行 payload：顶部固定 Run/Stop；运行中全屏悬浮「急停」。
- 所有写操作 `POST/PUT/DELETE` + CSRF；读 `GET`。
- WS 断线自动重连并全量刷新；骨架屏只占位 1 帧，不用加载动画文字。
- 键盘可达、焦点环可见；`prefers-reduced-motion` 关闭动画。

### 7.5 文案规范

| 场景 | 写 | 不写 |
| --- | --- | --- |
| 状态 | `4G · B3`、`-92 dBm` | 「当前已连接到第四代移动通信网络」 |
| 操作结果 | `已导出` | 「U 盘镜像已成功导出到目标主机，您可以安全拔出」 |
| 空状态 | `无镜像` + `新建` | 「这里还没有任何镜像，点击下方按钮创建」 |
| 错误 | `密码错误` + `重试` | 异常堆栈 / 英文原文 |
| 确认 | `切换到 P4？` + `应用` | 三段式说明 |

### 7.6 性能与可访问性

- 路由级 code split；CodeMirror / xterm 懒加载，首屏只带总览。
- 构建预算：首屏 JS gzip ≤120KB；全量 ≤180KB。
- 不引外部字体/CDN（离线热点可用）；系统字体栈。
- 对比度 ≥4.5:1；触控目标 ≥40px；支持 320px 宽。

---

## 8. 后端 API（摘要）

统一前缀 `/api`，JSON；错误 `{code,message,detail}`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/status` | 设备/服务/网络/组合总览 |
| GET | `/api/system/info` | 内核/内存/温度/磁盘/版本 |
| GET | `/api/system/logs?unit=&lines=` | journal 尾部 |
| POST | `/api/system/reboot` | 重启 |
| POST | `/api/system/factory-reset` | 恢复出厂 |
| GET | `/api/gadget` | 当前组合、可用预设、端点 |
| POST | `/api/gadget/apply` | `{preset:"p4", confirm:true}` |
| GET | `/api/gadget/pending` | 回滚倒计时状态 |
| POST | `/api/gadget/cancel` | 取消切换 |
| GET | `/api/storage/images` | 镜像列表（大小/只读/光盘/导出状态） |
| POST | `/api/storage/images` | 创建 `{name,size_mb,fstype}` |
| POST | `/api/storage/images/upload` | 分片上传（大文件） |
| DELETE | `/api/storage/images/{name}` | 删除 |
| POST | `/api/storage/images/{name}/export` | 导出为 U 盘 |
| POST | `/api/storage/images/{name}/unexport` | 收回 |
| POST | `/api/storage/images/{name}/mount` | 挂载给本机 |
| POST | `/api/storage/images/{name}/unmount` | 卸载 |
| GET | `/api/storage/files?image=` | 镜像内文件列表 |
| POST | `/api/storage/files` | 写文件（upload/copy） |
| DELETE | `/api/storage/files?path=` | 删除文件 |
| GET | `/api/ducky/payloads` | payload 列表 |
| POST | `/api/ducky/payloads` | 新建/保存 |
| POST | `/api/ducky/validate` | 语法校验 |
| POST | `/api/ducky/dry-run` | 展开 + 预计耗时 |
| POST | `/api/ducky/run` | 执行 |
| POST | `/api/ducky/stop` | 急停（释放所有键） |
| GET | `/api/hid/test` | HID 状态 |
| POST | `/api/hid/key` | 单键/组合键测试 |
| POST | `/api/hid/mouse` | 鼠标测试 |
| GET | `/api/wifi/scan` | 扫描 |
| GET | `/api/wifi/status` | 状态/已保存网络 |
| POST | `/api/wifi/connect` | `{ssid,password,static?}` |
| POST | `/api/wifi/ap` | AP 设置 |
| POST | `/api/wifi/ap/toggle` | 开/关 AP |
| GET | `/api/wifi/clients` | 客户端 |
| GET | `/api/cellular/status` | SIM/注册/信号/流量 |
| GET | `/api/cellular/apn` | APN 列表 |
| POST | `/api/cellular/apn` | 新增/修改 |
| POST | `/api/cellular/connect` | 连接/断开 |
| POST | `/api/cellular/mode` | 网络模式 |
| GET | `/api/proxy/status` | mihomo 状态/版本/流量 |
| POST | `/api/proxy/subscription` | 订阅 |
| POST | `/api/proxy/reload` | 校验并重载 |
| GET | `/api/proxy/proxies` | 节点/延迟（反代 mihomo） |
| POST | `/api/proxy/select` | 选节点/模式 |
| GET | `/api/routing` | 出口/NAT/端口转发 |
| POST | `/api/routing` | 保存并应用 |
| POST | `/api/routing/diagnose` | ping/dns/tcp |
| POST | `/api/terminal/ticket` | 申请一次性 WS ticket（30s） |
| GET | `/api/terminal/ws?ticket=` | WebSocket：PTY/日志/串口流 |
| GET | `/api/terminal/sessions` | 当前会话（IP/时长/类型） |
| DELETE | `/api/terminal/sessions/{id}` | 踢掉会话 |
| GET | `/api/terminal/serial` | 串口状态（getty 是否已停） |
| POST | `/api/terminal/serial` | 开/关串口控制台（独占） |
| GET | `/api/ssh` | SSH 状态/端口/指纹 |
| POST | `/api/ssh/toggle` | 启停 SSH |
| GET/POST/DELETE | `/api/ssh/keys` | 管理 authorized_keys |
| GET | `/api/ws` | WebSocket：`status`、`gadget`、`ducky.log`、`signal`、`progress` |
| POST | `/api/auth/login` / `logout` / `setup` | 登录/初始化 |

---

## 9. 数据与状态

```
/etc/ufiweb/config.json              # 端口、密码哈希、APN、AP、代理开关
/var/lib/ufiweb/
├── images/                          # *.img / *.iso（稀疏文件）
├── payloads/                        # *.txt（DuckyScript）
├── loot/                            # loot.bin
├── state/
│   ├── gadget.json                  # 当前预设 + ATTACKMODE 快照
│   ├── traffic.json                 # 月流量
│   └── time.json                    # 最近校时
├── proxy/
│   ├── config.yaml -> config.<ts>.yaml
│   ├── subscriptions/*.yaml
│   └── geo/                         # geoip/geosite
/run/ufiweb/
├── pending.json                     # 切换事务（prev/next/deadline）
├── hb                               # 心跳（每 5s）
└── msd.lock                         # 镜像互斥锁
```

- 无数据库；SQLite 不装（省内存、省磁盘）。
- 历史曲线：内存环形缓冲（300 点）+ 可选 JSONL 落盘（每天 1 文件，保留 7 天）。
- 备份/恢复：`/api/system/export` 打包 `config.yaml + payloads + apn`（不含镜像）。

---

## 10. 安全设计

### 10.1 威胁模型

| 威胁 | 说明 | 对策 |
| --- | --- | --- |
| 物理接触 | 拿到设备 = root | 全盘加密不可行（性能/兼容），靠「恢复出厂」与告警；ADB 仅在配置组合开启 |
| AP 被蹭 | 弱口令/开放热点 | 强制 WPA2 ≥12 位随机密码；登录限速；默认关闭 AP |
| 目标机反向探测 | 目标看到 HID/MSD | 作战组合不含 ADB/RNDIS；UI 不监听 `wwan0` |
| 恶意 payload | 用户粘贴不可信脚本 | 运行前预览 + 确认；`ATTACKMODE` 需二次确认；急停 |
| Web CSRF/XSS | 局域网攻击 | HttpOnly/SameSite=Strict Cookie + CSRF token；CSP；输入校验 |
| 供应链 | 第三方二进制 | 固定版本 + SHA256 校验 + 离线包签名（可选） |

### 10.2 认证

- 首次启动：仅允许 `127.0.0.1` 访问 `/api/auth/setup`（即通过 `adb forward`），设置管理员密码；**没有默认密码**。
- 密码：Argon2id（`golang.org/x/crypto/argon2`），参数 32MB/t=3/p=2（登录时才分配，登录后释放；382MB 下可接受），对应服务 `MemoryMax=128M`。
- 会话：HMAC-SHA256 签名 Cookie（`ufiweb_session`，12h），`HttpOnly`、`SameSite=Strict`；改密即失效。
- 可选 TOTP（后续）。
- 登录失败：指数退避（1s→30s），5 次锁 5 分钟。
- 所有 `/api` 除 `setup/login/health` 外都需会话；写操作校验 `X-UFIWeb-CSRF`。

### 10.3 传输与暴露

- 默认 HTTP（无 RTC，HTTPS 证书时间不可靠）；可在「系统」页启用自签 HTTPS（生成 10 年证书）。
- 防火墙：`8080` 只允许 `lo/wlan0/usb0`；`wwan0` 一律 DROP。
- mihomo API 只绑 `127.0.0.1`；`7890` 默认只绑局域网。
- SSH 默认关闭；开启时只允许密钥登录，禁用密码。

### 10.4 运行加固

- 服务以 root 运行（configfs/D-Bus 需要），但：
  - `NoNewPrivileges=yes`（adbd 以 root 运行，不受影响）
  - `ProtectHome=yes`、`PrivateTmp=yes`、`ProtectKernelTunables=no`（要写 sysfs，只能放弃部分）
  - `ReadWritePaths=/var/lib/ufiweb /run/ufiweb /sys/kernel/config /etc/ufiweb`
- 所有外部命令（`iptables`/`mkfs.vfat`/`hostapd`）用绝对路径 + 参数数组，禁止 shell 拼接。
- 上传文件：限制大小（镜像 2GB、payload 1MB、ISO 4GB），校验扩展名与魔数；路径规范化防穿越。
- 审计：`/var/log/ufiweb/audit.jsonl`（时间、来源 IP、动作、结果），保留 30 天。
- 终端：一次性 ticket + 二次验证 + 空闲超时 + 会话上限；默认密码未改时**禁止**打开 Web Shell；串口打开需停 getty 并在关闭后恢复。详见 [TERMINAL.md](TERMINAL.md)。

### 10.5 合规提示

- DuckyScript™ 是 Hak5 LLC 商标；本项目为独立实现，不复制其代码；键位映射由 USB HID Usage Tables 生成。
- 不内置攻击载荷；模板只含中性示例（打开记事本、锁屏）。
- 仅限授权测试与自有设备。

---

## 11. 部署、开机自启与升级

### 11.1 构建

```bash
# PC 上（Windows/Linux 均可）
cd web && npm ci && npm run build          # SolidJS + Tailwind，产物 web/dist
cd .. && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o dist/ufiweb ./cmd/ufiweb
# 产物：dist/ufiweb（~12–18MB，内含 SPA）
```

### 11.2 离线依赖包（设备无外网时）

```
/usr/local/lib/ufiweb/
├── bin/{mihomo,hostapd,iw,mkfs.vfat}      # arm64 静态或 deb 解包
├── web/                                   # 备用（正常走 embed）
├── usb-compose.sh
├── failsafe-check.sh
├── net-bootstrap.sh                       # 开机判断 STA / 起热点
├── ap-ctl.sh                              # 热点 start/stop
└── vendor/*.deb + SHA256SUMS
```

首次安装脚本：`dpkg -i vendor/*.deb`（hostapd/iw/dosfstools/iproute2），失败则跳过并在 UI 提示「需联网安装」。

### 11.3 安装（adb）

```bash
adb push dist/ufiweb /usr/local/bin/ufiweb
adb push deploy/scripts /usr/local/lib/ufiweb/
adb push deploy/systemd/*.service /etc/systemd/system/
adb push deploy/systemd/*.timer   /etc/systemd/system/
adb shell chmod +x /usr/local/bin/ufiweb /usr/local/lib/ufiweb/*.sh
adb shell systemctl daemon-reload
adb shell systemctl disable mobian-usb-gadget.service            # 只禁用，不 --now（否则会立刻拆掉 g1、adb 断线）
adb shell systemctl enable ufiweb-gadget.service ufiweb-netboot.service ufiweb.service ufiweb-failsafe.timer
# ufiweb-ap.service 由 netboot 按需启动，不要 enable（避免有 STA 时也起热点）
adb reboot                                                       # 重启后由 ufiweb-gadget 接管 P0
adb forward tcp:8080 tcp:8080
# 浏览器打开 http://127.0.0.1:8080
```

### 11.4 开机流程

```
lk2nd → kernel → systemd
  → ufiweb-gadget.service (P0: adb+rndis; 启动 adbd)
  → NetworkManager (usb0 192.168.68.1, DHCP)
  → ufiweb-netboot.service (有 STA 则连，25s 失败/无配置 → 起 ufiweb-ap.service)
  → ufiweb.service (8080, 心跳, 读 net-mode)
  → ufiweb-failsafe.timer (5s)
  → [可选] ufiweb-mihomo.service
```

`ufiweb-gadget.service` 必须 `Before=network-pre.target`，保证 `usb0` 尽早可用。
`ufiweb-netboot.service` 与 `ufiweb.service` 无强依赖：热点由 netboot 独立拉起，即使 Go 崩溃也能用手机连上热点（页面暂时打不开，但网络可用，便于随后修复/重启服务）；`ufiweb.service` 只负责读 `net-mode` 并展示。

### 11.5 升级与回滚

- 覆盖前把旧二进制存为 `/usr/local/bin/ufiweb.prev`。
- 升级后 90s 内必须收到 `/api/health` 心跳；否则 `ufiweb-update.timer` 自动换回 `.prev` 并重启。
- 配置迁移：`config.json` 带 `version`，启动时按需迁移。
- 恢复出厂：保留镜像/payload 的选项（默认保留），清空配置与密码，重启进 P0。

### 11.6 主机助手脚本

`tools/adb-connect.ps1`（Windows）：

```powershell
adb wait-for-device
adb forward --remove-all
adb forward tcp:8080 tcp:8080
Start-Process "http://127.0.0.1:8080"
```

---

## 12. 测试与验收

| 层级 | 方法 |
| --- | --- |
| 单元 | DS3.0 解析/执行、表达式、随机、镜像状态机、配置渲染 |
| 仿真 | x86 Linux + `modprobe dummy_hcd`：把 `usb-compose.sh` 绑到 `dummy_udc`，主机侧出现真实 USB 设备，验证 MSD/HID/枚举；CI 可跑 |
| 语料 | 克隆 `hak5/usbrubberducky-payloads`，全量 payload 解析（统计不支持命令，目标 0 解析错误） |
| 真机 | Windows 10/11（含 24H2）、macOS、Ubuntu；USB2 Hub；冷启动 10 次；**删掉所有 STA 配置 → 重启 → 手机连热点 → 打开 `192.168.4.1:8080`** |
| 性能 | `dd` 100MB 顺序读写、1000 键注入、内存 RSS、启动耗时 |
| 故障注入 | 切换中 `kill -9 ufiweb`、拔线、写坏镜像、AP 被干扰 |
| 安全 | 未登录访问、CSRF、路径穿越、上传超限、弱口令 |

---

## 13. 里程碑

| 阶段 | 内容 | 工期 |
| --- | --- | --- |
| M0 | 骨架：Go 服务、embed SPA、认证、systemd、P0 组合、状态页 | 3 天 |
| M1 | USB：预设/回滚/看门狗、MSD 全流程、HID、DS3.0 引擎 + 编辑器 | 7 天 |
| M2 | 网络：Wi-Fi STA、**无配置开机自动 AP 兜底**、4G/APN/信号、诊断 | 5 天 |
| M3 | 代理/路由：mihomo、订阅、规则、NAT/端口转发 | 4 天 |
| M3.5 | 终端：Web Shell/日志/串口/SSH/CLI（详见 [TERMINAL.md](TERMINAL.md)） | 3.5 天 |
| M4 | 加固与测试：dummy_hcd、语料、真机矩阵、性能、文档 | 5 天 |
| 合计 | | **约 28 个工作日** |

---

## 14. 开源依赖与许可证

| 组件 | 用途 | 许可证 |
| --- | --- | --- |
| [OpenStick/OpenStick](https://github.com/OpenStick/OpenStick) | 设备基线/脚本参考 | 见仓库 |
| [kinsamanka/OpenStick-Builder](https://github.com/kinsamanka/OpenStick-Builder) | 镜像构建参考 | MIT |
| [hyx0329/openstick-failsafe-guard](https://github.com/hyx0329/openstick-failsafe-guard) | 守护思路参考 | 见仓库 |
| Linux kernel `configfs/f_hid/f_mass_storage` | USB 功能 | GPL-2.0 |
| AOSP `adbd` | ADB | Apache-2.0 |
| NetworkManager / ModemManager | 链路/模组 | GPL-2.0 |
| hostapd / wpa_supplicant | Wi-Fi | BSD-3 |
| dnsmasq | DHCP/DNS | GPL-2.0 |
| mihomo | 代理 | GPL-3.0 |
| zashboard | 代理面板 | MIT |
| dosfstools | FAT32 | GPL-3.0 |
| iptables / nftables | 防火墙 | GPL-2.0 |
| Go | 后端 | BSD-3 |
| SolidJS / Tailwind CSS 4 | 前端框架/样式 | MIT |
| Kobalte / lucide-solid | 无样式组件/图标 | MIT / ISC |
| CodeMirror 6 / xterm.js / uPlot | 编辑器/终端/曲线 | MIT |
| `github.com/creack/pty` | 终端 PTY | MIT |
| `@xterm/xterm` | 终端渲染 | MIT |
| Hak5 payload 库 | 仅测试语料 | 见仓库声明 |

---

## 15. 风险登记册

| 风险 | 概率 | 影响 | 缓解 |
| --- | --- | --- | --- |
| `ci_hdrc` 端点数不足，P3/P7 绑不上 | 中 | 中 | 预设降级 + 自动裁剪 rndis/HID OUT；实测后固定矩阵 |
| `wcn36xx` AP 模式不可用 | 中 | 高 | 先实测；失败则 AP 用 USB RNDIS/USB 网卡或外置 USB Wi-Fi |
| Windows 24H2 不认 RNDIS | 高 | 低 | 管理面不依赖 RNDIS（adb/Wi-Fi）；提供 NCM 预设 |
| 500mA 供电不足导致掉线 | 中 | 中 | 提示用供电 Hub；限制 4G 峰值/降 Wi-Fi 功率 |
| 镜像写满根分区 | 中 | 高 | 配额 + 创建前检查 + 默认 512MB |
| 无 RTC 导致 TLS/订阅失败 | 高 | 中 | 延时重试 + 时间告警 + 允许 HTTP |
| M8936 频段不全（缺 B39/40/41） | 高 | 中 | UI 明示；建议联通/电信 |
| HID 在 BIOS/老系统不识别 | 中 | 低 | 纯键盘 boot 协议预设 |
| `mkfs.vfat`/hostapd 缺失 | 高 | 中 | 离线 vendor 包 |
| AP 密码随机生成 | 低 | 低 | 无 STA 时开 AP；密码在 `/etc/ufiweb/ap.pass`，管理页可扫码 |
| 4G + AP 同时工作超出 500mA | 中 | 中 | 限制发射功率/提示用供电 Hub；必要时关闭 AP |
| USB 切换把 adb 弄丢 | 中 | 高 | pending + timer + 物理键 + UART 四重兜底 |
| Web Shell 被未授权访问 | 中 | 高 | 一次性 ticket + 二次验证 + 默认密码未改时禁用 + 审计 |

---

## 16. 0.7.0 增量

| 能力 | 说明 |
| --- | --- |
| 重启恢复 | `wg-server.json` / `transparent.json` 在启动 3s 后自动重放 `wg0`、peer、NAT 与 `UFIWEB_REDIR` |
| Token 权限 | readonly 禁止 backup/diagnostics/totp/wg/proxy config 等敏感 GET；admin 不受影响 |
| AP 安全 | 首次随机 12 位密码；Wi-Fi 页显示 SSID/密码/WiFi 二维码 |
| TOTP | 默认隐藏密钥，展开显示 QR；恢复码可下载 TXT；GET 仅 admin |
| WireGuard | 多 peer；`POST /api/wg-server/peer` 生成客户端 keypair 与 `[Interface]/[Peer]` 配置/二维码 |
| 全量 i18n | 导航、页面、卡片、按钮、动态状态中英切换；英文模式页面中文字符为 0 |
| 监控 | `/api/monitor/stream` SSE，前端 EventSource，断线回退轮询 |
| DNS | dnsmasq log-queries + `/api/dns/log`；DoH UDP/TCP 双栈 |
| IPv6 | `[::]:8080` / `[::]:8443` 管理监听 |
| 前端体积 | CodeMirror、xterm 独立 vendor chunk；Ducky 页约 8KB |
| Captive | 修复 `lo` 管理面放行，AP 地址 `192.168.4.1/generate_204` 实测 302 |

## 附录 A：configfs 参考（P4 作战组合）

```bash
G=/sys/kernel/config/usb_gadget/g1
# 1) 解绑
[ -e $G/UDC ] && echo "" > $G/UDC
# 2) 清链接
find $G/configs -type l -delete
# 3) 建功能
mkdir -p $G/functions/mass_storage.0
mkdir -p $G/functions/hid.usb0
echo 1 > $G/functions/mass_storage.0/lun.0/removable
echo 0 > $G/functions/mass_storage.0/lun.0/ro
echo 0 > $G/functions/mass_storage.0/lun.0/cdrom
echo /var/lib/ufiweb/images/usb.img > $G/functions/mass_storage.0/lun.0/file
echo 0 > $G/functions/hid.usb0/subclass
echo 0 > $G/functions/hid.usb0/protocol
echo 64 > $G/functions/hid.usb0/report_length
cat /usr/local/lib/ufiweb/hid.bin > $G/functions/hid.usb0/report_desc
# 4) 链接到配置
ln -s $G/functions/mass_storage.0 $G/configs/c.1/
ln -s $G/functions/hid.usb0        $G/configs/c.1/
# 5) 绑定
echo ci_hdrc.0 > $G/UDC
```

完整脚本（含 P0–P8、回滚、adbd 管理）见 [usb-compose.sh](../deploy/scripts/usb-compose.sh)。

## 附录 B：仓库结构

```
ufi003-web/
├── cmd/ufiweb/main.go
├── internal/
│   ├── api/          # HTTP/WS、鉴权、CSRF
│   ├── gadget/       # configfs、预设、回滚、端点检测
│   ├── ducky/        # 词法/语法/解释器/HID 队列
│   ├── netcfg/       # NM/MM D-Bus、APN、Wi-Fi
│   ├── proxy/        # mihomo 配置渲染/校验/控制
│   ├── routing/      # iptables/dnsmasq/诊断
│   └── store/        # 配置、状态、镜像、payload
├── web/              # SolidJS + Tailwind（现成骨架，Dashboard 已实现）
├── deploy/{systemd,scripts,vendor}/
├── tools/adb-connect.ps1
└── docs/             # DESIGN / DUCKYSCRIPT-3.0 / TERMINAL / UI
```

## 附录 C：为什么不用现成方案

| 方案 | 否决原因 |
| --- | --- |
| OpenWrt + LuCI | 该设备跑的是 Android BSP 派生内核的 Debian；LuCI 依赖 ubus/uci，移植与维护成本高于自研薄控制层 |
| v2rayA / ShellCrash | 只解决代理，不解决 USB 组合/4G/Wi-Fi/DS3.0；可作为代理引擎备选 |
| Python Flask/FastAPI | 设备无 Python，且 382MB 下解释器 + 依赖太重 |
| 现成 BadUSB 面板（P4wnP1 等） | 面向树莓派 USB OTG，硬件/内核差异大，且无 4G/Wi-Fi 管理需求 |
| 直接用 `gc`/`mobian-usb-gadget` | 只支持 ffs/rndis，无法做 MSD/HID/预设/回滚 |
