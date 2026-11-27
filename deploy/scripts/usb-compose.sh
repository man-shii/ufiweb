#!/bin/bash
# =============================================================================
# UFIWeb USB 组合参考实现（configfs）
# 目标：UFI003 / MSM8916 / ci_hdrc.0 / kernel 5.15
#
# 用法：
#   usb-compose.sh apply p0        # 应用预设（失败自动回滚到上一个）
#   usb-compose.sh apply p4 p0     # 应用 p4，失败回滚到 p0
#   usb-compose.sh off             # ATTACKMODE OFF：解绑并清理
#   usb-compose.sh status          # 当前预设与 UDC 状态
#
# 重要：
#   * 本脚本会 kill/重启 adbd。**不要从 adb shell 直接运行**（会杀掉自己），
#     请通过 systemd-run 或由 ufiweb 守护进程调用：
#       systemd-run --collect --unit=ufiweb-recompose -- \
#         /usr/local/lib/ufiweb/usb-compose.sh apply p4 p0
#   * 仅作参考实现，上机前务必在 dummy_hcd 与本机逐预设验证。
# =============================================================================
set -u

G=${UFIWEB_GADGET:-/sys/kernel/config/usb_gadget/g1}
UDC=${UFIWEB_UDC:-ci_hdrc.0}
LIB=${UFIWEB_LIB:-/usr/local/lib/ufiweb}
STATE_DIR=${UFIWEB_STATE:-/var/lib/ufiweb/state}
RUN_DIR=${UFIWEB_RUN:-/run/ufiweb}
IMG=${UFIWEB_IMAGE:-/var/lib/ufiweb/images/usb.img}
FFS_DIR=/dev/usb-ffs/adb
SERIAL=${UFIWEB_SERIAL:-0123456789}

log()  { echo "[usb-compose] $*" >&2; }
die()  { log "ERROR: $*"; exit 1; }

# --- 串行化：主程序与 failsafe 可能同时切换 ---------------------------------
LOCK=$RUN_DIR/compose.lock
acquire_lock() {
    mkdir -p "$RUN_DIR"
    if ! mkdir "$LOCK" 2>/dev/null; then
        # 超过 60s 视为残留锁
        if [ -n "$(find "$LOCK" -maxdepth 0 -mmin +1 2>/dev/null)" ]; then
            log "清理残留锁 $LOCK"
            rmdir "$LOCK" 2>/dev/null || true
            mkdir "$LOCK" 2>/dev/null || die "无法获取切换锁"
        else
            die "另一个 USB 切换正在进行（$LOCK）"
        fi
    fi
    trap 'rmdir "$LOCK" 2>/dev/null || true' EXIT
}

# --- 防止在 adb 会话内自杀 ---------------------------------------------------
is_adb_session() {
    local p=$$ i
    for i in 1 2 3 4; do
        p=$(awk '{print $4}' "/proc/$p/stat" 2>/dev/null) || return 1
        [ -z "$p" ] && return 1
        [ "$(cat "/proc/$p/comm" 2>/dev/null)" = "adbd" ] && return 0
    done
    return 1
}

# --- HID 报告描述符（键盘 ID1 / 鼠标 ID2 / 多媒体 ID3，共 154 字节） ----------
HID_HEX="05 01 09 06 a1 01 85 01 05 07 19 e0 29 e7 15 00 25 01 75 01 95 08 81 02
95 01 75 08 81 01 95 06 75 08 15 00 25 65 05 07 19 00 29 65 81 00
05 08 19 01 29 05 95 05 75 01 91 02 95 01 75 03 91 01 c0
05 01 09 02 a1 01 85 02 09 01 a1 00 05 09 19 01 29 03 15 00 25 01 95 03 75 01 81 02
95 01 75 05 81 01 05 01 09 30 09 31 15 81 25 7f 75 08 95 02 81 06
09 38 15 81 25 7f 75 08 95 01 81 06 c0 c0
05 0c 09 01 a1 01 85 03 15 00 26 ff 03 19 00 2a ff 03 75 10 95 01 81 00 c0"

gen_hid() {
    mkdir -p "$LIB"
    : > "$LIB/hid.bin"
    local b
    for b in $HID_HEX; do printf "\\x$b" >> "$LIB/hid.bin"; done
    log "generated $LIB/hid.bin ($(wc -c < "$LIB/hid.bin") bytes)"
}

# --- 基础操作 ---------------------------------------------------------------
udc_unbind() {
    [ -e "$G/UDC" ] && echo "" > "$G/UDC" 2>/dev/null || true
}

stop_adbd() {
    pkill -x adbd 2>/dev/null || true
    sleep 0.2
    if mountpoint -q "$FFS_DIR" 2>/dev/null; then
        umount "$FFS_DIR" 2>/dev/null || umount -l "$FFS_DIR" 2>/dev/null || true
    fi
}

