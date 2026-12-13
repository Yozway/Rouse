package hub

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"strings"

	"golang.org/x/crypto/nacl/secretbox"
)

// secretBox encrypts alert-channel secrets (bot tokens, webhook URLs) at rest.
type secretBox struct{ key [32]byte }

func loadSecretBox(path string) (*secretBox, error) {
	b := &secretBox{}
	if raw, err := os.ReadFile(path); err == nil {
		k, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil || len(k) != 32 {
			return nil, errors.New("secrets.key is damaged")
		}
		copy(b.key[:], k)
		return b, nil
	}
	if _, err := rand.Read(b.key[:]); err != nil {
		return nil, err
	}
	return b, os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(b.key[:])), 0o600)
}

func (b *secretBox) seal(s string) string {
	if s == "" {
		return ""
	}
	var nonce [24]byte
	_, _ = rand.Read(nonce[:])
	out := secretbox.Seal(nonce[:], []byte(s), &nonce, &b.key)
	return "enc:" + base64.StdEncoding.EncodeToString(out)
}

func (b *secretBox) open(s string) string {
	if !strings.HasPrefix(s, "enc:") {
		return s
	}
	raw, err := base64.StdEncoding.DecodeString(s[4:])
	if err != nil || len(raw) < 24 {
		return ""
	}
	var nonce [24]byte
	copy(nonce[:], raw[:24])
	out, ok := secretbox.Open(nil, raw[24:], &nonce, &b.key)
	if !ok {
		return ""
	}
	return string(out)
}
