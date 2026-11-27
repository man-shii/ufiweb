package storage

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type ImageInfo struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mod_time"`
}

func ListImages(dir string) ([]ImageInfo, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]ImageInfo, 0)
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if !strings.HasSuffix(e.Name(), ".img") && !strings.HasSuffix(e.Name(), ".iso") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, ImageInfo{Name: e.Name(), Size: info.Size(), ModTime: info.ModTime().Unix()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModTime > out[j].ModTime })
	return out, nil
}

func CreateImage(dir, name string, sizeMB int) (string, error) {
	if err := validName(name); err != nil {
		return "", err
	}
	if sizeMB < 64 || sizeMB > 1800 {
		return "", errors.New("size must be 64..1800 MB")
	}
	if !strings.HasSuffix(name, ".img") {
		name += ".img"
	}
	p := filepath.Join(dir, name)
	if _, err := os.Stat(p); err == nil {
		return "", errors.New("image exists")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := CreateFAT32(p, int64(sizeMB)<<20, strings.ToUpper(strings.TrimSuffix(name, ".img"))); err != nil {
		_ = os.Remove(p)
		return "", err
	}
	return name, nil
}

func DeleteImage(dir, name string) error {
	if err := validName(name); err != nil {
		return err
	}
	if !strings.HasSuffix(name, ".img") && !strings.HasSuffix(name, ".iso") {
		return errors.New("bad image name")
	}
	return os.Remove(filepath.Join(dir, name))
}

func validName(name string) error {
	if name == "" || len(name) > 64 {
		return errors.New("invalid name")
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return errors.New("invalid name")
	}
	for _, r := range name {
		if !(r == '-' || r == '_' || r == '.' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return errors.New("invalid name")
		}
	}
	return nil
}
