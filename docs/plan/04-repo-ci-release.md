# Rouse: Repo, CI & Releases

Goal: **anyone can fork the repo and get working builds for every platform from GitHub Actions**, without installing Android Studio, Xcode, or cross-compilers locally.

## 1. Repository layout

```
rouse/
├── .github/
│   ├── workflows/
│   │   ├── ci.yml              # every push/PR: lint, test, build check
│   │   ├── release.yml         # on tag v*: build everything, publish GitHub Release
│   │   └── pages.yml           # optional: docs site via GitHub Pages
│   ├── ISSUE_TEMPLATE/ (bug.yml, feature.yml, setup-help.yml)
│   └── PULL_REQUEST_TEMPLATE.md
├── core/                       # Go (see 02-architecture.md §2)
├── cmd/rouse/
├── web/
│   ├── src/ (api/, ui/, pages/, styles/, i18n/, lib/)
│   ├── public/ (icons, manifest.webmanifest)
│   ├── scripts/ (contrast.ts, size-check.ts)
│   └── vite.config.ts
├── android/
│   ├── app/ (src/main/java/…/rouse, res/, AndroidManifest.xml)
│   ├── gradle/ + gradlew
│   └── build.gradle.kts
├── packaging/
│   ├── windows/ (rouse.iss Inno Setup script, install.ps1)
│   ├── macos/ (Rouse.app template, Info.plist, entitlements.plist, build-pkg.sh)
│   ├── linux/ (install.sh, rouse.service, nfpm.yaml)
│   └── icons/
├── tests/contract/
├── docs/
│   ├── guides/                 # end-user guides (from this planning package)
│   ├── images/                 # screenshots used by guides
│   └── dev/                    # building locally, architecture summary
├── Makefile                    # make web, make core, make android, make dev, make test
├── go.work
├── LICENSE (MIT)
├── README.md
├── SECURITY.md                 # how to report vulnerabilities; threat model summary
├── CONTRIBUTING.md
└── CHANGELOG.md
```

## 2. Local development (for the maintainer)

```bash
make dev        # runs web dev server (Vite, :5173) + `rouse hub --dev --dev-fake-devices 4` (:8765) with proxy
make test       # go test ./... + web tests + contract tests against a dev hub
make build      # web build → embedded into the Go binary for this OS
make android    # needs JDK 17 + Android SDK + Go + gomobile locally (optional; CI does this)
```

`--dev` mode: verbose logs, CORS allowed from :5173, simulated devices with fake metrics, a test-pattern desktop, an echo terminal, and an in-memory filesystem. **Most UI work never needs a real second device.**

## 3. CI (`ci.yml`): every push and PR

Jobs run in parallel:
1. **go**: `ubuntu-latest`: `go vet`, `staticcheck`, `go test -race ./...`, and a cross-compile smoke build for `windows/amd64`, `linux/arm64` and `darwin/arm64` (these targets must build with `CGO_ENABLED=0`, using build tags to stub cgo-only backends).
2. **web**: `npm ci`, `eslint`, `tsc --noEmit`, `vitest`, `vite build`, `size-check` (fails if initial JS+CSS > 90 KB gz), `contrast` check.
3. **types**: run `tygo generate` and fail if `web/src/api/types.gen.ts` changed (Go ↔ TS drift).
4. **e2e**: build the hub with `--dev`, run the contract tests + Playwright (Chromium + WebKit) flows.
5. **android**: build the debug APK (proves the gomobile + Gradle pipeline still works). Upload as a workflow artifact for testers.

Cache: Go modules, npm, Gradle.

## 4. Releases (`release.yml`): on tag `v*.*.*`

```
web-build ──┬─▶ desktop builds (matrix) ─┐
            ├─▶ android build ───────────┼─▶ publish release (checksums, attestations, notes)
            └─▶ (web dist artifact) ─────┘
```

### 4.1 Desktop matrix

