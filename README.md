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
| 🖥️ **Take control** | Full remote desktop with mouse, keyboard and clipboard. Phone-friendly trackpad mode |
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
   Your phone / laptop (anywhere) ──▶  Rouse Hub at home  ──▶  all your devices
             any browser               (old phone, Pi, or       (Rouse installed)
                                        always-on PC)
```

- Install **Rouse** on every device you want to control.
- Pick one always-on device to be the **Hub**. An old Android phone on a charger is perfect.
- Open the dashboard in any browser and add it to your home screen.

## What works where

| | Windows | Linux / Pi | macOS | Android | iPhone / iPad |
|---|:-:|:-:|:-:|:-:|:-:|
| Use the dashboard | ✅ | ✅ | ✅ | ✅ | ✅ |
| Be the Hub | ✅ | ✅ | ✅ | ✅ | — |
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
| 📱 **Android phone** (Hub, or a phone you want to control) | Download **[rouse-android.apk](https://github.com/Yozway/Rouse/releases/latest/download/rouse-android.apk)** on the phone and install it |
| 🪟 **Windows PC / laptop** (almost all PCs) | Don't download anything by hand: in the dashboard tap **Add device → Windows** and paste the command into PowerShell (admin). It picks the right file. Manual: [rouse-windows-amd64.exe](https://github.com/Yozway/Rouse/releases/latest/download/rouse-windows-amd64.exe) |
| 🪟 Windows on ARM (Surface Pro X, Snapdragon laptops) | Same command. Manual: [rouse-windows-arm64.exe](https://github.com/Yozway/Rouse/releases/latest/download/rouse-windows-arm64.exe) |
| 🐧 **Linux PC** | **Add device → Linux** and paste the command in a terminal. Manual: [rouse-linux-amd64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-linux-amd64) |
| 🍓 Raspberry Pi 4/5 (64-bit OS) | Same command. Manual: [rouse-linux-arm64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-linux-arm64) |
| 🍓 Raspberry Pi 2/3 (32-bit OS) | Same command. Manual: [rouse-linux-armv7](https://github.com/Yozway/Rouse/releases/latest/download/rouse-linux-armv7) |
| 🍎 **Mac with Apple chip** (M1–M4) | **Add device → Mac** and paste the command in Terminal. Manual: [rouse-darwin-arm64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-darwin-arm64) |
| 🍎 Mac with Intel chip | Same command. Manual: [rouse-darwin-amd64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-darwin-amd64) |
| 📱 **iPhone / iPad**, or any device you only use as a remote | Nothing to download. Open the dashboard in the browser and **Add to Home Screen** |

Not sure which Windows/Mac you have? Windows: *Settings → System → About → System type*. Mac: *Apple menu → About This Mac → Chip*.

The install commands check every file against [SHA256SUMS.txt](https://github.com/Yozway/Rouse/releases/latest/download/SHA256SUMS.txt). Builds aren't code-signed, so Windows/macOS may warn once ([how to continue](https://github.com/Yozway/Rouse/blob/main/docs/guides/03-add-windows.md)).

## Get started (about 20 minutes)

1. [Before you start: Tailscale](docs/guides/01-getting-started.md)
2. [Set up your Hub](docs/guides/02-set-up-the-hub.md)
3. Add your devices: [Windows](docs/guides/03-add-windows.md) · [Linux & Raspberry Pi](docs/guides/04-add-linux-and-pi.md) · [Mac](docs/guides/05-add-mac.md) · [Android](docs/guides/06-add-android.md)
4. [Prepare your PC for Wake-on-LAN](docs/guides/07-wake-on-lan.md)
5. [Use Rouse from anywhere](docs/guides/08-use-rouse-anywhere.md)
6. [Set up alerts](docs/guides/09-alerts.md)

Stuck? → [Troubleshooting](docs/guides/10-troubleshooting.md). Gaming? → [Game streaming tips](docs/guides/11-game-streaming.md).

## Security

Rouse can fully control your devices, so it's built to be careful:
- Everyone signs in with a username and password. Roles and device groups decide who can do what.
- Devices join with one-time codes and are verified with cryptographic keys. Any device can be **disconnected** instantly.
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