start_adbd() {
    mkdir -p "$FFS_DIR"
    if ! mountpoint -q "$FFS_DIR" 2>/dev/null; then
        mount -t functionfs adb "$FFS_DIR" || die "mount functionfs 失败"
    fi
    setsid adbd -D >/dev/null 2>&1 &
    sleep 0.3
}

remove_links() {
    find "$G/configs" -type l -delete 2>/dev/null || true
    find "$G/os_desc" -maxdepth 1 -type l -delete 2>/dev/null || true
}

remove_configs() {
    local d
    for d in "$G"/configs/*; do
        [ -d "$d" ] || continue
        [ "$(basename "$d")" = "c.1" ] && continue
        rmdir "$d" 2>/dev/null || true
    done
}

remove_functions() {
    local d
    for d in "$G"/functions/*; do
        [ -d "$d" ] || continue
        rmdir "$d" 2>/dev/null || log "warn: 无法删除 $d"
    done
}

setup_base() {
    mkdir -p "$G"
    echo 0x1d6b > "$G/idVendor"
    echo 0x0104 > "$G/idProduct"
    echo 0x0200 > "$G/bcdUSB"
    echo 0x0100 > "$G/bcdDevice"
    echo 0x00   > "$G/bDeviceClass"
    echo 0x00   > "$G/bDeviceSubClass"
    echo 0x00   > "$G/bDeviceProtocol"
    mkdir -p "$G/strings/0x409"
    echo "$SERIAL"        > "$G/strings/0x409/serialnumber"
    echo "UFIWeb Device"  > "$G/strings/0x409/product"
    echo "UFIWeb"         > "$G/strings/0x409/manufacturer"
    mkdir -p "$G/configs/c.1"
    echo 250    > "$G/configs/c.1/MaxPower"
    echo 0x80   > "$G/configs/c.1/bmAttributes"
}

set_ids() {  # set_ids VID PID MANUFACTURER PRODUCT
    echo "$1" > "$G/idVendor"
    echo "$2" > "$G/idProduct"
    echo "$3" > "$G/strings/0x409/manufacturer"
    echo "$4" > "$G/strings/0x409/product"
}

# --- 功能 -------------------------------------------------------------------
add_ffs() {
    mkdir -p "$G/functions/ffs.adb"
    ln -sf "$G/functions/ffs.adb" "$G/configs/c.1/ffs.adb"
    start_adbd
}

add_msd() {  # add_msd [ro] [cdrom] [image]
    local ro=${1:-0} cdrom=${2:-0} img=${3:-$IMG}
    [ -f "$img" ] || die "镜像不存在：$img（先创建或上传）"
    local f="$G/functions/mass_storage.0"
    mkdir -p "$f"
    echo 1     > "$f/lun.0/removable"
    echo "$ro" > "$f/lun.0/ro"
    echo "$cdrom" > "$f/lun.0/cdrom"
    echo "UFIWeb UDISK" > "$f/lun.0/inquiry_string" 2>/dev/null || true
    echo "$img" > "$f/lun.0/file" || die "attach 失败（镜像格式/端点？）：$img"
    ln -sf "$f" "$G/configs/c.1/mass_storage.0"
}

add_hid() {  # add_hid [no_out_endpoint]  0=启用 OUT（可读 LED），1=省端点
    local no_out=${1:-1}
    local f="$G/functions/hid.usb0"
    [ -f "$LIB/hid.bin" ] || gen_hid
    mkdir -p "$f"
    echo 0  > "$f/subclass"
    echo 0  > "$f/protocol"
    echo 64 > "$f/report_length"
    [ -e "$f/no_out_endpoint" ] && echo "$no_out" > "$f/no_out_endpoint"
    cat "$LIB/hid.bin" > "$f/report_desc"
    ln -sf "$f" "$G/configs/c.1/hid.usb0"
}

add_rndis() {
    local f="$G/functions/rndis.0"
    mkdir -p "$f"
    echo usb0 > "$f/ifname"
    echo 5    > "$f/qmult"
    ln -sf "$f" "$G/configs/c.1/rndis.0"
    # Windows 复合设备 OS 描述符（可选；失败不致命）
    mkdir -p "$G/os_desc"
    echo 1       > "$G/os_desc/use"
    echo 0xcd    > "$G/os_desc/b_vendor_code"
    echo MSFT100 > "$G/os_desc/qw_sign"
    ln -sfn "$G/configs/c.1" "$G/os_desc/c.1" 2>/dev/null || true
}

# --- 预设 -------------------------------------------------------------------
has_ffs=0

apply_preset() {
    local p=$1
    has_ffs=0
    case "$p" in
        p0) setup_base; set_ids 0x18d1 0xd001 "HandsomeTech" "UFIWeb P0"; add_rndis; add_ffs; has_ffs=1 ;;
        p1) setup_base; set_ids 0x1d6b 0x0104 "UFIWeb" "UFIWeb P1 Storage";  add_msd 0 0; add_ffs; has_ffs=1 ;;
        p2) setup_base; set_ids 0x1d6b 0x0104 "UFIWeb" "UFIWeb P2 HID";      add_hid 0; add_ffs; has_ffs=1 ;;
        p3) setup_base; set_ids 0x1d6b 0x0104 "UFIWeb" "UFIWeb P3 Combo";    add_msd 0 0; add_hid 1; add_ffs; has_ffs=1 ;;
        p4) setup_base; set_ids 0x1d6b 0x0104 "UFIWeb" "UFIWeb P4 Attack";   add_msd 0 0; add_hid 0 ;;
        p5) setup_base; set_ids 0x1d6b 0x0104 "UFIWeb" "UFIWeb P5 Inject";   add_hid 0 ;;
        p6) setup_base; set_ids 0x1d6b 0x0104 "UFIWeb" "UFIWeb P6 Disk";     add_msd 0 0 ;;
        p7) setup_base; set_ids 0x1d6b 0x0104 "UFIWeb" "UFIWeb P7 Net";      add_rndis; add_msd 0 0; add_hid 1 ;;
        p8) ;;
        *)  die "未知预设：$p（p0..p8）" ;;
    esac
}

bind() {
    [ -d "$G/configs/c.1" ] || die "config 未创建"
    [ -n "$(find "$G/configs/c.1" -maxdepth 1 -type l -print -quit 2>/dev/null)" ] \
        || die "config c.1 没有功能链接"
    echo "$UDC" > "$G/UDC" || die "绑定 UDC 失败"
    sleep 0.3
    [ "$(cat "$G/UDC" 2>/dev/null)" = "$UDC" ] || die "绑定后 UDC 为空（端点不足？）"
}

verify() {
    sleep 0.2
    local n
    n=$(ls -1 "$G/configs/c.1" 2>/dev/null | grep -vc 'bmAttributes\|MaxPower\|strings' || true)
    [ "${n:-0}" -ge 1 ] || die "配置里没有功能链接"
    log "OK: preset=$1 udc=$UDC functions=$(ls "$G/functions" 2>/dev/null | tr '\n' ' ')"
}

write_state() {
    mkdir -p "$STATE_DIR"
    printf '{"preset":"%s","udc":"%s","updated":%s}\n' "$1" "$UDC" "$(date +%s)" \
        > "$STATE_DIR/gadget.json"
}

cleanup() {
    udc_unbind
    remove_links
    remove_configs
    remove_functions
}

apply() {
    local p=$1 prev=${2:-}
    case "$p" in p0|p1|p2|p3|p4|p5|p6|p7|p8) ;; *) die "未知预设：$p" ;; esac
    is_adb_session && die "检测到在 adb 会话内运行；请用 systemd-run 或由 ufiweb 服务调用"

    mkdir -p "$RUN_DIR"
    acquire_lock
    log "apply $p (prev=${prev:-none})"
    stop_adbd
    udc_unbind
    remove_links
    remove_configs
    remove_functions

    if ! apply_preset "$p" || ! bind; then
        log "应用 $p 失败"
        if [ -n "$prev" ] && [ "$prev" != "$p" ]; then
            log "回滚到 $prev"
            stop_adbd; udc_unbind; remove_links; remove_configs; remove_functions
            apply_preset "$prev" && bind || die "回滚也失败，请长按 Restart 键或走串口"
            write_state "$prev"
        fi
        exit 1
    fi
    verify "$p"
    write_state "$p"
    rm -f "$RUN_DIR/pending.json"
}

off() {
    mkdir -p "$RUN_DIR"
    acquire_lock
    log "off (ATTACKMODE OFF)"
    stop_adbd
    cleanup
    write_state "p8"
    rm -f "$RUN_DIR/pending.json"
}

status() {
    local cur
    cur=$(sed -n 's/.*"preset":"\([a-z0-9]*\)".*/\1/p' "$STATE_DIR/gadget.json" 2>/dev/null)
    echo "preset : ${cur:-unknown}"
    echo "udc    : $(cat "$G/UDC" 2>/dev/null || echo none)"
    echo "state  : $(cat "/sys/class/udc/$UDC/state" 2>/dev/null || echo unknown)"
    echo "funcs  : $(ls "$G/functions" 2>/dev/null | tr '\n' ' ')"
    echo "links  : $(ls "$G/configs/c.1" 2>/dev/null | tr '\n' ' ')"
}

case "${1:-}" in
    apply)  shift; apply "${1:?preset required}" "${2:-}" ;;
    off)    off ;;
    status) status ;;
    *)      echo "usage: $0 {apply <p0..p8> [prev]|off|status}" >&2; exit 2 ;;
esac
