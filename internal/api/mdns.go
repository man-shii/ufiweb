package api

import (
	"encoding/binary"
	"net"
	"strings"
	"time"
)

func mdnsName(pkt []byte, off int) (string, int, bool) {
	var parts []string
	for {
		if off >= len(pkt) {
			return "", off, false
		}
		n := int(pkt[off])
		off++
		if n == 0 {
			break
		}
		if n&0xc0 != 0 || off+n > len(pkt) {
			return "", off, false
		}
		parts = append(parts, string(pkt[off:off+n]))
		off += n
	}
	return strings.ToLower(strings.Join(parts, ".")), off, true
}

func mdnsAnswer(name string, ip net.IP) []byte {
	out := []byte{0xc0, 0x0c, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x78, 0x00, 0x04}
	return append(out, ip.To4()...)
}

func mdnsHandle(pkt []byte, from *net.UDPAddr, conn *net.UDPConn) {
	if len(pkt) < 12 {
		return
	}
	qd := int(binary.BigEndian.Uint16(pkt[4:6]))
	if qd < 1 {
		return
	}
	off := 12
	name, off, ok := mdnsName(pkt, off)
	if !ok || off+4 > len(pkt) {
		return
	}
	if binary.BigEndian.Uint16(pkt[off:off+2]) != 1 {
		return
	}
	qend := off + 4
	var ips []net.IP
	switch {
	case name == "ufiweb.local" || strings.HasSuffix(name, ".ufiweb.local"):
		if strings.HasPrefix(name, "usb.") {
			ips = []net.IP{net.IPv4(192, 168, 68, 1)}
		} else if strings.HasPrefix(name, "ap.") {
			ips = []net.IP{net.IPv4(192, 168, 4, 1)}
		} else {
			ips = []net.IP{net.IPv4(192, 168, 68, 1), net.IPv4(192, 168, 4, 1)}
		}
	default:
		return
	}
	resp := make([]byte, 12)
	copy(resp, pkt[:2])
	binary.BigEndian.PutUint16(resp[2:4], 0x8400)
	binary.BigEndian.PutUint16(resp[4:6], 1)
	binary.BigEndian.PutUint16(resp[6:8], uint16(len(ips)))
	resp = append(resp, pkt[12:qend]...)
	for _, ip := range ips {
		resp = append(resp, mdnsAnswer(name, ip)...)
	}
	_, _ = conn.WriteToUDP(resp, from)
}

func MDNSLoop() {
	group := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	conn, err := net.ListenMulticastUDP("udp4", nil, group)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetReadBuffer(64 << 10)
	buf := make([]byte, 1500)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}
		mdnsHandle(buf[:n], from, conn)
	}
}
