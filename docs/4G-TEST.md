# 4G 验证清单（无 SIM 时未执行）

当前设备 ModemManager 一直返回 `sim-missing`，因此 4G 只验证了：

- `GET /api/cellular/status` → `state=failed, reason=sim-missing, sim=false`；
- `POST /api/cellular/apn` 保存 APN 成功；
- `POST /api/cellular/connect` → 409「SIM 未插入或未识别，无法拨号」。

## 插卡后一键脚本

```bash
adb push tools/test-4g.sh /usr/local/lib/ufiweb/test-4g.sh
adb shell 'chmod +x /usr/local/lib/ufiweb/test-4g.sh; /usr/local/lib/ufiweb/test-4g.sh internet'
```

脚本会依次检查：Modem 状态、SIM、注册、APN、`--simple-connect`、`wwan0`、默认路由、`ping 1.1.1.1`，最后断开。

## 通过标准

- `mmcli -m 0 -K` 中 `modem.sim.path` 非空；
- `registration-state: home/roaming`；
- `wwan0` 拿到运营商 IP；
- `ping -c1 1.1.1.1` 成功；
- Web 的「4G」页显示已注册/信号，`POST /api/cellular/connect` 返回 `ok`；
- 断开后 `wwan0` 回落，路由清理。

## 若失败

1. `journalctl -u ModemManager -n 100`；
2. `mmcli -m 0 --signal-get`、`mmcli -m 0 --3gpp-register-home`；
3. 确认 APN 与运营商匹配（B1/B3/B5/B8）；
4. 部分卡需要 PIN：`mmcli -m 0 --pin=1234`。

ip_forward 已为 1；NAT/代理联动可在 4G 通了之后用「路由」页再测。
