<p align="center">
  <img src="docs/images/logo.svg" width="96" alt="Rouse logo">
</p>

<h1 align="center">Rouse</h1>
<p align="center"><b>Wake, watch, and take control of all your devices. One app.</b></p>

<p align="center">
  <a href="https://github.com/Yozway/Rouse/releases/latest">Download</a> ·
  <a href="docs/guides/01-getting-started.md">Get started</a> ·
  <a href="docs/guides/10-troubleshooting.md">Troubleshooting</a>
</p>

<p align="center">
  <img src="docs/images/hero-dashboard.png" width="860" alt="Rouse dashboard showing four devices">
</p>

---

Rouse is a free, open-source, self-hosted control center for **your own** computers and phones. Open one dashboard from **any browser** (iPhone, Android, Windows, Mac, Linux), from anywhere, and:

| | |
|---|---|
| ⏻ **Wake** | Turn on PCs that are off or asleep (Wake-on-LAN), even when you're away from home |
| 📈 **Monitor** | Live CPU, GPU, RAM, temperatures, disks, network, battery, and uptime |
| 🖥️ **Take control** | Full remote desktop with mouse and keyboard. Copy on your computer, Ctrl+V on the remote one: text, screenshots, files. Phone-friendly trackpad mode |
| ⌨️ **Terminal** | A real shell (PowerShell, bash, zsh) right in your browser |
| 📁 **Files** | Browse, upload, and download, with resumable transfers |
| 🔌 **Power** | Sleep, restart, shut down, lock |
| 🔔 **Alerts** | Offline, overheating, disk full, battery low → Telegram or Discord |
| 🧰 **Automate** | Run a script on many devices at once, scheduled wake and shutdown |
| 💬 **Message** | Chat with whoever is at a device; tags, notes and a 7-day power timeline |
| 👥 **People** | Accounts with roles (Owner, Admin, Operator, Viewer) and per-group rights |

