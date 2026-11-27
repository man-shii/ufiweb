package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type Client struct {
	Base   string
	Secret string
}

func NewClient() *Client {
	base := "http://127.0.0.1:9090"
	secret := ""
	if b, err := os.ReadFile(New().Path()); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "external-controller:") {
				addr := strings.TrimSpace(strings.TrimPrefix(line, "external-controller:"))
				addr = strings.Trim(addr, `"'`)
				if addr != "" {
					if strings.HasPrefix(addr, ":") {
						addr = "127.0.0.1" + addr
					}
					addr = strings.Replace(addr, "0.0.0.0:", "127.0.0.1:", 1)
					base = "http://" + addr
				}
			}
			if strings.HasPrefix(line, "secret:") {
				secret = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "secret:")), `"'`)
			}
		}
	}
	return &Client{Base: base, Secret: secret}
}

func (c *Client) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("mihomo controller unavailable: " + err.Error())
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		return out, fmt.Errorf("mihomo %s: %s", resp.Status, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func (c *Client) Get(path string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

func (c *Client) Send(method, path string, body any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_, err := c.do(ctx, method, path, body)
	return err
}

// Logs 从 /logs 流读取最多 seconds 秒或 limit 行。
func (c *Client) Logs(level string, seconds, limit int) ([]map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/logs?level="+level, nil)
	if err != nil {
		return nil, err
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// /logs 是长连接，2 秒内没有日志时超时是正常的
		return []map[string]any{}, nil
	}
	defer resp.Body.Close()
	var out []map[string]any
	dec := json.NewDecoder(resp.Body)
	for len(out) < limit {
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			break // 超时/流结束
		}
		out = append(out, m)
	}
	return out, nil
}