| Target | Runner | CGO | Output |
|---|---|---|---|
| windows/amd64 | `windows-latest` | off (DXGI via pure-Go COM calls) | `rouse-windows-amd64.zip`, `Rouse-Setup-x64.exe` (Inno Setup) |
| windows/arm64 | `windows-latest` (cross) | off | `rouse-windows-arm64.zip` |
| linux/amd64 | `ubuntu-latest` | off for MVP; on when VA-API lands | `rouse-linux-amd64.tar.gz`, `.deb`, `.rpm` (nfpm) |
| linux/arm64 (Pi 4/5) | `ubuntu-24.04-arm` | same | `rouse-linux-arm64.tar.gz`, `.deb` |
| linux/armv7 (older Pi) | `ubuntu-latest` (cross, `GOARM=7`) | off | `rouse-linux-armv7.tar.gz` |
| darwin/arm64 + amd64 | `macos-latest` | **on** (ScreenCaptureKit bridge) | `Rouse-macOS-universal.pkg` (lipo'd universal binary inside `Rouse.app`) |

- Each build embeds `web/dist` via `go:embed`, and the version via `-ldflags "-X main.version=${{ github.ref_name }}"`.
- **macOS signing:** ad-hoc (`codesign --force --deep -s -`) by default. If the repo secrets `APPLE_DEVELOPER_ID_P12`, `APPLE_P12_PASSWORD`, `APPLE_TEAM_ID`, `APPLE_ID`, `APPLE_APP_PASSWORD` exist, sign with Developer ID and notarize (`xcrun notarytool submit --wait`, then `stapler staple`). The guide explains the Gatekeeper "Open anyway" step for ad-hoc builds.
- **Windows signing:** unsigned by default (SmartScreen "More info → Run anyway" is explained in the guide). If `WINDOWS_CERT_PFX` and `WINDOWS_CERT_PASSWORD` exist, sign with `signtool`.

### 4.2 Android build
1. `actions/setup-java` (Temurin 17), `android-actions/setup-android`, `actions/setup-go`.
2. `go install golang.org/x/mobile/cmd/gomobile@latest && gomobile init`.
3. `gomobile bind -target=android/arm64,android/arm -androidapi 26 -o android/app/libs/rousecore.aar ./core/mobile`.
4. Copy `web/dist` → `android/app/src/main/assets/web/`.
5. **Signing:**
   - If secrets `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD` exist → `assembleRelease`, signed.
   - Otherwise → build a release APK signed with an auto-generated keystore, cached as a workflow artifact, and **warn loudly in the release notes** that updates won't install over each other until a permanent key is set.
   - Docs (`docs/dev/android-signing.md`) explain generating a keystore once with `keytool` and adding the secrets. **The same key must be used forever,** or users have to uninstall to update.
6. Outputs: `Rouse-android-<version>.apk` (universal) and per-ABI APKs.

### 4.3 Publishing
- `SHA256SUMS.txt` for every asset.
- `actions/attest-build-provenance` for supply-chain provenance (users can verify with `gh attestation verify`).
- Release notes: auto-generated from PR titles + a hand-written "Highlights" section in `CHANGELOG.md`.
- Also attach the install scripts (`install.sh`, `install.ps1`) to each release, so the one-line commands use `releases/latest/download/…` URLs, which are stable.

## 5. Install scripts

**`install.sh`** (Linux/Pi/macOS): POSIX sh, idempotent.
1. Detect OS and arch → download the right asset from `releases/latest` (or `--version`).
2. Verify the SHA-256 against `SHA256SUMS.txt`. Abort loudly on mismatch.
3. Linux: install to `/usr/local/bin/rouse`, create the `rouse` systemd service, and the XDG autostart entry for the session helper. macOS: install the `.pkg` (`installer -pkg`).
4. If `--hub` and `--code` are given, run `rouse enroll`, then `rouse service install && rouse service start`.
5. Print a friendly coloured summary: ✓ steps, the device name, "Look at your dashboard, your device should appear now."

**`install.ps1`** (Windows): checks it's elevated (else explains how to re-run as admin), downloads and verifies, runs the installer silently (`/VERYSILENT`), enrolls, starts the service, and adds a firewall rule for **Private** networks only (`New-NetFirewallRule -Profile Private`) plus the Tailscale interface.

## 6. Versioning & updates
- SemVer. Hub and Agents speak a `protocolVersion` integer in `hello`. A Hub accepts agents within ±1 protocol version and shows "Update available" otherwise.
- v1.0: agents check `api.github.com/repos/<your-username>/rouse/releases/latest` once a day and surface "Update available" in the dashboard with a one-click **Update** (downloads, verifies the SHA-256 + a minisign signature with the public key embedded in the binary, replaces itself, and restarts the service). Android: the dashboard links to the APK; Android's installer handles the rest.
- Release signing key for minisign: generated once by the maintainer; private key in the secret `MINISIGN_KEY`.

## 7. Repo hygiene
- Branch protection on `main`: CI must pass.
- Conventional commit-style PR titles (`feat:`, `fix:`, `docs:`) to make release notes readable.
- `SECURITY.md`: private vulnerability reporting via GitHub Security Advisories.
- Dependabot for Go modules, npm, Gradle, and GitHub Actions (weekly, grouped).
