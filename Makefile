# Rouse build. `make` builds the dashboard and the rouse binary for this machine.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
GO ?= go
CGO ?= 0
GOBIN_DIR := $(shell $(GO) env GOPATH)/bin

.PHONY: all web build test vet dev clean cross icons aar android

all: web build

# Builds web/dist and copies it into internal/webui/dist, where the Go binary embeds it.
web:
	cd web && npm ci --no-audit --no-fund && npm run build
	node web/scripts/sync-dist.mjs

build:
	CGO_ENABLED=$(CGO) $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/rouse ./cmd/rouse

test:
	$(GO) test ./...
	cd web && npm run typecheck && npm test

vet:
	$(GO) vet ./...

# Dev loop: terminal 1 `make dev`, terminal 2 `cd web && npm run dev` (http://localhost:5173).
dev:
	$(GO) run ./cmd/rouse hub --dev --dev-fake-devices 4 --data ./.devdata

icons:
	python3 web/scripts/icons.py

# Release-style cross builds without cgo. macOS needs cgo for screen capture, so build it on a Mac (CI does).
cross: web
	GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/rouse-linux-amd64 ./cmd/rouse
	GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/rouse-linux-arm64 ./cmd/rouse
	GOOS=linux   GOARCH=arm GOARM=7 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/rouse-linux-armv7 ./cmd/rouse
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS) -H windowsgui" -o bin/rouse-windows-amd64.exe ./cmd/rouse
	GOOS=windows GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS) -H windowsgui" -o bin/rouse-windows-arm64.exe ./cmd/rouse

# Android: needs the Android SDK + NDK (ANDROID_HOME, ANDROID_NDK_HOME) and gomobile.
# `make aar` builds the Go core into android/app/libs/rouse.aar; `make android` then builds the debug APK.
aar:
	$(GO) install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
	PATH="$(GOBIN_DIR):$(PATH)" gomobile init
	PATH="$(GOBIN_DIR):$(PATH)" gomobile bind -target=android/arm64,android/arm -androidapi 26 -javapkg dev.rouse.core \
		-ldflags "-s -w -X github.com/yozway/rouse/internal/mobile.Version=$(VERSION)" \
		-o android/app/libs/rouse.aar ./internal/mobile

android: aar
	cd android && ./gradlew assembleDebug
	@echo "APK: android/app/build/outputs/apk/debug/app-debug.apk"

clean:
	node web/scripts/sync-dist.mjs --clean
	go clean
