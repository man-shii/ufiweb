package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"ufiweb/internal/api"
	"ufiweb/internal/config"
	"ufiweb/internal/ducky"
	"ufiweb/internal/gadget"
	"ufiweb/internal/payloads"
	"ufiweb/internal/remote"
	"ufiweb/internal/status"
	"ufiweb/internal/storage"
	"ufiweb/web"
)

var (
	version   = "0.1.0"
	commit    = "dev"
	buildTime = "unknown"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "serve":
		serve(os.Args[2:])
	case "gadget":
		gadgetCmd(os.Args[2:])
	case "storage":
		storageCmd(os.Args[2:])
	case "remote":
		remoteCmd(os.Args[2:])
	case "status":
		b, _ := json.MarshalIndent(status.GadgetStatus(), "", "  ")
		fmt.Println(string(b))
	case "version", "-v", "--version":
		fmt.Println("ufiweb " + version + " (" + commit + ") " + buildTime)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `ufiweb %s

usage:
  ufiweb serve [--config /etc/ufiweb/config.json]
  ufiweb gadget status
  ufiweb gadget boot
  ufiweb gadget set <p0..p8>     # 下次启动生效
  ufiweb gadget reset            # 清除预设，回 mobian P0
  ufiweb gadget apply <p0..p8>   # 仅调试：运行时重绑（本机控制器可能不支持）
  ufiweb storage format <path> <size_mb>
  ufiweb remote run              # 反向 SSH（由 systemd 调用）
  ufiweb status
  ufiweb version
`, version)
	os.Exit(2)
}

func gadgetCmd(args []string) {
	if len(args) < 1 {
		usage()
	}
	switch args[0] {
	case "status":
		b, _ := json.MarshalIndent(status.GadgetStatus(), "", "  ")
		fmt.Println(string(b))
	case "boot":
		if err := gadget.Boot(); err != nil {
			log.Fatalf("boot: %v", err)
		}
	case "set":
		if len(args) < 2 {
			usage()
		}
		if err := gadget.SetPreset(args[1]); err != nil {
			log.Fatalf("set: %v", err)
		}
		fmt.Printf("preset %s will apply on next boot\n", args[1])
	case "reset":
		gadget.ResetPreset()
		fmt.Println("preset cleared (mobian P0 on next boot)")
	case "apply":
		if len(args) < 2 {
			usage()
		}
		if err := gadget.NewManager().ApplySync(args[1]); err != nil {
			log.Fatalf("apply %s: %v", args[1], err)
		}
		fmt.Println("ok")
	default:
		usage()
	}
}

func remoteCmd(args []string) {
	if len(args) < 1 || args[0] != "run" {
		usage()
	}
	if err := remote.Run(); err != nil {
		log.Fatalf("remote: %v", err)
	}
}

func storageCmd(args []string) {
	if len(args) < 1 || args[0] != "format" || len(args) < 3 {
		usage()
	}
	mb, err := strconv.Atoi(args[2])
	if err != nil || mb < 64 {
		log.Fatalf("size must be >= 64 MB")
	}
	if err := storage.CreateFAT32(args[1], int64(mb)<<20, "UFIWEB"); err != nil {
		log.Fatalf("format: %v", err)
	}
	fmt.Printf("ok %s %dMB\n", args[1], mb)
}

func serve(args []string) {
	fl := flag.NewFlagSet("serve", flag.ExitOnError)
	cfgPath := fl.String("config", "/etc/ufiweb/config.json", "config file")
	_ = fl.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatalf("embedded ui: %v", err)
	}

	handler := api.New(api.Deps{
		Config:     cfg,
		ConfigPath: *cfgPath,
		Version:    version + " (" + commit + ")",
		Dist:       dist,
		Gadget:     gadget.NewManager(),
		Ducky:      ducky.NewRunner(),
		Payloads:   payloads.New("/var/lib/ufiweb/payloads"),
		HIDPath:    "/dev/hidg0",
		ImagesDir:  "/var/lib/ufiweb/images",
	}).Handler()

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	tlsSrv := &http.Server{
		Addr:              "0.0.0.0:8443",
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ln, err := net.Listen("tcp4", cfg.Listen)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	go func() {
		log.Printf("ufiweb %s listening on %s (setup=%v)", version, cfg.Listen, cfg.AdminPassword != "")
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()
	// IPv6 management listener (dual-stack deployments). The IPv4 listener stays explicit.
	if _, port, err := net.SplitHostPort(cfg.Listen); err == nil {
		if ln6, err := net.Listen("tcp6", "[::]:"+port); err == nil {
			go func() {
				if err := srv.Serve(ln6); err != nil && !errors.Is(err, http.ErrServerClosed) {
					log.Printf("serve6: %v", err)
				}
			}()
		}
	}
	if cert, key, err := ensureTLS(); err == nil {
		if pair, err := tls.LoadX509KeyPair(cert, key); err == nil {
			tlsLn, err := tls.Listen("tcp4", "0.0.0.0:8443", &tls.Config{
				Certificates: []tls.Certificate{pair},
				MinVersion:   tls.VersionTLS12,
			})
			if err != nil {
				log.Printf("https listen: %v", err)
			} else {
				go func() {
					if err := tlsSrv.Serve(tlsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
						log.Printf("https: %v", err)
					}
				}()
				if tls6, err := tls.Listen("tcp6", "[::]:8443", &tls.Config{
					Certificates: []tls.Certificate{pair},
					MinVersion:   tls.VersionTLS12,
				}); err == nil {
					go func() {
						if err := tlsSrv.Serve(tls6); err != nil && !errors.Is(err, http.ErrServerClosed) {
							log.Printf("https6: %v", err)
						}
					}()
				}
			}
		}
	} else {
		log.Printf("https disabled: %v", err)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	_ = tlsSrv.Shutdown(ctx)
	log.Print("stopped")
}

func ensureTLS() (string, string, error) {
	dir := "/etc/ufiweb/tls"
	certPath := dir + "/cert.pem"
	keyPath := dir + "/key.pem"
	if _, err := os.Stat(certPath); err == nil {
		if _, err := os.Stat(keyPath); err == nil {
			return certPath, keyPath, nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", err
	}
	host, _ := os.Hostname()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "UFIWeb", Organization: []string{"UFIWeb"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost", host},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("192.168.68.1"), net.ParseIP("192.168.4.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return "", "", err
	}
	certOut, err := os.Create(certPath)
	if err != nil {
		return "", "", err
	}
	_ = pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	_ = certOut.Close()
	keyOut, err := os.OpenFile(keyPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", "", err
	}
	_ = pem.Encode(keyOut, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	_ = keyOut.Close()
	return certPath, keyPath, nil
}
