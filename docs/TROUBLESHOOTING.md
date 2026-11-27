# 排障与恢复

## 设备不枚举 / `adb devices` 为空

1. 物理拔插 USB，给 UFI003 断电重启。
2. 开机后 mobian 的 gadget 应恢复 P0（`ffs.adb + rndis.rndis.1`，VID:PID `18d1:d001`）。
3. 仍为空：换 USB 口/带供电 Hub；本机 USB 组合切换依赖重启后的首次绑定，不要在无管理面时切 P4+。

## 切换后没有管理面

- 开机 `ufiweb-gadget.service` 若绑定失败，会删除 `/etc/ufiweb/gadget.preset` 并重启回 P0。
- 即使绑定成功，180 秒内没有已认证的 Web 请求，`ufiweb-gadget-confirm` 也会清除预设并重启回 P0。
- 手动恢复：

```bash
rm -f /etc/ufiweb/gadget.preset
systemctl reboot
```

## Web 打不开

```bash
adb devices
adb forward tcp:8080 tcp:8080
curl http://127.0.0.1:8080/api/health
```

- 无 WiFi 时设备会自动开热点：SSID `UFIWeb-<MAC后4位>`，密码首次随机生成（`/etc/ufiweb/ap.pass`，Wi-Fi 页可看二维码），地址 `http://192.168.4.1:8080`。
- AP 走 NetworkManager 回退（本机无 hostapd）：`nmcli con show ufiweb-ap`。

## 常用诊断

```bash
systemctl status ufiweb ufiweb-gadget ufiweb-netboot ufiweb-ap
journalctl -u ufiweb -f
cat /var/lib/ufiweb/state/apply.log
cat /var/lib/ufiweb/state/last-failure
cat /sys/class/udc/ci_hdrc.0/state
ls /sys/kernel/config/usb_gadget/g1/functions
```

## 组合预设

| 预设 | 内容 | 管理面 |
| --- | --- | --- |
| P0 | ADB + RNDIS | USB adb + 192.168.68.1 |
| P1 | ADB + U 盘 | USB adb |
| P2 | ADB + HID | USB adb |
| P3 | ADB + U 盘 + HID | USB adb |
| P4–P8 | 目标面（无 ADB） | 需 WiFi/AP |

切换：`ufiweb gadget set p3 && systemctl reboot`；回 P0：`ufiweb gadget reset && systemctl reboot`。

## mihomo

- 二进制：`/usr/local/lib/ufiweb/bin/mihomo`
- 配置：`/etc/ufiweb/mihomo/config.yaml`
- 手动：`systemctl restart ufiweb-mihomo`；开机自启：`systemctl enable ufiweb-mihomo`
