# 代理运行时（mihomo / Clash Meta）

本机内置 **mihomo v1.19.34**（Clash Meta 内核），代理页不再只是 YAML 编辑器，而是完整的运行时管理界面。sing-box 未内置；按需求「clash 或 sing-box」选择了 Clash 系。

## 配置

- 文件：`/etc/ufiweb/mihomo/config.yaml`
- 服务：`ufiweb-mihomo.service`
- 控制器：`external-controller: 127.0.0.1:9090`（保存配置时自动补齐；已存在 controller/secret 时不会重复插入）
- 端口：`mixed-port: 7890`

## 后端 API

| 方法 | 路径 | 功能 |
| --- | --- | --- |
| GET | `/api/proxy/overview` | 版本、运行配置、流量、连接数 |
| GET | `/api/proxy/proxies` | 节点/分组 |
| POST | `/api/proxy/proxies/select` | 选择分组节点 |
| POST | `/api/proxy/proxies/delay` | 延迟测试 |
| GET | `/api/proxy/rules` | 规则列表 |
| GET/DELETE | `/api/proxy/connections[/id]` | 活动连接 / 关闭 |
| GET/PATCH | `/api/proxy/runtime` | 读取/修改 mode、mixed-port、allow-lan 等 |
| GET | `/api/proxy/providers` | 代理提供者/订阅 |
| POST | `/api/proxy/providers` | 更新订阅 / 健康检查 |
| GET | `/api/proxy/logs?level=` | 最近日志（采样 2 秒） |
| GET | `/api/proxy/dns?name=` | DNS 查询 |
| GET/POST | `/api/proxy/config` | YAML 读取/保存（自动补控制器） |
| POST | `/api/proxy/reload` | 重载服务 |

## 前端

代理页 tabs：**概览 / 节点 / 规则 / 连接 / 日志 / 配置**。

- 概览：版本、模式、mixed-port、allow-lan、上下行、连接数；运行时切模式/端口/局域网。
- 节点：分组与当前选择、节点切换、单节点延迟。
- 规则：type / payload / proxy。
- 连接：目标、链路、单条关闭、全部关闭。
- 日志：采样显示。
- 配置：完整 YAML 编辑、保存并重启。

## 实测

- `overview` 返回 `v1.19.34`；
- 保存带 `secret: "abc"` 的配置后控制器仍可认证访问，`mixed-port` 切到 7891；随后恢复 7890/secret 空；
- `proxies` 含 `COMPATIBLE/GLOBAL/DIRECT/PASS/...`；
- `runtime` PATCH `mode=global` 后读回 `global`，再切回 `rule`；
- `proxies/select` 选择 `GLOBAL → DIRECT` 成功；
- `providers` 返回 `default`；
- `logs` 无日志时返回空数组而非报错；
- UI 六个 tab 均渲染无 JS 报错。

## WireGuard

代理页「WireGuard」tab 使用 mihomo 原生 wireguard 出站（不依赖内核模块）：

- 服务器/端口、私钥、对端公钥、PSK、本机地址、MTU；
- `rule/global` 模式与规则文本；
- 勾选「接管热点」后，对 `wlan0` 下游 TCP/DNS 做 REDIRECT；
- 启用前备份原配置，关闭时恢复。

已验证配置被 mihomo 接受并出现 `ufiweb-wg` 代理/分组；真实握手需要可用的 WireGuard 服务端。

## 限制

- 控制器只监听 `127.0.0.1`，由本机 daemon 代理，不直接暴露到局域网。
- TUN 模式未在设备上开启验证（会改路由）；需要时可编辑 YAML 后重载。
- 订阅更新/延迟测试依赖外网与节点可用性，当前设备无 SIM 时只能验证接口链路。
