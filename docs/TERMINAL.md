# 终端管理设计（Web Shell / 日志 / 串口 / SSH）

> 目标：不装额外守护进程，在 UFIWeb 里直接管理设备终端；同时保留 SSH 作为 PC 侧入口。
> 关键约束：设备只有 382MB 内存、8080 单端口、管理面可能只有 2.4G 热点。

---

## 1. 范围

| 能力 | 说明 | 默认 |
| --- | --- | --- |
| **Web Shell** | 浏览器内 root `/bin/bash`，xterm.js 渲染 | 开（需登录 + 二次确认） |
| **CLI** | `ufiweb` 子命令，经 Unix socket 管理设备（SSH/串口可用） | 开 |
| **内核日志** | `journalctl -k -f` 只读流，排查启动/USB/4G | 开 |
| **串口控制台** | `/dev/ttyMSM0` 115200，看 bootloader/panic | 关（高级，独占） |
| **SSH** | 系统自带 `sshd`，仅公钥 | 关（UI 开关） |

不做：多用户、文件传输（用 U 盘/HTTP 上传）、X11 转发、Telnet。

---

## 2. 架构

```
浏览器 xterm.js
   │  WebSocket（binary=PTY 字节流；text=JSON 控制帧）
   ▼
ufiweb  /api/terminal/ws
   ├── PTY ── /bin/bash -l        （读写、resize、信号）
   ├── pipe ─ journalctl -k -f    （只读）
   └── tty ── /dev/ttyMSM0        （独占，需停 getty）
```

**为什么自研而不直接塞 `ttyd`/`gotty`：**

| 方案 | 问题 |
| --- | --- |
| ttyd（C，MIT） | 独立进程 + 独立端口/鉴权，和 UFIWeb 登录体系割裂；还要交叉编译 libwebsockets |
| gotty（Go） | 同上，且默认无鉴权 |
| **自研 WS+PTY** | 复用现有会话/CSRF/审计；Go 标准库 + `creack/pty`（MIT，~300 行）；省一个进程 |

若后续想省事，可把 ttyd 作为“备用终端”挂在 `/terminal/fallback`，但不是默认路径。

---

## 3. 鉴权与协议

### 3.1 Ticket 流程（避免 WS 的 CSRF/鉴权难题）

```
1) POST /api/terminal/ticket   （需登录 Cookie + CSRF Header）
   → {"ticket":"<32B hex>","expires_in":30}
2) new WebSocket("/api/terminal/ws?ticket=...")
   服务端校验：ticket 存在、未用过、未过期、绑定 session/IP、Origin 合法
3) 升级后立即作废 ticket；同一 ticket 不能重放
```

- ticket 存内存（`map[ticket]{session,ip,exp}`），单次使用，30s 过期。
- WebSocket 握手校验 `Origin` 必须是本机管理地址（`http://192.168.4.1:8080`、`http://192.168.68.1:8080`、`http://127.0.0.1:8080`）。
- 空闲 15 分钟自动断开（可配）；单用户最多 2 个会话。

### 3.2 帧格式

| 方向 | 类型 | 内容 |
| --- | --- | --- |
| S→C | binary | PTY 原始输出（UTF-8 字节） |
| S→C | text | `{"type":"meta","shell":"bash","cols":120,"rows":30}` |
| S→C | text | `{"type":"exit","code":0}` |
| C→S | binary | 键盘输入（含粘贴） |
| C→S | text | `{"type":"resize","cols":120,"rows":30}` |
| C→S | text | `{"type":"signal","name":"INT\|TERM\|KILL"}` |

- 心跳：WS ping/pong 30s；60s 无 pong 断开。
- 输出软限速 1MB/s（防 `yes`/`dmesg` 刷爆手机浏览器），超出丢帧并提示。

---

## 4. 后端实现要点

```go
// 伪代码
ptmx, err := pty.StartWithSize(exec.Command("/bin/bash", "-l"), &pty.Winsize{Rows: rows, Cols: cols})
cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}   // 独立进程组，方便整组回收
go io.Copy(wsBinaryWriter, ptmx)                        // 输出
go func() { for { ws.ReadMessage(); ... } }()           // 输入/控制
```

| 项 | 做法 |
| --- | --- |
| 环境 | `TERM=xterm-256color`、`LANG=C.UTF-8`、`HOME=/root` |
| resize | `pty.Setsize(ptmx, &pty.Winsize{...})`（TIOCSWINSZ） |
| 关闭 | 发 SIGHUP → 2s 后 SIGKILL；`cmd.Wait()` 回收；关闭 PTY |
| 僵尸 | 每会话独立 goroutine + context；页面关闭/超时都走同一 cleanup |
| 并发 | `sync.Mutex` 保护会话表；超过 2 个拒绝并提示 |
| 日志 | 记录开始/结束/来源 IP/时长；可选 asciinema 格式录屏（默认关） |
| 兜底 | 若 `bash` 启动失败，回退 `/bin/sh` |

---

## 5. 前端

- `@xterm/xterm` + `@xterm/addon-fit` + `@xterm/addon-web-links`（MIT，gzip 约 250KB）。
- 暗色主题、等宽字体、滚动缓冲 5000 行。
- 移动端专用按键条：`Esc` `Tab` `Ctrl` `Alt` `↑ ↓ ← →` `|` `-` `/` `~` `Enter`；长按 `Ctrl` 再点字母 = 组合键。
- 选中即复制；`Ctrl+Shift+V`/长按粘贴；禁止浏览器右键菜单干扰。
- 断线：显示「已断开，重连」按钮（新 ticket，新 shell；不保留会话）。
- 多标签：`Shell` / `内核日志` / `串口`（串口需二次确认）。
- 页面切后台自动降低渲染频率，避免手机耗电。

