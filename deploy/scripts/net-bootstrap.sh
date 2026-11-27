#!/bin/bash
# =============================================================================
# UFIWeb 网络引导：有已保存的 Wi-Fi 就连 STA；没有/连不上就起兜底热点
# 由 ufiweb-netboot.service 在开机时执行（独立于 Go 主程序）
# =============================================================================
set -u

RUN=/run/ufiweb
mkdir -p "$RUN"

log() { logger -t ufiweb-netboot "$*" 2>/dev/null || true; echo "[netboot] $*" >&2; }

# 手动禁用兜底热点（可选）
if [ -f /etc/ufiweb/ap.disabled ]; then
    log "AP fallback disabled by /etc/ufiweb/ap.disabled"
    exit 0
fi

# 等 wlan0 出现
for _ in $(seq 1 20); do
    [ -e /sys/class/net/wlan0 ] && break
    sleep 0.5
done
if [ ! -e /sys/class/net/wlan0 ]; then
    log "no wlan0, skip"
    exit 0
fi

# 找 autoconnect 的 STA 配置
sta=$(nmcli -t -f NAME,TYPE,AUTOCONNECT connection show 2>/dev/null \
      | awk -F: '$2=="802-11-wireless" && $3=="yes" {print $1; exit}')

if [ -n "$sta" ]; then
    log "found STA profile: $sta; waiting up to 25s"
    for _ in $(seq 1 25); do
        st=$(nmcli -t -f GENERAL.STATE device show wlan0 2>/dev/null | cut -d: -f2)
        case "$st" in
            *100*) log "STA connected"; echo sta > "$RUN/net-mode"; exit 0 ;;
        esac
        sleep 1
    done
    log "STA '$sta' failed to connect"
fi

log "starting fallback AP (192.168.4.1)"
if systemctl start ufiweb-ap.service; then
    log "AP ready"
else
    log "AP failed; USB/adb management still available"
    exit 1
fi
