// Command signsums signs a release's SHA256SUMS.txt with an ed25519 key so
// agents can verify self-updates.
//
//	go run ./tools/signsums -gen              # prints a new private seed and public key
//	ROUSE_RELEASE_KEY=<seed> go run ./tools/signsums SHA256SUMS.txt   # writes SHA256SUMS.txt.sig
//
// Keep the seed in a GitHub secret named ROUSE_RELEASE_KEY. The public key is
// baked into builds through the ROUSE_RELEASE_PUB variable.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	gen := flag.Bool("gen", false, "generate a new key pair")
	flag.Parse()
	if *gen {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fail(err)
		}
		fmt.Println("private seed (secret ROUSE_RELEASE_KEY):", base64.StdEncoding.EncodeToString(priv.Seed()))
		fmt.Println("public key (variable ROUSE_RELEASE_PUB): ", base64.StdEncoding.EncodeToString(pub))
		return
	}
	if flag.NArg() != 1 {
		fail(fmt.Errorf("usage: signsums FILE"))
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("ROUSE_RELEASE_KEY")))
	if err != nil || len(seed) != ed25519.SeedSize {
		fail(fmt.Errorf("ROUSE_RELEASE_KEY is missing or not a base64 ed25519 seed"))
	}
	data, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fail(err)
	}
	sig := ed25519.Sign(ed25519.NewKeyFromSeed(seed), data)
	if err := os.WriteFile(flag.Arg(0)+".sig", []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0o644); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "signsums:", err)
	os.Exit(1)
}
