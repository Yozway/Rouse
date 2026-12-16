package setupfile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	prog := bytes.Repeat([]byte("MZprogram"), 1000)
	var buf bytes.Buffer
	in := Details{Hub: "http://desktop-abc:8765", Code: "ABCD-EFGH-JK", HubName: "DESKTOP-ABC"}
	if err := Write(&buf, bytes.NewReader(prog), in); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "Rouse-Setup.exe")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	got, n, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != in {
		t.Fatalf("got %+v, want %+v", got, in)
	}
	if n != int64(len(prog)) {
		t.Fatalf("program size %d, want %d", n, len(prog))
	}
}

func TestPlainProgram(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rouse.exe")
	_ = os.WriteFile(p, bytes.Repeat([]byte("x"), 100), 0o600)
	if _, n, err := Read(p); !errors.Is(err, ErrNone) || n != 100 {
		t.Fatalf("err %v n %d", err, n)
	}
}

func TestDamaged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.exe")
	// Claims a 4000-byte JSON in a tiny file.
	data := append([]byte("tiny"), 0xa0, 0x0f, 0, 0, 0, 0, 0, 0)
	data = append(data, magic...)
	_ = os.WriteFile(p, data, 0o600)
	if _, _, err := Read(p); err == nil || errors.Is(err, ErrNone) {
		t.Fatalf("want damaged error, got %v", err)
	}
}

func TestNeedsHubAndCode(t *testing.T) {
	if err := Write(&bytes.Buffer{}, bytes.NewReader(nil), Details{Hub: "x"}); err == nil {
		t.Fatal("want error without code")
	}
}
