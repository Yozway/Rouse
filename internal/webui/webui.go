// Package webui embeds the built dashboard (web/dist is copied here by
// `make web`). When it's missing, a small page explains how to build it.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:dist
var dist embed.FS

const missing = `<!doctype html><meta charset="utf-8"><title>Rouse</title>
<body style="font:16px system-ui;background:#0B0D12;color:#EEF0F4;display:grid;place-items:center;height:100vh;margin:0">
<div style="max-width:30rem"><h1>Rouse is running</h1><p>The dashboard wasn't built into this binary. Run <code>make build</code> (or download a release build).</p></div>`

// FS returns the dashboard files.
func FS() http.FileSystem {
	sub, _ := fs.Sub(dist, "dist")
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return placeholder{}
	}
	return http.FS(sub)
}

type placeholder struct{}

func (placeholder) Open(name string) (http.File, error) {
	return http.FS(fakeFS{}).Open(name)
}

type fakeFS struct{}

func (fakeFS) Open(name string) (fs.File, error) {
	if name == "." || name == "index.html" {
		return newMem("index.html", missing), nil
	}
	return nil, fs.ErrNotExist
}
