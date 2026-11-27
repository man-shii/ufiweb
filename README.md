# UFIWeb

**把高通 410（MSM8916）4G 棒子 / OpenStick 变成一个可远程管理、支持 DuckyScript 3.0 键鼠脚本的 Linux 小路由器。**

![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go)
![SolidJS](https://img.shields.io/badge/SolidJS-1.9-2C4F7C?logo=solid)
![Debian](https://img.shields.io/badge/Debian-11-A81D33?logo=debian)
![License](https://img.shields.io/badge/license-MIT-green)

[中文](#中文) · [English](#english)

---

## 中文

### 项目介绍

UFIWeb 是给 **UFI003 / MSM8916 4G 上网棒 + OpenStick(Debian 11)** 做的开机自启 Web 控制台。它把 USB gadget、Wi‑Fi、4G、代理、路由、终端、脚本注入和运维能力收进一个网页，设备端只跑一个 Go 二进制，前端静态资源直接内嵌。

典型用法：

- 插在电脑 USB 上：ADB + RNDIS 复合设备，电脑免驱上网，浏览器打开 `http://192.168.68.1:8080` 管理。
- 没有 Wi‑Fi 时：自动开热点 `UFIWeb-xxxx`，手机连上 `http://192.168.4.1:8080` 配置。
- 有 Wi‑Fi/4G 时：USB/热点客户端共享上行；上行掉线会自动重连或回退热点。
- 需要远程时：反向 SSH、FRP、WireGuard 服务端任选。

> 仅用于**自有设备**和**已授权**的测试环境。DuckyScript 是 Hak5 LLC 的商标，本项目为独立实现，不分发 Hak5 代码或攻击载荷。

### 功能

| 模块 | 能力 |
| --- | --- |
| USB Gadget | P0–P6 组合预设（ADB+RNDIS、U 盘、键鼠、开发、作战、注入、纯盘）；P0 开机默认；切换写预设后重启生效 |
| U 盘模拟 | 1GB 镜像可调（64–2048MB），重建/删除，Windows/Linux 免驱 |
| 键鼠模拟 | DuckyScript 3.0 编辑器、语法校验、运行/停止、运行历史、失败重试、5 段 cron 自动运行 |
| Wi‑Fi | 扫描/连接上行、热点启停、随机热点密码/二维码、上行掉线自动回退、ICMP 健康检查、AP 客户端隔离 |
| 4G | ModemManager 状态、APN、短信/USSD（插卡后）、流量套餐、到量断网 |
| 代理 | 内置 mihomo（Clash.Meta）运行时：概览、节点、规则、连接、日志、订阅导入/自动刷新、TUN、透明代理（redir）、WireGuard 出站 |
| WireGuard 服务端 | `wg0`、多 peer、监听端口、`allowed-ips`、可选 NAT、一键生成客户端配置/二维码 |
| WireGuard 客户端配置 | 服务端生成 keypair + `[Interface]/[Peer]` 配置，支持二维码导入 |
| 路由 | 策略路由/规则编辑、转发与 DNS 配置 |
| 远程 | 反向 SSH、FRP 客户端、WireGuard、服务端公钥、密钥重置 |
| 终端 | WebSocket Shell、内核日志、串口、SSH 会话 |
| 运维工具 | Ping、Traceroute、测速、DNS 过滤/DoH（UDP+TCP）、DNS 查询日志、SSE 实时监控、诊断包、流量历史（7 天） |
| 安全 | PBKDF2 密码、TOTP + 恢复码/二维码/恢复码 TXT、防重放、会话空闲超时、审计日志、API Token（scope/过期，readonly 限制敏感接口）、TLS 证书上传、HSTS、管理面来源限制 |
| 数据 | 每客户端上下行、QoS 限速、每客户端配额、黑名单、4G 配额 |
| 备份/升级 | 普通/加密备份（AES-256-GCM，可含 WiFi 配置）、恢复、恢复出厂、OTA（SHA256/Ed25519 + 自动回滚） |
| 告警 | Webhook、Telegram、SMTP 邮件、测试发送 |
| 系统 | 自动 LED、CPU governor、深度健康检查与自愈、mDNS、PWA、本地域名、IPv6 管理监听、完整中英 UI 切换 |

### 界面截图

| 总览 | 监控 |
| --- | --- |
| ![总览](docs/images/dashboard.png) | ![监控](docs/images/monitor.png) |

| 键鼠 / DuckyScript | 代理 / mihomo |
| --- | --- |
| ![键鼠](docs/images/ducky.png) | ![代理](docs/images/proxy.png) |

### 架构

```text
浏览器 / 手机 / 电脑
        │ HTTP 8080 / HTTPS 8443
        ▼
┌─────────────────────────────────────────────┐
│ ufiweb (Go, root systemd service)           │
│  ├─ 内嵌 SolidJS SPA + REST + WebSocket     │
│  ├─ USB gadget configfs（ADB/RNDIS/MSD/HID） │
│  ├─ NetworkManager / dnsmasq（usb0/AP/STA/4G）│
│  ├─ mihomo（代理/TUN/透明代理/WireGuard）     │
│  └─ 备份、OTA、审计、诊断、告警               │
└─────────────────────────────────────────────┘
        │
        ├─ USB: usb0 192.168.68.1/16
        ├─ AP:  wlan0 192.168.4.1/24
        └─ 上行: Wi‑Fi STA / 4G wwan0
```

- **后端**：Go，单二进制，前端资源 `embed` 进二进制。
- **前端**：SolidJS 1.9 + Tailwind CSS 4 + Vite 7 + CodeMirror 6 + xterm.js。
- **设备系统**：Debian 11 / systemd 247 / NetworkManager / ModemManager / dnsmasq。
- **USB**：直接操作 configfs，P0 默认 `ffs.adb + rndis`。

### 快速开始

#### 1. 构建前端

```bash
cd web
npm ci
npm run build
cd ..
```

#### 2. 构建后端

```bash
# 本机
go build ./...

# 交叉编译到设备（arm64）
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o dist/ufiweb-arm64 ./cmd/ufiweb
```

可选工具：

```bash
go build -o dist/ufiweb-cli ./cmd/ufiweb-cli   # API Token CLI
go build -o dist/ufiweb-sign ./cmd/ufiweb-sign # OTA Ed25519 签名
```

#### 3. 部署到设备

```bash
scp dist/ufiweb-arm64 root@<device>:/usr/local/bin/ufiweb
ssh root@<device>
chmod +x /usr/local/bin/ufiweb
```

把 `deploy/systemd/`、`deploy/scripts/` 中需要的单元/脚本安装到对应位置，然后：

```bash
systemctl daemon-reload
systemctl enable --now ufiweb
```

设备默认地址：

- USB：`http://192.168.68.1:8080`
- AP：`http://192.168.4.1:8080`
- HTTPS：`https://192.168.68.1:8443`（自签或上传自有证书）
- 本地域名：`usb.ufiweb.lan` / `ap.ufiweb.lan`

首次访问会要求设置管理密码（≥8 位）。

### OpenStick 部署

以下步骤以 **UFI003 / MSM8916 + OpenStick Debian 11** 真机为例，主机可以是 Windows（Git Bash/PowerShell + adb）或 Linux。

#### 0. 前提

- 设备已刷入可启动的 OpenStick Debian 11，USB 能识别 ADB。镜像请使用 OpenStick 项目 releases 中对应 UFI003/MSM8916 的构建。
- 主机有 `adb`；构建机有 Go 1.22+、Node.js 20/22+。
- 设备 root（OpenStick 默认 `root`），并能访问 Debian 源。

#### 1. 连接设备

```bash
adb devices
adb shell
```

如果 `adb devices` 为空，检查 USB 线/UDC；P0 组合应包含 `ffs.adb`。

#### 2. 安装基础依赖

```bash
apt update
apt install -y network-manager dnsmasq modemmanager iptables iproute2 \
  ca-certificates wireguard-tools traceroute hostapd
```

> `wireguard-tools`、`traceroute`、`hostapd` 不是所有镜像都自带；没有它们时对应功能会在 UI 报错。内核需要 `tun.ko`/`wireguard.ko`（本项目设备已内置）。若 `apt update` 失败，先修复 `/etc/apt/sources.list` 中过期的 Debian/Mobian 源。

#### 3. 配置 USB 管理网

```bash
nmcli connection add type ethernet ifname usb0 con-name ufiweb-usb \
  ipv4.method shared ipv4.addresses 192.168.68.1/16 ipv6.method ignore autoconnect yes
```

安装 dnsmasq/USB 冷启动修复：

```bash
# 在项目根目录执行
adb push deploy/dnsmasq.conf /etc/dnsmasq.d/ufiweb-base.conf
adb push deploy/dnsmasq-local.conf /etc/dnsmasq.d/ufiweb-local.conf
adb push deploy/scripts/90-ufiweb-usb /etc/NetworkManager/dispatcher.d/90-ufiweb-usb
adb shell 'chmod +x /etc/NetworkManager/dispatcher.d/90-ufiweb-usb; systemctl restart dnsmasq'
```

#### 4. 安装内核模块加载项

```bash
adb push deploy/modules-load/ufiweb-net.conf /etc/modules-load.d/ufiweb-net.conf
adb shell 'modprobe tun; modprobe wireguard'
```

#### 5. 部署二进制、脚本与 systemd 单元

```bash
adb push dist/ufiweb-arm64 /usr/local/bin/ufiweb
adb shell 'chmod +x /usr/local/bin/ufiweb; mkdir -p /usr/local/lib/ufiweb /etc/ufiweb /var/lib/ufiweb'

for f in ap-ctl.sh net-bootstrap.sh failsafe-check.sh confirm-check.sh \
         usb-compose.sh adb-guard.sh ota-guard.sh; do
  adb push "deploy/scripts/$f" "/usr/local/lib/ufiweb/$f"
done
adb shell 'chmod +x /usr/local/lib/ufiweb/*'

for u in ufiweb.service ufiweb-gadget.service ufiweb-netboot.service \
         ufiweb-mihomo.service ufiweb-failsafe.service ufiweb-failsafe.timer \
         ufiweb-ota-guard.service ufiweb-ota-guard.timer; do
  adb push "deploy/systemd/$u" "/etc/systemd/system/$u"
done

# mobian USB gadget 的 drop-in：有 UFIWeb 预设时跳过原生 P0 绑定
adb shell 'mkdir -p /etc/systemd/system/mobian-usb-gadget.service.d'
adb push deploy/systemd/mobian-usb-gadget-ufiweb.conf \
  /etc/systemd/system/mobian-usb-gadget.service.d/ufiweb.conf

# 首次启动使用 P0（ADB + RNDIS）
adb shell 'printf p0 > /etc/ufiweb/gadget.preset'
```

mihomo 二进制与初始配置（从 [MetaCubeX/mihomo releases](https://github.com/MetaCubeX/mihomo/releases) 下载 `linux-arm64`）：

```bash
adb shell 'mkdir -p /usr/local/lib/ufiweb/bin /etc/ufiweb/mihomo'
adb push mihomo-linux-arm64 /usr/local/lib/ufiweb/bin/mihomo
adb shell 'chmod +x /usr/local/lib/ufiweb/bin/mihomo'
adb shell 'cat > /etc/ufiweb/mihomo/config.yaml <<EOF
mixed-port: 7890
external-controller: 127.0.0.1:9090
proxies: []
rules:
  - MATCH,DIRECT
EOF'
```

#### 6. 启用服务

```bash
adb shell 'systemctl daemon-reload
systemctl enable ufiweb-gadget.service ufiweb-netboot.service ufiweb.service
systemctl enable --now ufiweb-failsafe.timer ufiweb-ota-guard.timer
systemctl enable --now ufiweb-mihomo.service
systemctl enable --now dnsmasq'

# 不要 enable ufiweb-ap.service：由 netboot / 看门狗按需启动
adb reboot
```

重启后约 40 秒：

- USB 网卡应出现 `192.168.68.1`，浏览器打开 `http://192.168.68.1:8080`。
- 没有 Wi‑Fi 配置时会自动开热点 `UFIWeb-xxxx`。
- 首次访问设置管理密码。

#### 7. 验证

```bash
adb shell 'systemctl is-active ufiweb ufiweb-gadget ufiweb-netboot dnsmasq ufiweb-mihomo'
adb shell 'ip -br addr show usb0; ip route | head'
```

在浏览器里检查：总览、监控、USB、Wi‑Fi、代理、系统；TUN/WireGuard 需要时在代理页/远程页开启。

#### 8. 升级与恢复

- **UI 升级**：系统 → 固件升级，上传 arm64 二进制；支持 SHA256/Ed25519 与失败自动回滚。
- **ADB 升级**：

```bash
adb push dist/ufiweb-arm64 /usr/local/bin/ufiweb
adb shell 'chmod +x /usr/local/bin/ufiweb; systemctl restart ufiweb'
```

- **USB 组合切换**：P0 以外组合会重启；180 秒内没有管理请求会由 failsafe 回滚。
- **失联恢复**：优先 `adb shell`；ADB 不可用时接串口，或长按 Restart。P0 预设始终保留 ADB+RNDIS。

### 目录结构

```text
cmd/ufiweb/         主程序
cmd/ufiweb-cli/     API Token CLI
cmd/ufiweb-sign/    OTA 签名工具
internal/           后端：API、USB gadget、网络、代理、安全、备份、审计
web/                SolidJS 前端源码（构建产物 embed）
deploy/             systemd、dnsmasq、脚本
docs/               设计、验证、排障文档
```

### 安全说明

- 管理面默认只允许 `127.0.0.1`、`192.168.4.0/24`、`192.168.68.0/24`。
- 密码 PBKDF2；支持 TOTP + 一次性恢复码 + 防重放。
- API Token 支持 `admin` / `readonly`、过期时间、撤销。
- 支持上传自有 TLS 证书；HTTPS 下 Cookie 加 `Secure`，返回 HSTS。
- OTA 支持 SHA256 与 Ed25519 签名，失败由 `ufiweb-ota-guard.timer` 自动回滚。
- 备份可选 AES-256-GCM 加密；完整备份会包含 WiFi 配置，请妥善保管。

### 已知限制

- 4G 短信/USSD 需插入 SIM 卡后实测；本项目开发机无 SIM。
- PWA 的 Service Worker 在自签 HTTPS 下会被浏览器拒绝；请上传受信任证书，或用 `adb forward` 访问 `127.0.0.1:8080`。
- Captive Portal 已在 AP 地址 `192.168.4.1` 验证 302 与 DHCP 114；手机实连仍建议现场复测。
- USB 组合切换会重启设备（约 40 秒），这是 `ci_hdrc` 的限制。
- 部分高级功能依赖设备内核模块/工具：`tun.ko`、`wireguard.ko`、`wireguard-tools`、`traceroute`、`iproute2`。

### 文档

- [docs/DESIGN.md](docs/DESIGN.md) — 总体设计
- [docs/USB-SHARING.md](docs/USB-SHARING.md) — USB 共享/上行
- [docs/PROXY.md](docs/PROXY.md) — mihomo 代理
- [docs/WIRELESS-REMOTE.md](docs/WIRELESS-REMOTE.md) — 无线与远程
- [docs/DUCKYSCRIPT-3.0.md](docs/DUCKYSCRIPT-3.0.md) — DuckyScript 3.0
- [docs/TERMINAL.md](docs/TERMINAL.md) — 终端/串口/SSH
- [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md) — 排障

### License

MIT，见 [LICENSE](LICENSE)。

---

## English

**Turn a Qualcomm 410 (MSM8916) 4G dongle / OpenStick into a remotely manageable Linux router with DuckyScript 3.0 HID scripting.**

### Overview

UFIWeb is a boot-time web console for **UFI003 / MSM8916 4G dongles running OpenStick (Debian 11)**. It turns the dongle into a remotely manageable Linux router with USB gadget, Wi‑Fi, 4G, proxy, routing, terminal, HID scripting and operations tooling — all served by a single Go binary with an embedded SolidJS SPA.

Typical use:

- Plug into a PC USB port: composite **ADB + RNDIS**, driver-free internet, manage at `http://192.168.68.1:8080`.
- No Wi‑Fi configured: the device starts an AP (`UFIWeb-xxxx`); connect a phone and open `http://192.168.4.1:8080`.
- Wi‑Fi/4G uplink: USB/AP clients share it; watchdog reconnects Wi‑Fi or falls back to the AP.
- Remote access: reverse SSH, FRP, or the built-in WireGuard server.

> For **your own devices** and **authorized testing only**. DuckyScript is a trademark of Hak5 LLC; this project is an independent implementation and ships no Hak5 code or attack payloads.

### Features

| Area | Capabilities |
| --- | --- |
| USB gadget | P0–P6 presets (ADB+RNDIS, mass storage, HID, dev, ops, injector, disk-only); P0 default; preset applied on reboot |
| USB storage | 64–2048 MB image, rebuild/delete, driver-free on Windows/Linux |
| HID / Ducky | DuckyScript 3.0 editor, validation, run/stop, history, retries, 5-field cron |
| Wi‑Fi | scan/connect uplink, AP start/stop, random AP password + QR, watchdog fallback, ICMP health check, AP client isolation |
| 4G | ModemManager status, APN, SMS/USSD (with SIM), data plan, quota cutoff |
| Proxy | Embedded mihomo: overview, proxies, rules, connections, logs, subscription import/auto-refresh, TUN, redir transparent proxy, WireGuard outbound |
| WireGuard server | `wg0`, multiple peers, listen port, `allowed-ips`, optional NAT, one-click client config/QR |
| WireGuard client config | server-generated keypair + `[Interface]/[Peer]` config with QR import |
| Routing | policy routing/rules, forwarding and DNS settings |
| Remote | reverse SSH, FRP client, WireGuard, key rotation |
| Terminal | WebSocket shell, kernel log, serial, SSH |
| Ops tools | ping, traceroute, speedtest, DNS filtering/DoH (UDP+TCP), DNS query log, live SSE monitor, diagnostics bundle, 7-day traffic history |
| Security | PBKDF2, TOTP + recovery codes/QR/TXT download + replay protection, idle session timeout, audit log, scoped/expiring API tokens (readonly blocked from sensitive endpoints), TLS upload, HSTS, management source restrictions |
| Data | per-client up/down, QoS rate cap, per-client quota, blocklist, 4G quota |
| Backup/update | plain/encrypted backup (AES-256-GCM, optionally includes Wi‑Fi), restore, factory reset, OTA (SHA256/Ed25519 + auto rollback) |
| Alerts | Webhook, Telegram, SMTP email, test send |
| System | auto LED, CPU governor, deep health checks/self-heal, mDNS, PWA, local hostnames, IPv6 management listener, full EN/ZH UI switch |

### Screenshots

| Overview | Monitor |
| --- | --- |
| ![Overview](docs/images/dashboard.png) | ![Monitor](docs/images/monitor.png) |

| HID / DuckyScript | Proxy / mihomo |
| --- | --- |
| ![HID](docs/images/ducky.png) | ![Proxy](docs/images/proxy.png) |

### Architecture

```text
Browser / phone / PC
        │ HTTP 8080 / HTTPS 8443
        ▼
┌─────────────────────────────────────────────┐
│ ufiweb (Go, root systemd service)           │
│  ├─ embedded SolidJS SPA + REST + WebSocket │
│  ├─ USB gadget configfs (ADB/RNDIS/MSD/HID) │
│  ├─ NetworkManager / dnsmasq (usb0/AP/STA/4G)│
│  ├─ mihomo (proxy/TUN/redir/WireGuard)       │
│  └─ backup, OTA, audit, diagnostics, alerts  │
└─────────────────────────────────────────────┘
        │
        ├─ USB: usb0 192.168.68.1/16
        ├─ AP:  wlan0 192.168.4.1/24
        └─ uplink: Wi‑Fi STA / 4G wwan0
```

- **Backend**: Go, single binary, SPA embedded.
- **Frontend**: SolidJS 1.9 + Tailwind CSS 4 + Vite 7 + CodeMirror 6 + xterm.js.
- **Device OS**: Debian 11, systemd 247, NetworkManager, ModemManager, dnsmasq.
- **USB**: configfs directly; P0 = `ffs.adb + rndis`.

### Quick start

```bash
# 1. frontend
cd web
npm ci
npm run build
cd ..

# 2. backend (cross-compile for the device)
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o dist/ufiweb-arm64 ./cmd/ufiweb

# optional tools
go build -o dist/ufiweb-cli ./cmd/ufiweb-cli
go build -o dist/ufiweb-sign ./cmd/ufiweb-sign
```

Deploy:

```bash
scp dist/ufiweb-arm64 root@<device>:/usr/local/bin/ufiweb
ssh root@<device> 'chmod +x /usr/local/bin/ufiweb'
# install the needed units/scripts from deploy/
ssh root@<device> 'systemctl daemon-reload && systemctl enable --now ufiweb'
```

Default endpoints:

- USB: `http://192.168.68.1:8080`
- AP: `http://192.168.4.1:8080`
- HTTPS: `https://192.168.68.1:8443`
- Local names: `usb.ufiweb.lan` / `ap.ufiweb.lan`

First visit asks you to set an admin password (≥8 chars).

### OpenStick deployment

Tested on **UFI003 / MSM8916 + OpenStick Debian 11**. The host can be Windows (Git Bash/PowerShell + adb) or Linux.

#### 0. Prerequisites

- Bootable OpenStick Debian 11 with working ADB.
- Host `adb`; build host Go 1.22+ and Node.js 20/22+.
- Root shell on the device and working Debian repositories.

#### 1. Base packages

```bash
apt update
apt install -y network-manager dnsmasq modemmanager iptables iproute2 \
  ca-certificates wireguard-tools traceroute hostapd
```

`tun.ko` and `wireguard.ko` must exist in the device kernel (they do on this UFI003 image).

#### 2. USB management network

```bash
nmcli connection add type ethernet ifname usb0 con-name ufiweb-usb \
  ipv4.method shared ipv4.addresses 192.168.68.1/16 ipv6.method ignore autoconnect yes

adb push deploy/dnsmasq.conf /etc/dnsmasq.d/ufiweb-base.conf
adb push deploy/dnsmasq-local.conf /etc/dnsmasq.d/ufiweb-local.conf
adb push deploy/scripts/90-ufiweb-usb /etc/NetworkManager/dispatcher.d/90-ufiweb-usb
adb shell 'chmod +x /etc/NetworkManager/dispatcher.d/90-ufiweb-usb; systemctl restart dnsmasq'
adb push deploy/modules-load/ufiweb-net.conf /etc/modules-load.d/ufiweb-net.conf
adb shell 'modprobe tun; modprobe wireguard'
```

#### 3. Install binary, scripts and units

```bash
adb push dist/ufiweb-arm64 /usr/local/bin/ufiweb
adb shell 'chmod +x /usr/local/bin/ufiweb; mkdir -p /usr/local/lib/ufiweb /etc/ufiweb /var/lib/ufiweb'

for f in ap-ctl.sh net-bootstrap.sh failsafe-check.sh confirm-check.sh \
         usb-compose.sh adb-guard.sh ota-guard.sh; do
  adb push "deploy/scripts/$f" "/usr/local/lib/ufiweb/$f"
done
adb shell 'chmod +x /usr/local/lib/ufiweb/*'

for u in ufiweb.service ufiweb-gadget.service ufiweb-netboot.service \
         ufiweb-mihomo.service ufiweb-failsafe.service ufiweb-failsafe.timer \
         ufiweb-ota-guard.service ufiweb-ota-guard.timer; do
  adb push "deploy/systemd/$u" "/etc/systemd/system/$u"
done

adb shell 'mkdir -p /etc/systemd/system/mobian-usb-gadget.service.d'
adb push deploy/systemd/mobian-usb-gadget-ufiweb.conf \
  /etc/systemd/system/mobian-usb-gadget.service.d/ufiweb.conf

adb shell 'printf p0 > /etc/ufiweb/gadget.preset'
```

Install mihomo and a minimal config:

```bash
adb shell 'mkdir -p /usr/local/lib/ufiweb/bin /etc/ufiweb/mihomo'
adb push mihomo-linux-arm64 /usr/local/lib/ufiweb/bin/mihomo
adb shell 'chmod +x /usr/local/lib/ufiweb/bin/mihomo'
adb shell 'cat > /etc/ufiweb/mihomo/config.yaml <<EOF
mixed-port: 7890
external-controller: 127.0.0.1:9090
proxies: []
rules:
  - MATCH,DIRECT
EOF'
```

#### 4. Enable services

```bash
adb shell 'systemctl daemon-reload
systemctl enable ufiweb-gadget.service ufiweb-netboot.service ufiweb.service
systemctl enable --now ufiweb-failsafe.timer ufiweb-ota-guard.timer
systemctl enable --now ufiweb-mihomo.service
systemctl enable --now dnsmasq'
adb reboot
```

Do **not** enable `ufiweb-ap.service`; it is started on demand by netboot/watchdog.

After ~40 seconds:

- USB: `http://192.168.68.1:8080`
- No Wi‑Fi profile: AP `UFIWeb-xxxx` / `http://192.168.4.1:8080`
- Set the admin password on first visit.

#### 5. Upgrade and recovery

```bash
adb push dist/ufiweb-arm64 /usr/local/bin/ufiweb
adb shell 'chmod +x /usr/local/bin/ufiweb; systemctl restart ufiweb'
```

- UI upgrade: **System → Firmware**, supports SHA256/Ed25519 and auto rollback.
- USB preset change reboots the device; failsafe rolls back if no management request within 180 s.
- If the network is lost: `adb shell` first, then serial console or the physical Restart key. P0 always keeps ADB+RNDIS.

### Project layout

```text
cmd/ufiweb/         main service
cmd/ufiweb-cli/     API-token CLI
cmd/ufiweb-sign/    OTA signing tool
internal/           API, USB gadget, network, proxy, security, backup, audit
web/                SolidJS source (built assets embedded)
deploy/             systemd units, dnsmasq, scripts
docs/               design, verification, troubleshooting
```

### Security notes

- Management ports are restricted to loopback, `192.168.4.0/24` and `192.168.68.0/24` by default.
- PBKDF2 password hashing; TOTP with one-time recovery codes and replay protection.
- API tokens support `admin`/`readonly`, expiry and revocation.
- Upload your own TLS certificate; HTTPS sets `Secure` cookies and HSTS.
- OTA supports SHA256 and Ed25519 signatures; `ufiweb-ota-guard.timer` rolls back failed upgrades.
- Backups can be AES-256-GCM encrypted; full backups include Wi‑Fi credentials — store them safely.

### Known limitations

- SMS/USSD requires a SIM; the development device had none.
- Service Worker/PWA is rejected by browsers on self-signed HTTPS. Upload a trusted certificate or use `adb forward` and open `127.0.0.1:8080`.
- Captive Portal now returns 302 on the AP address with DHCP option 114; phone association should still be re-tested on site.
- USB preset switching reboots the device (about 40 s) due to the `ci_hdrc` limitation.
- Some features need device packages/modules: `tun.ko`, `wireguard.ko`, `wireguard-tools`, `traceroute`, `iproute2`.

### Docs

See the Chinese docs above; key entry points:

- [docs/DESIGN.md](docs/DESIGN.md)
- [docs/USB-SHARING.md](docs/USB-SHARING.md)
- [docs/PROXY.md](docs/PROXY.md)
- [docs/WIRELESS-REMOTE.md](docs/WIRELESS-REMOTE.md)
- [docs/DUCKYSCRIPT-3.0.md](docs/DUCKYSCRIPT-3.0.md)
- [docs/TERMINAL.md](docs/TERMINAL.md)
- [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md)

### License

MIT — see [LICENSE](LICENSE).
