#!/bin/sh
# Rouse installer for Linux (incl. Raspberry Pi) and macOS.
#
#   Install (no Hub, sign in with Tailscale):
#                curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh | sudo sh
#   Join a Hub:        curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh | sudo sh -s -- --hub http://old-phone:8765 --code ABCD-EFGH-JK
#   Make this the Hub: curl -fsSL …/install.sh | sudo sh -s -- --as-hub
#   Remove:            curl -fsSL …/install.sh | sudo sh -s -- --uninstall
#
# It downloads the right binary from the latest GitHub release, checks its
# SHA-256 against SHA256SUMS.txt, installs it, joins the Hub and starts the service.
set -eu

REPO="Yozway/Rouse"
VERSION="${ROUSE_VERSION:-latest}"
HUB="" CODE="" AS_HUB=0 UNINSTALL=0

while [ $# -gt 0 ]; do
  case "$1" in
    --hub) HUB="$2"; shift 2 ;;
    --code) CODE="$2"; shift 2 ;;
    --as-hub) AS_HUB=1; shift ;;
    --uninstall) UNINSTALL=1; shift ;;
    --version) VERSION="$2"; shift 2 ;;
    *) echo "Unknown option: $1" >&2; exit 2 ;;
  esac
done

say() { printf '\033[1;33m›\033[0m %s\n' "$*"; }
ok() { printf '\033[1;32m✓\033[0m %s\n' "$*"; }
die() { printf '\033[1;31m✗\033[0m %s\n' "$*" >&2; exit 1; }

[ "$(id -u)" -eq 0 ] || die "Please run with sudo (the command from the dashboard already includes it)."

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  armv7l|armv7*|armv6l) ARCH=armv7 ;;
  *) die "This processor ($(uname -m)) isn't supported yet." ;;
esac
case "$OS" in
  linux) BIN_DIR=/usr/local/bin ;;
  darwin) BIN_DIR=/usr/local/bin; APP=/Applications/Rouse.app ;;
  *) die "Use install.ps1 on Windows." ;;
esac
ASSET="rouse-$OS-$ARCH"

if [ "$UNINSTALL" -eq 1 ]; then
  if command -v rouse >/dev/null 2>&1; then rouse service uninstall || true; fi
  rm -f "$BIN_DIR/rouse"
  [ "$OS" = darwin ] && rm -rf "$APP"
  ok "Rouse removed. Settings stay in /var/lib/rouse (Linux) or /Library/Application Support/Rouse (macOS); delete that folder to forget this device."
  exit 0
fi

if [ "$VERSION" = latest ]; then BASE="https://github.com/$REPO/releases/latest/download"; else BASE="https://github.com/$REPO/releases/download/$VERSION"; fi
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

fetch() { if command -v curl >/dev/null 2>&1; then curl -fsSL "$1" -o "$2"; else wget -qO "$2" "$1"; fi; }

say "Downloading Rouse for $OS/$ARCH…"
fetch "$BASE/$ASSET" "$TMP/rouse" || die "Couldn't download $ASSET. Check the internet connection."
fetch "$BASE/SHA256SUMS.txt" "$TMP/SHA256SUMS.txt" || die "Couldn't download the checksum list."
WANT=$(grep " $ASSET\$" "$TMP/SHA256SUMS.txt" | awk '{print $1}')
[ -n "$WANT" ] || die "$ASSET isn't listed in SHA256SUMS.txt."
if command -v sha256sum >/dev/null 2>&1; then GOT=$(sha256sum "$TMP/rouse" | awk '{print $1}'); else GOT=$(shasum -a 256 "$TMP/rouse" | awk '{print $1}'); fi
[ "$WANT" = "$GOT" ] || die "The download is damaged (checksum mismatch). Try again."
ok "Download verified"

chmod 755 "$TMP/rouse"
if [ "$OS" = darwin ]; then
  # The screen-capture helper lives in an app bundle so macOS remembers its permissions.
  mkdir -p "$APP/Contents/MacOS"
  cp "$TMP/rouse" "$APP/Contents/MacOS/rouse"
  cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleIdentifier</key><string>dev.rouse.agent</string>
  <key>CFBundleName</key><string>Rouse</string>
  <key>CFBundleExecutable</key><string>rouse</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
  xattr -dr com.apple.quarantine "$APP" 2>/dev/null || true
  codesign --force --deep -s - "$APP" 2>/dev/null || true
  mkdir -p "$BIN_DIR"
  ln -sf "$APP/Contents/MacOS/rouse" "$BIN_DIR/rouse"
else
  install -m 755 "$TMP/rouse" "$BIN_DIR/rouse"
fi
ok "Installed $("$BIN_DIR/rouse" version)"

if [ -n "$CODE" ]; then
  [ -n "$HUB" ] || die "--code needs --hub too."
  "$BIN_DIR/rouse" enroll "$HUB" "$CODE"
  "$BIN_DIR/rouse" service install
elif [ "$AS_HUB" -eq 1 ]; then
  "$BIN_DIR/rouse" service install --hub
  sleep 2
  "$BIN_DIR/rouse" setup-code || true
else
  "$BIN_DIR/rouse" service install --peer
  command -v tailscale >/dev/null 2>&1 || [ -x /Applications/Tailscale.app/Contents/MacOS/Tailscale ] || \
    say "Install Tailscale (tailscale.com/download) and sign in, so your other devices can reach this one."
  ok "Open http://localhost:8765 here, or this device's Tailscale name with :8765 from your other devices. Rouse signs you in with Tailscale."
fi

# Optional extras that make remote desktop better.
if [ "$OS" = linux ]; then
  command -v ffmpeg >/dev/null 2>&1 || say "Tip: install ffmpeg for smoother remote desktop (H.264), e.g. sudo apt install ffmpeg"
  if [ -n "${WAYLAND_DISPLAY:-}" ] || loginctl show-session "$(loginctl | awk 'NR==2{print $1}')" -p Type 2>/dev/null | grep -q wayland; then
    say "Tip: on Wayland, install gstreamer1.0-pipewire (or gst-plugin-pipewire) for remote desktop."
  fi
fi
if [ "$OS" = darwin ]; then
  say "macOS will ask for Screen Recording and Accessibility the first time someone connects. Allow both for \"Rouse\" in System Settings → Privacy & Security."
fi
ok "Done. This device shows up in your dashboard in a few seconds."
