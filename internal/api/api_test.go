package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/fstest"

	"ufiweb/internal/config"
	"ufiweb/internal/ducky"
	"ufiweb/internal/gadget"
	"ufiweb/internal/payloads"
)

func newTestServer(t *testing.T) (*httptest.Server, *http.Client) {
	t.Helper()
	dir := t.TempDir()
	cfg, err := config.Load(dir + "/config.json")
	if err != nil {
		t.Fatal(err)
	}
	dist := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<html>ok</html>")}}
	s := New(Deps{
		Config:     cfg,
		ConfigPath: dir + "/config.json",
		Version:    "test",
		Dist:       dist,
		Gadget:     gadget.NewManager(),
		Ducky:      ducky.NewRunner(),
		Payloads:   payloads.New(dir + "/payloads"),
		HIDPath:    dir + "/no-hidg",
		ImagesDir:  dir + "/images",
	})
	ts := httptest.NewServer(s.Handler())
	jar, _ := cookiejar.New(nil)
	return ts, &http.Client{Jar: jar}
}

func do(t *testing.T, c *http.Client, method, url string, body any, csrf string) (*http.Response, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-UFIWeb-CSRF", csrf)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return res, data
}

func TestAuthAndStatus(t *testing.T) {
	ts, c := newTestServer(t)
	defer ts.Close()

	res, _ := do(t, c, "GET", ts.URL+"/api/status", nil, "")
	if res.StatusCode != 200 {
		t.Fatalf("pre-setup status=%d", res.StatusCode)
	}

	res, body := do(t, c, "POST", ts.URL+"/api/auth/setup", map[string]string{"password": "testpass123"}, "")
	if res.StatusCode != 200 {
		t.Fatalf("setup=%d %s", res.StatusCode, body)
	}

	res, _ = do(t, c, "GET", ts.URL+"/api/status", nil, "")
	if res.StatusCode != 200 {
		t.Fatalf("status after setup=%d", res.StatusCode)
	}

	res, _ = do(t, c, "POST", ts.URL+"/api/auth/login", map[string]string{"password": "wrong"}, "")
	if res.StatusCode != 401 {
		t.Fatalf("wrong password=%d", res.StatusCode)
	}
}

func TestCSRFAndPayloads(t *testing.T) {
	ts, c := newTestServer(t)
	defer ts.Close()
	res, body := do(t, c, "POST", ts.URL+"/api/auth/setup", map[string]string{"password": "testpass123"}, "")
	if res.StatusCode != 200 {
		t.Fatalf("setup: %s", body)
	}
	// 无 CSRF 写操作被拒
	res, _ = do(t, c, "POST", ts.URL+"/api/ducky/payloads", map[string]string{"name": "a", "content": "STRING x"}, "")
	if res.StatusCode != 401 {
		t.Fatalf("csrf expected 401, got %d", res.StatusCode)
	}
	// 有 CSRF
	u, _ := url.Parse(ts.URL)
	var csrf string
	for _, ck := range c.Jar.Cookies(u) {
		if ck.Name == "ufiweb_csrf" {
			csrf = ck.Value
		}
	}
	if csrf == "" {
		t.Fatal("no csrf cookie")
	}
	res, body = do(t, c, "POST", ts.URL+"/api/ducky/payloads", map[string]string{"name": "a", "content": "STRING x"}, csrf)
	if res.StatusCode != 200 {
		t.Fatalf("save=%d %s", res.StatusCode, body)
	}
	res, body = do(t, c, "GET", ts.URL+"/api/ducky/payloads", nil, "")
	if res.StatusCode != 200 {
		t.Fatalf("list=%d", res.StatusCode)
	}
	var out struct {
		Items []struct{ Name string } `json:"items"`
	}
	_ = json.Unmarshal(body, &out)
	if len(out.Items) != 1 || out.Items[0].Name != "a" {
		t.Fatalf("items=%s", body)
	}

	res, body = do(t, c, "POST", ts.URL+"/api/ducky/validate", map[string]string{"source": "STRING hi\nDELAY 100"}, csrf)
	if res.StatusCode != 200 {
		t.Fatalf("validate=%d %s", res.StatusCode, body)
	}
	var v struct {
		OK    bool `json:"ok"`
		Stats struct {
			Keys int `json:"keys"`
		} `json:"stats"`
	}
	_ = json.Unmarshal(body, &v)
	if !v.OK || v.Stats.Keys != 2 {
		t.Fatalf("validate body=%s", body)
	}
}
