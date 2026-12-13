package webui

import (
	"io"
	"io/fs"
	"strings"
	"time"
)

type memFile struct {
	*strings.Reader
	name string
	size int64
}

func newMem(name, s string) *memFile {
	return &memFile{Reader: strings.NewReader(s), name: name, size: int64(len(s))}
}

func (m *memFile) Stat() (fs.FileInfo, error)         { return m, nil }
func (m *memFile) Close() error                       { return nil }
func (m *memFile) Name() string                       { return m.name }
func (m *memFile) Size() int64                        { return m.size }
func (m *memFile) Mode() fs.FileMode                  { return 0o444 }
func (m *memFile) ModTime() time.Time                 { return time.Time{} }
func (m *memFile) IsDir() bool                        { return false }
func (m *memFile) Sys() any                           { return nil }
func (m *memFile) ReadDir(int) ([]fs.DirEntry, error) { return nil, io.EOF }
