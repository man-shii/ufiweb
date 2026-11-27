package storage

import (
	"encoding/binary"
	"fmt"
	"os"
)

// CreateFAT32 创建一个最小的 FAT32 超级软盘镜像（无分区表），供 USB Mass Storage 使用。
// Windows/Linux/macOS 均可挂载；簇大小自动选择，保证簇数 > 65525（FAT32 判定）。
func CreateFAT32(path string, size int64, label string) error {
	if size < 64<<20 {
		return fmt.Errorf("image too small: need >= 64MiB")
	}
	size -= size % 512
	sectors := uint32(size / 512)

	const rsvd = 32
	const nfats = 2

	var spc uint32 = 1
	for uint64(sectors)/uint64(spc) > 200000 {
		spc <<= 1
	}
	if spc > 128 {
		return fmt.Errorf("image too large for FAT32 formatter")
	}

	fatsz := uint32(1)
	var clusters uint32
	for i := 0; i < 16; i++ {
		clusters = (sectors - rsvd - nfats*fatsz) / spc
		need := uint32((uint64(clusters)+2)*4/512 + 1)
		if need == fatsz {
			break
		}
		fatsz = need
	}
	clusters = (sectors - rsvd - nfats*fatsz) / spc
	if clusters < 65525 {
		return fmt.Errorf("too few clusters (%d) for FAT32", clusters)
	}
	if rsvd+nfats*fatsz >= sectors {
		return fmt.Errorf("image too small for FAT tables")
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil {
		return err
	}

	boot := make([]byte, 512)
	copy(boot[0:3], []byte{0xEB, 0x58, 0x90})
	copy(boot[3:11], "MSWIN4.1")
	binary.LittleEndian.PutUint16(boot[11:], 512)
	boot[13] = byte(spc)
	binary.LittleEndian.PutUint16(boot[14:], rsvd)
	boot[16] = nfats
	binary.LittleEndian.PutUint16(boot[17:], 0)
	binary.LittleEndian.PutUint16(boot[19:], 0)
	boot[21] = 0xF8
	binary.LittleEndian.PutUint16(boot[22:], 0)
	binary.LittleEndian.PutUint16(boot[24:], 63)
	binary.LittleEndian.PutUint16(boot[26:], 255)
	binary.LittleEndian.PutUint32(boot[28:], 0)
	binary.LittleEndian.PutUint32(boot[32:], sectors)
	binary.LittleEndian.PutUint32(boot[36:], fatsz)
	binary.LittleEndian.PutUint16(boot[40:], 0)
	binary.LittleEndian.PutUint16(boot[42:], 0)
	binary.LittleEndian.PutUint32(boot[44:], 2)
	binary.LittleEndian.PutUint16(boot[48:], 1)
	binary.LittleEndian.PutUint16(boot[50:], 6)
	boot[64] = 0x80
	boot[66] = 0x29
	binary.LittleEndian.PutUint32(boot[67:], 0x1234ABCD)
	copy(boot[71:82], padLabel(label))
	copy(boot[82:90], "FAT32   ")
	boot[510], boot[511] = 0x55, 0xAA

	fsinfo := make([]byte, 512)
	binary.LittleEndian.PutUint32(fsinfo[0:], 0x41615252)
	binary.LittleEndian.PutUint32(fsinfo[484:], 0x61417272)
	binary.LittleEndian.PutUint32(fsinfo[488:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(fsinfo[492:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(fsinfo[508:], 0xAA550000)

	writeAt := func(off int64, b []byte) error {
		_, err := f.WriteAt(b, off)
		return err
	}
	if err := writeAt(0, boot); err != nil {
		return err
	}
	if err := writeAt(6*512, boot); err != nil { // 备份引导扇区
		return err
	}
	if err := writeAt(1*512, fsinfo); err != nil {
		return err
	}
	if err := writeAt(7*512, fsinfo); err != nil {
		return err
	}

	fat := make([]byte, fatsz*512)
	binary.LittleEndian.PutUint32(fat[0:], 0x0FFFFFF8)
	binary.LittleEndian.PutUint32(fat[4:], 0x0FFFFFFF)
	binary.LittleEndian.PutUint32(fat[8:], 0x0FFFFFFF) // root dir = cluster 2, EOC
	for i := 0; i < int(nfats); i++ {
		if err := writeAt(int64(rsvd+i*int(fatsz))*512, fat); err != nil {
			return err
		}
	}

	// 根目录首项写卷标
	rootOff := int64(rsvd+nfats*fatsz) * 512
	root := make([]byte, 512)
	copy(root[0:11], padLabel(label))
	root[11] = 0x08
	if err := writeAt(rootOff, root); err != nil {
		return err
	}
	return f.Sync()
}

func padLabel(label string) []byte {
	b := make([]byte, 11)
	for i := range b {
		b[i] = ' '
	}
	if label == "" {
		label = "UFIWEB"
	}
	for i := 0; i < len(label) && i < 11; i++ {
		c := label[i]
		if c >= 'a' && c <= 'z' {
			c -= 32
		}
		b[i] = c
	}
	return b
}
