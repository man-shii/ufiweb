package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	base := flag.String("url", "http://127.0.0.1:8080", "base URL")
	token := flag.String("token", os.Getenv("UFIWEB_TOKEN"), "API token")
	method := flag.String("method", "GET", "HTTP method")
	path := flag.String("path", "/api/health", "API path")
	data := flag.String("data", "", "JSON body")
	flag.Parse()

	var body io.Reader
	if *data != "" {
		body = strings.NewReader(*data)
	}
	req, err := http.NewRequest(strings.ToUpper(*method), strings.TrimRight(*base, "/")+*path, body)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *token != "" {
		req.Header.Set("Authorization", "Bearer "+*token)
	}
	if *data != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	fmt.Printf("HTTP %d\n%s\n", resp.StatusCode, b)
	if resp.StatusCode >= 400 {
		os.Exit(1)
	}
}
