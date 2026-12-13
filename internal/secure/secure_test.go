package secure

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	h := HashPassword("correct horse")
	if !CheckPassword(h, "correct horse") {
		t.Fatal("good password rejected")
	}
	if CheckPassword(h, "wrong") {
		t.Fatal("bad password accepted")
	}
	if CheckPassword("garbage", "x") {
		t.Fatal("garbage hash accepted")
	}
}

func TestTicket(t *testing.T) {
	k, err := LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := k.SignJSON(map[string]string{"a": "b"})
	var out map[string]string
	if err := VerifyJSON(k.Pub, tok, &out); err != nil || out["a"] != "b" {
		t.Fatal("verify failed", err)
	}
	// Change one character in the payload and one in the signature; each
	// must be refused. (Swapping the last characters for fixed ones was
	// flaky: sometimes they already matched.)
	flip := func(s string, i int) string {
		c := byte('A')
		if s[i] == 'A' {
			c = 'B'
		}
		return s[:i] + string(c) + s[i+1:]
	}
	dot := strings.IndexByte(tok, '.')
	for _, i := range []int{dot / 2, dot + 10, len(tok) - 1} {
		if VerifyJSON(k.Pub, flip(tok, i), &out) == nil {
			t.Fatalf("tampered ticket accepted (changed position %d)", i)
		}
	}
	k2, _ := LoadOrCreateKey(filepath.Join(t.TempDir(), "k2"))
	if VerifyJSON(k2.Pub, tok, &out) == nil {
		t.Fatal("wrong key accepted")
	}
}

func TestKeyPersist(t *testing.T) {
	p := filepath.Join(t.TempDir(), "k")
	a, _ := LoadOrCreateKey(p)
	b, _ := LoadOrCreateKey(p)
	if PubString(a.Pub) != PubString(b.Pub) {
		t.Fatal("key not persisted")
	}
}

func TestCodes(t *testing.T) {
	c := NewCode()
	if len(c) != 12 {
		t.Fatal(c)
	}
	if NormalizeCode("k7qm-2xrp-9d") != "K7QM2XRP9D" {
		t.Fatal("normalize")
	}
	if NormalizeCode("O0IL") != "0011" {
		t.Fatal("lookalikes")
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(3, time.Minute)
	for i := 0; i < 3; i++ {
		if !l.Allow("ip") {
			t.Fatal("blocked early")
		}
	}
	if l.Allow("ip") {
		t.Fatal("not blocked")
	}
	if !l.Allow("other") {
		t.Fatal("keys not separate")
	}
}

func TestNonce(t *testing.T) {
	c := NewNonceCache()
	exp := time.Now().Add(time.Minute)
	if !c.Use("n", exp) || c.Use("n", exp) {
		t.Fatal("nonce reuse")
	}
}
