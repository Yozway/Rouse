# 5 · Add a Mac

Time: about 5 minutes (including the one-time permissions). macOS 13 Ventura or newer.

## Steps

1. Make sure Tailscale is running and signed in (menu bar icon).
2. On your dashboard: **＋ Add device → Mac**. Tap **Copy**.
3. Open **Terminal** (press ⌘ Space, type *Terminal*, press Enter), paste the command and press Enter. Enter your Mac password when asked (nothing shows while typing; that's normal).
4. Your dashboard shows **"Connected!"** Name it and tap **Done**.

The installer puts **Rouse.app** in Applications (so macOS permissions have a name to show) and links `/usr/local/bin/rouse` to it. Rouse isn't code-signed by Apple; if macOS blocks it, go to **System Settings → Privacy & Security → Open Anyway**.

**Smoother video (optional):** `brew install ffmpeg`, then restart Rouse. Remote desktop then uses H.264 with Apple's VideoToolbox.

**Any Tailscale works:** the App Store app, the download from tailscale.com, or Homebrew. If you can't sign in to Rouse on the Mac, run `sudo rouse doctor` in Terminal; it says whether Rouse can reach Tailscale.

## Allow remote control (one time)

macOS requires you to approve two permissions **on the Mac itself**. Do this before you leave home.

1. Open **System Settings → Privacy & Security → Screen & System Audio Recording** (or **Screen Recording**). Turn **Rouse** on.
2. Go to **Privacy & Security → Accessibility**. Turn **Rouse** on.
3. If macOS asks to quit and reopen Rouse, click **Later**. Rouse restarts itself.


> Rouse turns on **"Ask before remote control"** for Macs by default. Turn it off in the device's settings on your dashboard if you want unattended access.

## Waking a Mac
Macs can be woken **from sleep** (not from fully shut down):
**System Settings → Energy** (or **Battery → Options**) → turn on **"Wake for network access"**. Keep the Mac on a cable if possible.

## Uninstall
Dashboard → device → **Settings → Remove device**, or run `curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh | sudo sh -s -- --uninstall`.
