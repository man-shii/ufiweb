# 高级增强（第三批）

## 已实现并验证

| 项 | 说明 | 验证 |
| --- | --- | --- |
| TOTP 防重放 | 记录已用 30 秒 counter，重复码拒绝 | 同码第二次登录返回 `totp code reused` |
| 会话空闲超时 | 30 分钟无 API 活动失效，绝对 12 小时 | 代码路径；会话列表/踢出已验证 |
| 恢复码重生成 | `/api/auth/totp/recovery`，旧码全失效 | 生成 8 个新码 |
| 多上行健康切换 | ICMP 健康检查，失败重连 WiFi，仍无上行回退 AP | `uplink.healthy=true`，看门狗运行 |
| 客户端 QoS | hashlimit 包速率限速（内核无 HTB/TBF） | 100 kbps 限速实测下载降到约 2.4 KB/s |
| 加密备份 | AES-256-GCM + PBKDF2；加密导出/导入 | 5.5KB `.enc` 导出并成功恢复 |
| OTA 签名 | Ed25519，`/etc/ufiweb/ota.pub` 存在时强制校验 | 错误签名拒绝，正确签名升级成功 |
| OTA 自动回滚 | `ufiweb-ota-guard.timer` 健康检查失败 90 秒后回滚 `.old` | pending 标记可被健康检查清除 |
| API Token | Bearer token，SHA256 存储，仅显示一次 | CLI 带 token 访问 `/api/health` 200 |
| CLI | `ufiweb-cli -url -token -path` | 同上 |
| 告警外发 | Webhook + Telegram，5 分钟去重 | 配置读写验证 |
| AP 客户端隔离 | `UFIWEB_ISO` 阻断同接口互访 | iptables 规则生成/清除 |
| 订阅自动刷新 | 按小时重试，记录 last_ok/last_error | 404 订阅返回 last_error |
| 流量图表 | 监控页吞吐趋势 + 采样表 | UI 回归通过 |
| 性能模式 | CPU governor 切换并持久化 | performance ↔ schedutil 实测 |
| 构建元数据 | 版本/commit/buildTime，health 返回 | `0.2.0 (local)` |
| 审计过滤 | `/api/audit?event=&q=` | 代码路径 |
| 套餐强制断网 | 到期/到量注入 `UFIWEB_QUOTA` 阻断转发，管理面保留 | 伪造 0.5GB/0.1GB 后 USB 访问 000，关闭后恢复 200 |
| TLS 证书上传 | `/api/tls` 上传 PEM 证书/私钥，服务重启 | 上传现有证书成功，HTTPS 200 |
| 深度健康 | `/api/health?deep=1` 检查 dnsmasq/mihomo/usb0/tun | 四项均 true |
| TUN | 加载 tun.ko，mihomo TUN 接口 `Meta` | `Meta` UP，198.18.0.1/30 |
| WireGuard 服务端 | wg0 51820，peer/allowed-ips，NAT 可选 | wg1 环回握手，ping 10.66.66.1 成功 |
| 本地域名 | `usb.ufiweb.lan` / `ap.ufiweb.lan` | `nslookup` 解析成功 |
| 备份权限 | zip 保留 mode，恢复 chmod | 755 脚本恢复后仍为 755 |
| 完整备份 | `?full=1` 额外打包 NetworkManager/dnsmasq | zip 内含 5 个 `.nmconnection` |
| Token 权限/过期 | admin/readonly、过期时间、列表脱敏 | readonly 写 401；过期 token 401 |
| OpenAPI | `/api/openapi.json` | 返回 0.3.0 与路径表 |
| 告警测试 | SMTP/Telegram/Webhook + `/api/alerts/test` | 本地 Webhook 测试 `ok:true` |
| 健康自愈 | 每 60 秒检查并重启 dnsmasq/mihomo | 代码路径 |
| 长周期历史 | 采样保留 7 天，UI 6h/24h/3d/7d | UI 通过 |
| Ducky cron UI | 自动运行卡增加 5 段 cron 输入 | 类型检查通过 |
| Captive 自动弹窗 | AP 启动下发 DNS + DHCP 114 门户选项 | 脚本语法通过 |
| 每客户端配额 | 累计用量持久化，到量自动 MAC 封禁 | 0.001GB 配额触发 000，重置后 200 |
| 透明代理替代 | mihomo redir-port + iptables REDIRECT | 规则生成、7891 监听、redir-port 写入 |
| 代理延迟历史 | `/api/proxy/latency` 调 mihomo delay 并留存 | GET/POST 返回 items |
| mDNS | `ufiweb.local`/`usb.`/`ap.` 组播 A 记录 | 单播查询返回两条 A 记录 192.168.68.1/192.168.4.1 |
| PWA 排队 | 前端 localStorage 队列，恢复 online 后自动重放 | 离线改 governor 入队 1 条，恢复后 governor=performance，队列清零 |
| Captive Portal | `/portal` 落地页，`/generate_204`、`/hotspot-detect.html` | `/portal` 200；AP 关闭时 204 |
| PWA 离线 | SW 预缓存壳/离线页，导航 network-first 回退 | localhost 下 SW ready，缓存 5 个核心资源；离线打开显示 UFIWeb |
| 主题切换 | 浅色/深色，localStorage 持久化 | 切换后 `html.light` 生效 |
| 语言切换 | 导航/标题中英切换，localStorage 持久化 | 导航显示 Overview/Monitor/... |
| LICENSE/CI | MIT + GitHub Actions | 文件存在 |

