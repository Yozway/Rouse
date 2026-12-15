package files

import (
	"os"
	"path/filepath"
	"testing"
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