**No cloud. No port forwarding.** Your devices talk to each other privately over [Tailscale](https://tailscale.com).

## How it works

```
   Your phone / laptop (anywhere)  ──▶  any of your devices running Rouse  ──▶  all the others
        browser or Rouse app             (whichever one is on)                (found via Tailscale)
```

- Install **Tailscale** and **Rouse** on every device, all signed in to **the same Tailscale account**.
- There is **no Hub** and **no Rouse password**. Your Tailscale account is your sign-in, and the devices find each other on their own.
- Open the dashboard on any device that's on: the Rouse app on Android, or `http://<device-name>:8765` in a browser. You see all of them.
- **Nothing has to stay on.** To wake a PC that's off, Rouse asks any of your devices that happens to be on at home to send the wake-up signal. If none is, see [other ways to wake it](docs/guides/07-wake-on-lan.md#when-nothing-else-is-on-at-home).

## What works where

| | Windows | Linux / Pi | macOS | Android | iPhone / iPad |
|---|:-:|:-:|:-:|:-:|:-:|
| Use the dashboard | ✅ | ✅ | ✅ | ✅ | ✅ |
| Serve the dashboard | ✅ | ✅ | ✅ | ✅ | — |
| Wake other devices | ✅ | ✅ | ✅ | ✅ | — |
| Wake from off | ✅ | ✅ | sleep only | — | — |
| Monitor | ✅ | ✅ | ✅ | ✅ | — |
| Remote desktop | ✅ | ✅ | ✅* | ✅* | — |
| Terminal & files | ✅ | ✅ | ✅ | ✅* | — |
| Power actions | ✅ | ✅ | ✅ | lock only | — |

\* Needs a one-time permission setup on that device. iPhones and iPads can control everything, but Apple doesn't allow them to be controlled.

## Download

All files are on the [latest release](https://github.com/Yozway/Rouse/releases/latest). The links below always point to the newest version.

| Your device | What to do |
|---|---|
| 📱 **Android phone** | Download **[rouse-android.apk](https://github.com/Yozway/Rouse/releases/latest/download/rouse-android.apk)** on the phone and install it |
| 🪟 **Windows PC / laptop** (almost all PCs) | Download **[Rouse-Setup.exe](https://github.com/Yozway/Rouse/releases/latest/download/Rouse-Setup.exe)** and double-click it. Or paste `irm https://github.com/Yozway/Rouse/releases/latest/download/install.ps1 \| iex` into PowerShell (admin). Manual: [rouse-windows-amd64.exe](https://github.com/Yozway/Rouse/releases/latest/download/rouse-windows-amd64.exe) |
| 🪟 Windows on ARM (Surface Pro X, Snapdragon laptops) | Use the PowerShell command. Manual: [rouse-windows-arm64.exe](https://github.com/Yozway/Rouse/releases/latest/download/rouse-windows-arm64.exe) |
| 🐧 **Linux PC** | Paste `curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh \| sudo sh` in a terminal. Manual: [rouse-linux-amd64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-linux-amd64) |
| 🍓 Raspberry Pi 4/5 (64-bit OS) | Same command. Manual: [rouse-linux-arm64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-linux-arm64) |
| 🍓 Raspberry Pi 2/3 (32-bit OS) | Same command. Manual: [rouse-linux-armv7](https://github.com/Yozway/Rouse/releases/latest/download/rouse-linux-armv7) |
| 🍎 **Mac with Apple chip** (M1–M4) | Paste the same `curl … \| sudo sh` command in Terminal. Manual: [rouse-darwin-arm64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-darwin-arm64) |
| 🍎 Mac with Intel chip | Same command. Manual: [rouse-darwin-amd64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-darwin-amd64) |
| 📱 **iPhone / iPad**, or any device you only use as a remote | Nothing to download. Install Tailscale, open `http://<any-device-name>:8765` and **Add to Home Screen** |

Not sure which Windows/Mac you have? Windows: *Settings → System → About → System type*. Mac: *Apple menu → About This Mac → Chip*.

Every install also works from the dashboard: **Add device** shows the right file or command. The install commands check every file against [SHA256SUMS.txt](https://github.com/Yozway/Rouse/releases/latest/download/SHA256SUMS.txt). Builds aren't code-signed, so Windows/macOS may warn once ([how to continue](https://github.com/Yozway/Rouse/blob/main/docs/guides/03-add-windows.md)).

## Get started (about 15 minutes)

1. [Before you start: Tailscale](docs/guides/01-getting-started.md)
2. [Install Rouse on your devices](docs/guides/02-install-rouse.md)
3. Device notes: [Windows](docs/guides/03-add-windows.md) · [Linux & Raspberry Pi](docs/guides/04-add-linux-and-pi.md) · [Mac](docs/guides/05-add-mac.md) · [Android](docs/guides/06-add-android.md)
4. [Prepare your PC for Wake-on-LAN](docs/guides/07-wake-on-lan.md)
5. [Use Rouse from anywhere](docs/guides/08-use-rouse-anywhere.md)
6. [Set up alerts](docs/guides/09-alerts.md)

Already running Rouse with a Hub (v0.9)? It keeps working. See [the older Hub setup](docs/guides/02-set-up-the-hub.md) and how to switch.

Stuck? → [Troubleshooting](docs/guides/10-troubleshooting.md). Gaming? → [Game streaming tips](docs/guides/11-game-streaming.md).

## Security

Rouse can fully control your devices, so it's built to be careful:
- You sign in with your **Tailscale account**: only devices signed in to your tailnet can open Rouse at all. Other people get access only if you share devices with them in Tailscale **and** add their login in Rouse. Roles and device groups decide who can do what.
- Devices only link up with other devices of the same Tailscale account. Any device can be **disconnected** instantly, everywhere.
- Every device decides for itself whether it can be controlled. Its own switches always win over the dashboard.
- Everything travels over Tailscale's encrypted network. **Never port-forward Rouse to the internet.**
- Someone at a controlled device always sees when a remote session is active. Optional "Ask before remote control".
- Every action is recorded in the Activity log.

Found a vulnerability? See [SECURITY.md](SECURITY.md).

## Build it yourself

Every release is built by GitHub Actions. Fork the repo, push a tag, and you get installers for every platform. 

```bash
make            # dashboard + rouse binary for this machine (needs Go and Node 22)
make dev        # Hub with 4 fake devices on http://localhost:8765
make android    # Android APK (needs the Android SDK + NDK)
```

Releases are **not code-signed** (Windows SmartScreen and macOS Gatekeeper will warn once; the guides show how to get past it). Every download is listed in `SHA256SUMS.txt`, which the installers check. See [CONTRIBUTING.md](CONTRIBUTING.md) for how the code is laid out.

## License

MIT © Rouse contributors
