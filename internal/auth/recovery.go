package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"strings"
)

func GenerateRecoveryCodes(n int) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		b := make([]byte, 10)
		_, _ = rand.Read(b)
		s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)[:12]
		out = append(out, s[:6]+"-"+s[6:])
	}
	return out
}

func HashRecovery(code string) string {
	c := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	sum := sha256.Sum256([]byte(c))
	return hex.EncodeToString(sum[:])
}

// ConsumeRecovery 验证并移除已使用的恢复码。
func ConsumeRecovery(hashes []string, code string) ([]string, bool) {
	h := HashRecovery(code)
	for i, x := range hashes {
		if subtle.ConstantTimeCompare([]byte(x), []byte(h)) == 1 {
			return append(hashes[:i:i], hashes[i+1:]...), true
		}
	}
	return hashes, false
}
