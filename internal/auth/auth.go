package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const iterations = 150000

// HashPassword 返回 pbkdf2$iter$salt$key。
func HashPassword(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key := pbkdf2SHA256([]byte(password), salt, iterations, 32)
	return fmt.Sprintf("pbkdf2$%d$%s$%s", iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key))
}

func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, iter, len(want))
	return subtle.ConstantTimeCompare(want, got) == 1
}

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hLen := sha256.Size
	numBlocks := (keyLen + hLen - 1) / hLen
	dk := make([]byte, 0, numBlocks*hLen)
	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write([]byte{byte(block >> 24), byte(block >> 16), byte(block >> 8), byte(block)})
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

// Session 是内存会话（重启即失效），带独立 CSRF token。
type Session struct {
	Exp     int64
	Created int64
	Last    int64
	CSRF    string
}

type SessionInfo struct {
	ID      string `json:"id"`
	Created int64  `json:"created"`
	Exp     int64  `json:"exp"`
}

type Manager struct {
	mu sync.Mutex
	m  map[string]*Session
}

func NewManager() *Manager { return &Manager{m: make(map[string]*Session)} }

func (s *Manager) Create() (id, csrf string) {
	id = randToken(32)
	csrf = randToken(24)
	now := time.Now()
	s.mu.Lock()
	s.m[id] = &Session{Exp: now.Add(12 * time.Hour).Unix(), Created: now.Unix(), Last: now.Unix(), CSRF: csrf}
	s.mu.Unlock()
	return
}

func (s *Manager) List() []SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SessionInfo, 0, len(s.m))
	for id, sess := range s.m {
		out = append(out, SessionInfo{ID: id, Created: sess.Created, Exp: sess.Exp})
	}
	return out
}

func (s *Manager) RevokeAll(except string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id := range s.m {
		if id == except {
			continue
		}
		delete(s.m, id)
		n++
	}
	return n
}

func (s *Manager) Get(id string) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[id]
	if !ok {
		return nil, false
	}
	now := time.Now().Unix()
	if now > sess.Exp || now-sess.Last > 30*60 {
		delete(s.m, id)
		return nil, false
	}
	sess.Last = now
	return sess, true
}

func (s *Manager) Delete(id string) {
	s.mu.Lock()
	delete(s.m, id)
	s.mu.Unlock()
}

func randToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
