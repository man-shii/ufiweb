# 无线接入、WireGuard 转发与远程 SSH

## 先说硬件结论：USB 口不能模拟“真实 Wi‑Fi 网卡”

本机实测：

- 只有 `ci_hdrc.0` 一个 **UDC**，没有 USB Host/OTG role，不能外接并直通 Wi‑Fi 芯片；
- configfs 只能暴露 `ffs/rndis/ecm/mass_storage/hid` 等标准功能，没有 802.11 的 USB WLAN 协议；
- Windows 要把设备当成 Wi‑Fi 网卡，需要厂商 USB Wi‑Fi 固件协议 + 匹配的 Windows 驱动（NDIS Native 802.11），不可能靠 gadget 伪造。

所以“Windows 出现 Wi‑Fi 图标/列表、可正常上网”的可行做法是：

> **设备开热点，Windows 用自带无线网卡连接这个热点。**
> Windows 侧看到的是标准 Wi‑Fi 网络（SSID/信号/图标），流量经设备转发。

已实测：Windows `WLAN 2` 连接 `UFIWeb-2CDB`，DHCP 获得 `192.168.4.64`，`http://192.168.4.1:8080` 可达。

## WireGuard 转发

代理页新增 **WireGuard** tab：

- 服务器地址/端口、本机私钥、对端公钥、PSK、本机地址、MTU；
- 生成密钥按钮（X25519，base64）；
- 模式 `rule/global` 与规则文本（每行一条 mihomo 规则，默认 `MATCH,UFIWeb-WG`）；
- 「接管热点」：对 `wlan0` 下游 TCP 与 DNS 做 REDIRECT 到 mihomo `redir-port 7892` / DNS 1053，规则命中后走 WireGuard 出站。

实现方式：mihomo 原生 `type: wireguard` 出站，不依赖内核 `wireguard` 模块（本机无该模块）。

- 启用前自动备份原 `config.yaml`，关闭时恢复，避免残留坏规则；
- 已验证：配置被 mihomo 接受，`/proxies` 出现 `ufiweb-wg` 与 `UFIWeb-WG` 分组；关闭后恢复 `MATCH,DIRECT`，controller/7890 正常。
- **未验证真实握手/流量**：没有可用的 WireGuard 服务端与密钥。填好服务器后可测 `proxies/ufiweb-wg/delay` 或从热点客户端访问外网。

## 反向 SSH 远程控制

远程页字段：服务器、SSH 端口、用户、远程端口、本地 Web 端口、绑定地址、启用。

- 自动生成 `/etc/ufiweb/remote/id_ed25519`，页面展示公钥；
- `ufiweb-remote.service` 运行 `ssh -N -R <bind>:<remote>:127.0.0.1:<local>`，`Restart=always`；
- 服务器需把公钥加入 `authorized_keys`；要绑 `0.0.0.0` 需 `GatewayPorts yes`。

已实测（自连本机 sshd）：启用后 `127.0.0.1:18080` 监听，服务 active；关闭后端口释放。真实公网服务器只需替换 host/user 与把公钥加入服务器。

## 限制

- 热点由 NetworkManager AP 回退实现（本机无 hostapd），吞吐/兼容性一般；
- 热点客户端走 WireGuard 依赖服务端 AllowedIPs/NAT 配置；
- `WAIT_FOR_CAPS` 等 Ducky HID OUT 功能与本主题无关，仍受端点限制。
