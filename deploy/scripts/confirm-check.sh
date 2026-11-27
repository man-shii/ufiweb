#!/bin/bash
# 开机组合确认：180s 内没有任何管理请求（daemon 会 touch 标记）则回退 mobian P0
# P0 本身是安全组合（ADB+RNDIS），不自动回滚
set -u
if [ -f /etc/ufiweb/gadget.preset ] && [ "$(cat /etc/ufiweb/gadget.preset)" = "p0" ]; then
    exit 0
fi
if [ -f /run/ufiweb/gadget-confirmed ]; then
    exit 0
fi
logger -t ufiweb-confirm "preset not confirmed, rollback to P0"
rm -f /etc/ufiweb/gadget.preset
/usr/bin/systemctl reboot
