//go:build windows

package files

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Junctions need no special rights on Windows, so they are the realistic
// way to point a folder inside a shared root at somewhere else.
func TestSandboxJunction(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0o600)
	j := filepath.Join(root, "junc")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, outside).CombinedOutput(); err != nil {
		t.Skipf("can't create a junction: %v %s", err, out)
	}
	s := &Sandbox{Roots: []string{root}}
	for _, p := range []string{j, filepath.Join(j, "secret"), filepath.Join(j, "new")} {
		if _, err := s.Resolve(p); err == nil {
			t.Errorf("%q accepted through a junction", p)
		}
	}
}
