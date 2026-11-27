package storage

import (
	"encoding/json"
	"fmt"
	"os"
)

const msdConfigPath = "/etc/ufiweb/msd.json"

type MSDConfig struct {
	SizeMB int `json:"size_mb"`
}

func LoadMSD() MSDConfig {
	b, err := os.ReadFile(msdConfigPath)
	if err == nil {
		var c MSDConfig
		if json.Unmarshal(b, &c) == nil && c.SizeMB >= 64 {
			return c
		}
	}
	return MSDConfig{SizeMB: 1024}
}

func SaveMSD(sizeMB int) error {
	if sizeMB < 64 || sizeMB > 2048 {
		return fmt.Errorf("size_mb must be 64..2048")
	}
	if err := os.MkdirAll("/etc/ufiweb", 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(MSDConfig{SizeMB: sizeMB})
	return os.WriteFile(msdConfigPath, b, 0o644)
}

// EnsureMSDImage 确保镜像尺寸与配置一致；不一致会重建（清空数据）。
func EnsureMSDImage(path string, sizeMB int) error {
	want := int64(sizeMB) << 20
	if st, err := os.Stat(path); err == nil && st.Size() == want {
		return nil
	}
	return CreateFAT32(path, want, "UFIWEB")
}
