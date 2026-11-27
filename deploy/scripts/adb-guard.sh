#!/bin/bash
# =============================================================================
# adb-guard：切换 USB 组合前的保险丝
# 用法（由 systemd-run 在后台启动）：
#   systemd-run --on-active=75 --unit=adb-guard /usr/local/lib/ufiweb/adb-guard.sh
# 若 75s 后 UDC 未 configured 或 adbd 不在，直接重启设备，靠开机脚本恢复 P0。
# =============================================================================
set -u
DELAY=${1:-75}
sleep "$DELAY"

state=$(cat /sys/class/udc/ci_hdrc.0/state 2>/dev/null || echo missing)
adb_ok=1
pgrep -x adbd >/dev/null 2>&1 || adb_ok=0

if [ "$state" != "configured" ] || [ "$adb_ok" != "1" ]; then
    logger -t ufiweb-guard "unhealthy: udc=$state adbd=$adb_ok -> reboot"
    /usr/bin/systemctl reboot
else
    logger -t ufiweb-guard "healthy: udc=$state"
fi
