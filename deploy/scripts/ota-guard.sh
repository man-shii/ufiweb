#!/bin/bash
set -e
pending=/etc/ufiweb/ota-pending
bin=/usr/local/bin/ufiweb
old=/usr/local/bin/ufiweb.old
[ -f "$pending" ] || exit 0
age=$(( $(date +%s) - $(stat -c %Y "$pending") ))
healthy=0
if exec 3<>/dev/tcp/127.0.0.1/8080; then
  printf 'GET /api/health HTTP/1.0\r\nHost: 127.0.0.1\r\n\r\n' >&3
  if head -1 <&3 | grep -q '200'; then
    healthy=1
  fi
  exec 3<&-
  exec 3>&-
fi
if [ "$healthy" = "1" ]; then
  rm -f "$pending"
  exit 0
fi
[ "$age" -ge 90 ] || exit 0
if [ -x "$old" ]; then
  cp "$old" "$bin"
  chmod +x "$bin"
  rm -f "$pending"
  systemctl restart ufiweb.service
fi
