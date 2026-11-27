#!/bin/bash
# =============================================================================
# UFIWeb 兜底热点控制：start / stop
# 首选 hostapd（随包），失败回退 NetworkManager AP 模式
# 默认网段 192.168.4.1/24，SSID=UFIWeb-<MAC后4位>，密码见 /etc/ufiweb/ap.pass
# =============================================================================
set -u

RUN=/run/ufiweb
ETC=/etc/ufiweb
WLAN=wlan0
IP=192.168.4.1
MASK=255.255.255.0
HOSTAPD=${HOSTAPD_BIN:-/usr/local/lib/ufiweb/bin/hostapd}
[ -x "$HOSTAPD" ] || HOSTAPD=/usr/sbin/hostapd
DNSMASQ=/usr/sbin/dnsmasq
mkdir -p "$RUN" "$ETC"

log() { logger -t ufiweb-ap "$*" 2>/dev/null || true; echo "[ap] $*" >&2; }

default_ssid() {
    local mac
    mac=$(tr -d ':\n' < "/sys/class/net/$WLAN/address" 2>/dev/null | tail -c 4)
    [ -n "$mac" ] && echo "UFIWeb-${mac^^}" || echo "UFIWeb-0000"
}

get_pass() {
    if [ ! -s "$ETC/ap.pass" ]; then
        # 首次生成随机 12 位密码；UI 通过 /api/wifi/ap 读取并展示二维码
        pass=$(tr -dc 'A-Za-z2-9' < /dev/urandom | head -c 12)
        printf '%s\n' "$pass" > "$ETC/ap.pass"
        chmod 600 "$ETC/ap.pass"
    fi
    head -n1 "$ETC/ap.pass"
}

start() {
    if [ -f "$RUN/hostapd.pid" ] && kill -0 "$(cat "$RUN/hostapd.pid")" 2>/dev/null; then
        log "already running"; return 0
    fi
    [ -e "/sys/class/net/$WLAN" ] || { log "no $WLAN"; return 1; }

    local ssid pass
    ssid=$(cat "$ETC/ap.ssid" 2>/dev/null)
    if [ -z "$ssid" ]; then
        ssid=$(default_ssid)
        echo "$ssid" > "$ETC/ap.ssid"
    fi
    pass=$(get_pass)

    rfkill unblock wifi 2>/dev/null || true
    # 避免 NM 抢 wlan0
    nmcli device set "$WLAN" managed no >/dev/null 2>&1 || true
    ifconfig "$WLAN" up || { log "ifconfig up failed"; return 1; }

    cat > "$RUN/hostapd.conf" <<EOF
interface=$WLAN
driver=nl80211
ssid=$ssid
hw_mode=g
channel=${AP_CHANNEL:-6}
ieee80211n=1
wmm_enabled=1
auth_algs=1
wpa=2
wpa_passphrase=$pass
wpa_key_mgmt=WPA-PSK
rsn_pairwise=CCMP
country_code=${AP_COUNTRY:-CN}
EOF
    chmod 600 "$RUN/hostapd.conf"

    if "$HOSTAPD" -B -P "$RUN/hostapd.pid" "$RUN/hostapd.conf"; then
        log "hostapd up (ssid=$ssid)"
        ifconfig "$WLAN" "$IP" netmask "$MASK" up || true
        # 系统 dnsmasq 已占用 DHCP 端口，给它追加 wlan0 作用域
        cat > /etc/dnsmasq.d/ufiweb-ap.conf <<EOF
interface=$WLAN
dhcp-range=192.168.4.10,192.168.4.100,255.255.255.0,12h
dhcp-option=3,$IP
dhcp-option=6,$IP
dhcp-option=114,http://192.168.4.1/portal
address=/connectivitycheck.gstatic.com/192.168.4.1
address=/clients3.google.com/192.168.4.1
address=/captive.apple.com/192.168.4.1
address=/detectportal.firefox.com/192.168.4.1
address=/connectivitycheck.gstatic.com/192.168.4.1
EOF
        systemctl restart dnsmasq 2>/dev/null || log "dnsmasq restart failed"
    else
        log "hostapd failed, fallback to NetworkManager AP"
        nmcli device set "$WLAN" managed yes >/dev/null 2>&1 || true
        nmcli connection delete ufiweb-ap >/dev/null 2>&1 || true
        nmcli connection add type wifi ifname "$WLAN" con-name ufiweb-ap autoconnect no \
            ssid "$ssid" 802-11-wireless.mode ap 802-11-wireless.band bg \
            ipv4.method shared ipv4.addresses "$IP/24" ipv4.never-default yes \
            wifi-sec.key-mgmt wpa-psk wifi-sec.psk "$pass" >/dev/null \
            || { log "NM AP create failed"; return 1; }
        nmcli connection up ufiweb-ap >/dev/null || { log "NM AP up failed"; return 1; }
        # NM shared 的 DHCP 常与系统 dnsmasq 冲突；给系统 dnsmasq 追加 wlan0 作用域
        cat > /etc/dnsmasq.d/ufiweb-ap.conf <<EOF
interface=$WLAN
dhcp-range=192.168.4.10,192.168.4.100,255.255.255.0,12h
dhcp-option=3,$IP
dhcp-option=6,$IP
dhcp-option=114,http://192.168.4.1/portal
address=/connectivitycheck.gstatic.com/192.168.4.1
address=/clients3.google.com/192.168.4.1
address=/captive.apple.com/192.168.4.1
address=/detectportal.firefox.com/192.168.4.1
address=/connectivitycheck.gstatic.com/192.168.4.1
EOF
        systemctl restart dnsmasq 2>/dev/null || log "dnsmasq restart failed"
        log "NM AP up (ssid=$ssid)"
    fi

    echo "$ssid" > "$RUN/ap-ssid"
    echo ap > "$RUN/net-mode"
    echo 1 > /sys/class/leds/blue:wifi/brightness 2>/dev/null || true
    return 0
}

stop() {
    if [ -f "$RUN/hostapd.pid" ]; then
        kill "$(cat "$RUN/hostapd.pid")" 2>/dev/null || true
        rm -f "$RUN/hostapd.pid"
    fi
    if [ -f "$RUN/dnsmasq-ap.pid" ]; then
        kill "$(cat "$RUN/dnsmasq-ap.pid")" 2>/dev/null || true
        rm -f "$RUN/dnsmasq-ap.pid"
    fi
    rm -f /etc/dnsmasq.d/ufiweb-ap.conf
    systemctl restart dnsmasq 2>/dev/null || true
    nmcli device set "$WLAN" managed yes >/dev/null 2>&1 || true
    nmcli connection down ufiweb-ap >/dev/null 2>&1 || true
    ifconfig "$WLAN" 0.0.0.0 2>/dev/null || true
    rm -f "$RUN/net-mode"
    echo 0 > /sys/class/leds/blue:wifi/brightness 2>/dev/null || true
    log "stopped"
}

case "${1:-}" in
    start) start ;;
    stop)  stop ;;
    *)     echo "usage: $0 {start|stop}" >&2; exit 2 ;;
esac
