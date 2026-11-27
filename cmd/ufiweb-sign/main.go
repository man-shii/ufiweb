package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
)

func main() {
	gen := flag.Bool("gen", false, "generate keypair")
	keyPath := flag.String("key", "ota.key", "private key file")
	in := flag.String("in", "", "binary to sign")
	out := flag.String("out", "", "signature output file")
	flag.Parse()

	if *gen {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		if err := os.WriteFile(*keyPath, []byte(hex.EncodeToString(priv.Seed())), 0o600); err != nil {
			panic(err)
		}
		pubPath := *keyPath + ".pub"
		if err := os.WriteFile(pubPath, []byte(hex.EncodeToString(pub)), 0o644); err != nil {
			panic(err)
		}
		fmt.Printf("private: %s\npublic:  %s\n", *keyPath, pubPath)
		return
	}
	if *in == "" {
		fmt.Println("usage: ufiweb-sign -key ota.key -in ufiweb-arm64 [-out file.sig]")
		os.Exit(2)
	}
	seedHex, err := os.ReadFile(*keyPath)
	if err != nil {
		panic(err)
	}
	seed, err := hex.DecodeString(string(seedHex))
	if err != nil || len(seed) != ed25519.SeedSize {
		panic("bad private key")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	data, err := os.ReadFile(*in)
	if err != nil {
		panic(err)
	}
	sig := hex.EncodeToString(ed25519.Sign(priv, data))
	if *out != "" {
		_ = os.WriteFile(*out, []byte(sig), 0o644)
		fmt.Println(sig)
		return
	}
	fmt.Println(sig)
}
