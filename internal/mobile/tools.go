//go:build tools

// Keeps golang.org/x/mobile pinned in go.mod so `make aar` uses a known version.
package mobile

import _ "golang.org/x/mobile/bind"