---

## 6. 串口控制台（高级）

- 设备：`/dev/ttyMSM0`，115200 8N1；当前被 `serial-getty@ttyMSM0.service` 占用。
- 打开流程：
  1. 用户确认（提示会短暂中断串口登录）。
  2. `systemctl stop serial-getty@ttyMSM0`。
  3. 以 raw 模式打开 `/dev/ttyMSM0`，双向转发。
  4. 关闭/超时 30s 无操作 → 关闭 fd → `systemctl start serial-getty@ttyMSM0`。
- 全局独占锁：同一时刻只允许一个串口会话。
- 只读模式：仅显示（适合看 bootloader 输出），不写。
- 用途：USB/网络全挂时看 kernel panic、lk2nd 日志；日常不建议开。

---

## 7. SSH（可选）

默认关闭；UI 开关后：

```ini
# /etc/ssh/sshd_config.d/99-ufiweb.conf
PermitRootLogin prohibit-password
PasswordAuthentication no
KbdInteractiveAuthentication no
MaxAuthTries 3
ClientAliveInterval 60
```

- 公钥管理：UI 上传/删除 `/root/.ssh/authorized_keys`，显示 SHA256 指纹。
- 首次开启时若缺 host key：`ssh-keygen -A`。
- 端口 22；防火墙只放行 `wlan0/usb0`（与 8080 同策略）。
- UI 显示连接串：`ssh root@192.168.4.1`。

---

## 8. 安全

| 风险 | 对策 |
| --- | --- |
| 终端 = root shell | 打开前二次验证（密码；可选 TOTP）；默认密码未改时**禁止**开终端 |
| WS CSRF | 一次性 ticket + Origin 校验 + 登录 Cookie |
| 会话劫持 | HttpOnly/SameSite=Strict；改密即失效；空闲超时 |
| 爆破 | 登录指数退避 + 5 次锁 5 分钟；SSH `MaxAuthTries 3` |
| 暴露面 | 只监听 `lo/wlan0/usb0`；`wwan0` DROP；AP 默认密码强制改 |
| 审计 | `audit.jsonl` 记录终端开始/结束/IP/时长；录屏可选（默认关） |
| 资源 | 最多 2 会话；单会话内存上限 64MB；输出限速 |

> 提示：Web 终端和 HID 注入一样属于高敏感能力，UI 上要有明显警告，且默认不自动打开。

---

## 9. 测试

| 项 | 方法 |
| --- | --- |
| 基本 | 打开 shell → `uname -a` / `top` / `vim` 正常；中文不乱码 |
| resize | 手机横竖屏、窗口拖动后 `stty size` 跟随 |
| 组合键 | Ctrl+C、Ctrl+D、Tab 补全、方向键历史 |
| 粘贴 | 多行粘贴不丢字符；大段文本限速 |
| 异常 | 断网/关页/超时后进程被回收（`ps` 无残留 bash） |
| 并发 | 第 3 个会话被拒绝 |
| 串口 | 打开时 getty 停止、关闭后恢复；只读模式不写入 |
| 安全 | 无 ticket / 过期 ticket / 重放 ticket / 错误 Origin 全部拒绝 |

---

## 10. 里程碑

| 阶段 | 内容 | 工期 |
| --- | --- | --- |
| T1 | WS+PTY、xterm.js、ticket 鉴权、resize、断线提示 | 2 天 |
| T2 | 内核日志、移动端按键条、会话上限/超时/审计 | 1 天 |
| T3 | 串口控制台（含 getty 恢复）、SSH 开关与公钥管理 | 1.5 天 |
| T4 | CLI 子命令 + Unix socket 控制面 | 0.5 天 |

---

## 11. 命令行管理（`ufiweb` CLI）

同一个二进制两种角色：

```bash
ufiweb serve --config /etc/ufiweb/config.yaml   # systemd 守护进程
ufiweb status                                    # 终端侧的 CLI 客户端
```

- 通道：Unix socket `/run/ufiweb/control.sock`（`0600`，仅 root）；HTTP 挂了也能用。
- 认证：socket 文件权限即认证（root/物理访问）；所有动作进 audit 日志。
- 输出：默认人类可读表格；`-o json` 供脚本。

| 命令 | 作用 |
| --- | --- |
| `ufiweb status` | 组合/网络/代理/终端 总览 |
| `ufiweb usb list` / `usb apply p4 [--prev p0]` / `usb off` | USB 组合 |
| `ufiweb storage images` / `image create <name> <MB>` / `export <name>` / `unexport <name>` | U 盘 |
| `ufiweb ducky validate <file>` / `run <file>` / `stop` | 键鼠脚本 |
| `ufiweb wifi scan` / `connect <ssid> --pass ...` / `ap on\|off` | Wi-Fi |
| `ufiweb cellular status` / `apn list\|set` | 4G |
| `ufiweb proxy status` / `reload` / `sub update` | 代理 |
| `ufiweb net diag [--ping 1.1.1.1]` | 诊断 |
| `ufiweb log [-f] [-u unit]` | 日志 |
| `ufiweb reboot` / `factory-reset` | 系统 |

> 设计原则：Web、CLI、SSH 共用同一套业务层与审计；任一路径失效，另外两条仍能救场。
