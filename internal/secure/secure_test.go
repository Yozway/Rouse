package secure

import (
	"path/filepath"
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
	if VerifyJSON(k.Pub, tok[:len(tok)-2]+"AA", &out) == nil {
		t.Fatal("tampered ticket accepted")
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
