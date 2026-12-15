// Package secure holds the small, security-critical primitives: keys,
// signed tickets, one-time codes, token hashing, password hashing and rate
// limiting. Keep it boring and well tested.
package secure

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// Strict: a signature has exactly one valid spelling, so a ticket can't be
// re-encoded into a different string that still verifies.
var b64 = base64.RawURLEncoding.Strict()

// RandomToken returns n random bytes, base64url encoded.
func RandomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b64.EncodeToString(b)
}

// RandomID returns a short random identifier (hex).
func RandomID() string {
	b := make([]byte, 9)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// HashToken is the stored form of a bearer token.
func HashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

// Equal compares two strings in constant time.
func Equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// ---- one-time codes (enrollment, pairing) ----

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewCode returns a 10-char Crockford base32 code formatted XXXX-XXXX-XX.
func NewCode() string {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	var s strings.Builder
	for i, c := range b {
		if i == 4 || i == 8 {
			s.WriteByte('-')
		}
		s.WriteByte(crockford[int(c)%32])
	}
	return s.String()
}

// NormalizeCode upper-cases, removes separators and maps look-alikes.
func NormalizeCode(c string) string {
	r := strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1", "U", "V")
	return r.Replace(strings.ToUpper(strings.TrimSpace(c)))
}

// ---- keys ----

// KeyPair is an ed25519 identity stored on disk.
type KeyPair struct {
	Pub  ed25519.PublicKey
	Priv ed25519.PrivateKey
}

// LoadOrCreateKey reads a key file (hex seed) or creates it with mode 0600.
func LoadOrCreateKey(path string) (*KeyPair, error) {
	if b, err := os.ReadFile(path); err == nil {
		seed, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, fmt.Errorf("key file %s is damaged", path)
		}
		priv := ed25519.NewKeyFromSeed(seed)
		return &KeyPair{Pub: priv.Public().(ed25519.PublicKey), Priv: priv}, nil
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	_ = RestrictDir(filepath.Dir(path)) // 0600 alone means nothing on Windows
	if err := os.WriteFile(path, []byte(hex.EncodeToString(priv.Seed())), 0o600); err != nil {
		return nil, err
	}
	return &KeyPair{Pub: pub, Priv: priv}, nil
}

// PubString is the base64url form of a public key.
func PubString(p ed25519.PublicKey) string { return b64.EncodeToString(p) }

// ParsePub parses a base64url public key.
func ParsePub(s string) (ed25519.PublicKey, error) {
	b, err := b64.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("bad public key")
	}
	return ed25519.PublicKey(b), nil
}

// Sign returns a base64url signature.
func (k *KeyPair) Sign(msg []byte) string { return b64.EncodeToString(ed25519.Sign(k.Priv, msg)) }

// Verify checks a base64url signature.
func Verify(pub ed25519.PublicKey, msg []byte, sig string) bool {
	s, err := b64.DecodeString(sig)
	if err != nil || len(s) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(pub, msg, s)
}

// ---- tickets ----

// SignJSON produces base64url(payload).base64url(sig).
func (k *KeyPair) SignJSON(v any) (string, error) {
	p, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	enc := b64.EncodeToString(p)
	return enc + "." + k.Sign([]byte(enc)), nil
}

// VerifyJSON checks a SignJSON token and decodes the payload into v.
func VerifyJSON(pub ed25519.PublicKey, tok string, v any) error {
	i := strings.IndexByte(tok, '.')
	if i < 0 {
		return errors.New("malformed ticket")
	}
	if !Verify(pub, []byte(tok[:i]), tok[i+1:]) {
		return errors.New("bad ticket signature")
	}
	p, err := b64.DecodeString(tok[:i])
	if err != nil {
		return errors.New("malformed ticket")
	}
	return json.Unmarshal(p, v)
}

// NonceCache remembers used nonces until they expire (single-use tickets).
type NonceCache struct {
	m map[string]time.Time
}

func NewNonceCache() *NonceCache { return &NonceCache{m: map[string]time.Time{}} }

// Use returns false if the nonce was already used. Not goroutine safe: guard it.
func (c *NonceCache) Use(nonce string, exp time.Time) bool {
	now := time.Now()
	for k, t := range c.m {
		if now.After(t) {
			delete(c.m, k)
		}
	}
	if _, ok := c.m[nonce]; ok {
		return false
	}
	c.m[nonce] = exp.Add(time.Minute)
	return true
}

// ---- passwords (argon2id) ----

const (
	argonTime    = 2
	argonMem     = 32 * 1024 // 32 MiB: fine on an old phone
	argonThreads = 2
	argonLen     = 32
)

// HashPassword returns an encoded argon2id hash.
func HashPassword(pw string) string {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		panic(err)
	}
	h := argon2.IDKey([]byte(pw), salt, argonTime, argonMem, argonThreads, argonLen)
	return fmt.Sprintf("argon2id$%d$%d$%d$%s$%s", argonTime, argonMem, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(h))
}

// CheckPassword verifies pw against an encoded hash in constant time.
func CheckPassword(encoded, pw string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "argon2id" {
		return false
	}
	var t, m uint32
	var th uint8
	if _, err := fmt.Sscanf(parts[1]+" "+parts[2]+" "+parts[3], "%d %d %d", &t, &m, &th); err != nil {
		return false
	}
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, th, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// DummyPasswordCheck burns the same time as a real check (user enumeration).
func DummyPasswordCheck() {
	argon2.IDKey([]byte("x"), []byte("0123456789abcdef"), argonTime, argonMem, argonThreads, argonLen)
}