## 性能相关

- 接口/4G/WiFi/配额查询增加 10–30 秒缓存，降低每 3 秒轮询的 `mmcli/nmcli` 调用。
- 流量历史独立后台采样，不依赖浏览器。
- QoS 使用 hashlimit（该内核无 HTB/TBF 模块），以丢包限速而非队列整形。
- 日志上限 50MB，避免 flash 写满。

## 仍未完成

- 完整页面内容 i18n（当前导航/标题中英切换，正文仍为中文）。
- PWA 在自签 HTTPS 下会被浏览器拒绝注册 SW；需上传受信任证书（系统页 TLS 证书）或通过 `adb forward` 用 `127.0.0.1:8080` 访问。
- 4G 短信/USSD 仍需插卡实测。
- TUN 模块已加载；mihomo TUN 接口名为 `Meta`（不是 `tun0`）。
- WireGuard 服务端已实现：`wg0` + 51820 + peer，环回 wg1 握手 ping 10.66.66.1 成功。
- mDNS 已实现并完成单播验证；avahi 未安装。
- PWA 离线写队列已改为前端 localStorage 队列；Service Worker 内旧的 IndexedDB 队列不再用于写入。
- mDNS 单播查询已验证；多播在宿主机网络未收到响应，建议手机侧复测。
- Captive 302 已用 localhost 验证；AP 地址 `192.168.4.1:8080` 从设备自身访问超时，未完成手机实连验证。
- 每客户端配额是“按 MAC 累计 + 封禁”，不含独立限速策略。
- 完整正文 i18n 未实现。
- QoS 因内核无 HTB/TBF，使用 hashlimit 丢包限速，不是队列整形。
- AP 隔离为 IP 层规则，L2 桥接隔离不保证。

## UI 全量验证（本轮）

- 11 个导航页全部打开，无 pageerror/console error。
- Ducky 校验提示“语法通过”，运行在无 HID 时正确报错。
- Wi-Fi 扫描返回附近网络。
- Tools Ping/Traceroute 有输出；备份/诊断下载成功。
- System Token 创建、告警测试、性能模式、TLS 卡片正常。
- TUN 开关 API 200；WireGuard 服务端 wg0 创建/peer/ping 通过。
- 未执行会重启设备的 USB 预设切换；4G 无 SIM；Captive 手机实连未做。
