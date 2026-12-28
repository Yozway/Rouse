package files

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSandbox(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0o600)
	// Windows needs admin or Developer Mode for symlinks; junctions are
	// covered by junction_windows_test.go.
	symErr := os.Symlink(outside, filepath.Join(root, "escape"))
	s := &Sandbox{Roots: []string{root}}
	ok := []string{root, filepath.Join(root, "a"), filepath.Join(root, "new.txt")}
	for _, p := range ok {
		if _, err := s.Resolve(p); err != nil {
			t.Errorf("%s rejected: %v", p, err)
		}
	}
	bad := []string{
		outside, filepath.Join(root, ".."), filepath.Join(root, "..", filepath.Base(outside), "secret"),
		"relative/path", "", root + "\x00",
		root + "-sibling",
	}
	if symErr == nil {
		bad = append(bad, filepath.Join(root, "escape"), filepath.Join(root, "escape", "secret"), filepath.Join(root, "escape", "new"))
	} else {
		t.Logf("symlink cases skipped: %v", symErr)
	}
	for _, p := range bad {
		if _, err := s.Resolve(p); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
	if err := s.Apply(Op{Op: "mkdir", Path: root, Name: "../x"}); err == nil {
		t.Error("mkdir with traversal name accepted")
	}
	if err := s.Apply(Op{Op: "rename", Path: filepath.Join(root, "a"), Name: "b"}); err != nil {
		t.Error(err)
	}
	if err := s.Apply(Op{Op: "delete", Path: root}); err == nil {
		t.Error("deleting the root was allowed")
	}
	es, err := s.List(root)
	if err != nil || len(es) == 0 || es[0].Type != "dir" {
		t.Fatal(es, err)
	}
}

func TestPasteDir(t *testing.T) {
	home := t.TempDir()
	s := &Sandbox{Roots: []string{home}, Home: func() (string, error) { return home, nil }}
	a, err := s.pasteDir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.pasteDir()
	if err != nil || a == b {
		t.Fatal(a, b, err)
	}
	if filepath.Dir(a) != filepath.Join(home, "Downloads", "Rouse") {
		t.Fatal(a)
	}
	// Old folders go only when empty.
	a = filepath.Join(filepath.Dir(a), "2026-01-01 10-00-00")
	os.Mkdir(a, 0o755)
	os.WriteFile(filepath.Join(b, "keep"), nil, 0o600)
	old := time.Now().Add(-2 * time.Hour)
	os.Chtimes(a, old, old)
	os.Chtimes(b, old, old)
	if _, err := s.pasteDir(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a); err == nil {
		t.Error("empty folder kept")
	}
	if _, err := os.Stat(b); err != nil {
		t.Error("folder with a file removed")
	}
	s.Roots = []string{t.TempDir()}
	if _, err := s.pasteDir(); err != ErrOutside {
		t.Error("paste outside the allowed folders:", err)
	}
}
