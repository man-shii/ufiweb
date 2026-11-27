# USB 共享、WiFi/4G 上行与监控

## 目标结构

```
Windows ── USB RNDIS ──> usb0 192.168.68.1/16
                              │  DHCP/DNS/NAT
                              ▼
                    wlan0 STA（WiFi 上行）或 wwan0（4G）
```

- Windows 把设备识别为 **Remote NDIS based Internet Sharing Device**，自动获得 `192.168.68.x`，网关/DNS 为 `192.168.68.1`。
- 设备用 WiFi STA 或 4G 做上行，`usb0` 客户端通过 NAT 共享上网。
- 设备侧提供监控页、Web/终端与反向 SSH 远程。

## RNDIS 枚举修复（关键）

本机内核 `rndis` 函数默认描述符是 **02/06/00（CDC ECM）**，Windows 不认。修复：

- configfs 写入 `class=e0 / subclass=01 / protocol=03`（注意该属性按十六进制解析，不能写 `0xE0`）；
- 增加 Microsoft OS 描述符 `os_desc/interface.rndis/compatible_id=RNDIS`、`sub_compatible_id=5162001`；
- P0 使用复合 ID `05C6:9018`（Windows INF 按 `MI_01/MI_02` 绑定 ADB，不再被 `18D1:D001 SingleAdb` 整设备驱动盖住）。

结果（实测）：

- Windows 出现 `以太网 3`，描述 `Remote NDIS based Internet Sharing Device`，无 Code 28；
- DHCP 获得 `192.168.68.100`，ping `192.168.68.1` 通，`http://192.168.68.1:8080` 可达；
- 主机默认路由 metric 75，低于以太网 25，不会抢主机上网。

## DHCP/DNS

`dnsmasq` 同时服务 `wlan0` 和 `usb0`：

`/etc/dnsmasq.conf`：

```ini
listen-address=127.0.0.1,192.168.4.1,192.168.68.1
dhcp-range=192.168.68.10,192.168.68.254,12h
```

`/etc/dnsmasq.d/ufiweb-ap.conf` **不再写全局 `dhcp-option=3/6`**，否则 USB 客户端会拿到 `192.168.4.1` 的错误网关：

```ini
interface=wlan0
dhcp-range=192.168.4.10,192.168.4.100,255.255.255.0,12h
```

dnsmasq 会按接口自动下发本接口地址作为网关/DNS。

## 上行

- **WiFi**：Wi‑Fi 页勾选「作为上行」，先停热点再 `nmcli device wifi connect`；失败自动恢复热点（实测无效 SSID 会回到 `ufiweb-ap` / `192.168.4.1`）。单射频不能 AP+STA 同时。
- **4G**：4G 页/ModemManager，`wwan0`；当前无 SIM，只验证到 `sim-missing` 错误路径。
- NAT：`net.ipv4.ip_forward=1`，`POSTROUTING -s 192.168.0.0/16 -j MASQUERADE`。
- NetworkManager 的 AP 共享会留下 `FORWARD -o wlan0 -j REJECT`，会挡在 usb0 之前；设备启动/上行成功时调用 `EnsureSharing()`：
  - 在 `FORWARD` 最前面插入 `-i usb0 ACCEPT`、`-o usb0 RELATED,ESTABLISHED ACCEPT`；
  - 确保 `192.168.0.0/16` MASQUERADE。

## 实测（Example-WiFi）

- 设备 STA：`Example-WiFi`，IP `10.0.0.2`，默认路由 `10.0.0.1`，`ping 223.5.5.5` 通；
- Windows USB：`192.168.68.100`；
- 强制走 USB 源地址：`ping -S 192.168.68.100 223.5.5.5` 通；
- `curl --interface 192.168.68.100 https://www.baidu.com` → **200**；
- `nslookup www.baidu.com 192.168.68.1` 可解析；
- 重启后 WiFi 自动连回，NAT/放行规则自动恢复；Windows 偶尔需 `ipconfig /renew "以太网 3"` 重新拿 DHCP。

## 监控

`GET /api/monitor` + 监控页（3 秒刷新）：

- 上行接口/网关、WiFi 状态、4G 运营商/信号；
- `usb0/wlan0/wwan0` IP、累计流量、实时速率；
- DHCP 租约 + ARP 客户端（按 `192.168.68.x→usb0`、`192.168.4.x→wlan0` 归属，去重 MAC、忽略 169.254）；
- conntrack 数量与 Top 连接。

## 远程

- USB/热点均可访问 `http://192.168.68.1:8080` 或 `http://192.168.4.1:8080`；
- 反向 SSH 页配置服务器/端口/公钥，设备主动建立隧道；
- 终端、键鼠、代理页均可在远程使用。

## 限制

- 4G 未实测：当前无 SIM。
- 设备冷启动后 Windows 可能保留旧 DHCP 状态，执行 `ipconfig /renew "以太网 3"` 即可。
- Windows 会收到 USB 默认路由；设备无上行时会回退到其它网卡（实测以太网 metric 更低）。
- 单射频：WiFi 上行时热点关闭；需要热点管理时通过 USB/SSH 打开。
