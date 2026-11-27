#!/bin/bash
# =============================================================================
# UFIWeb 回滚守护（独立于主程序，由 systemd timer 每 5s 调用）
#
# 协议：ufiweb 在切换 USB 组合前写 /run/ufiweb/pending.json：
#   {"prev":"p0","next":"p4","deadline":1730000000,"started":1730000000}
# 成功则删除该文件；若超过 deadline 仍存在（主程序崩溃/卡死/绑定失败未回滚），
# 本脚本强制回到 prev 组合，保证管理通道（adb）回来。
# =============================================================================
set -u

PENDING=${UFIWEB_PENDING:-/run/ufiweb/pending.json}
LIB=${UFIWEB_LIB:-/usr/local/lib/ufiweb}
LOG_TAG=ufiweb-failsafe

[ -f "$PENDING" ] || exit 0

deadline=$(sed -n 's/.*"deadline"[[:space:]]*:[[:space:]]*\([0-9]\{1,\}\).*/\1/p' "$PENDING")
prev=$(sed -n 's/.*"prev"[[:space:]]*:[[:space:]]*"\([a-z0-9]\{1,\}\)".*/\1/p' "$PENDING")
now=$(date +%s)

if [ -z "$deadline" ] || [ "$now" -lt "$deadline" ]; then
    exit 0
fi

[ -n "$prev" ] || prev=p0
logger -t "$LOG_TAG" "切换超时（deadline=$deadline now=$now），回滚到 $prev"

if "$LIB/usb-compose.sh" apply "$prev"; then
    logger -t "$LOG_TAG" "回滚成功：$prev"
    rm -f "$PENDING"
    # 红灯常亮提示发生过回滚；主程序启动后会改成正常状态
    echo 1 > /sys/class/leds/red:os/brightness 2>/dev/null || true
else
    logger -t "$LOG_TAG" "回滚失败！请长按 Restart 键或使用串口 ttyMSM0"
    # 保留 pending，下个周期再试
fi
