//go:build !windows

package files

import "path/filepath"

func resolveLinks(p string) (string, error) { return filepath.EvalSymlinks(p) }
