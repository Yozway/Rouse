# Rouse: Product Spec

## 1. Vision

**All your devices, one tap away.** Rouse lets anyone wake, watch, and fully control their own computers and phones from any browser, without accounts, cloud services, port forwarding, or juggling five different apps.

**North-star test:** A first-timer who has never heard of Wake-on-LAN can install Rouse on an old phone (Hub) and their gaming PC (Agent), then, from their iPhone on mobile data, wake the PC, check its temperatures, and take control of its desktop, **in under 20 minutes**, following only the guides.

## 2. Users

| Persona | Situation | Top needs |
|---|---|---|
| **Gamer / power user** (primary) | Gaming PC + laptop + old phone at home | Wake from anywhere, check temps, remote in, fix things fast |
| **Student / remote worker** | Leaves a desktop or Linux box at home | Files and terminal from a laptop, wake on demand |
| **Homelabber** | Pi, NAS, servers | Monitoring, alerts, terminal, scripting |
| **Family helper** | Looks after parents' PCs | Simple remote desktop, alerts, easy setup for non-technical people |

## 3. Vocabulary (use exactly in UI and docs)

| Term | Meaning | Don't say |
|---|---|---|
| **Device** | Anything Rouse controls (PC, Mac, Pi, phone) | node, endpoint, host |
| **Hub** | The always-on device that runs the dashboard | server, controller |
| **Agent** | Rouse running on a device (shown to users as "Rouse is installed") | client, daemon |
| **Dashboard** | The web app you open in a browser | portal, console |
| **Online / Offline / Asleep / Waking…** | Device state | reachable, up/down |
| **Wake** | Turn on via the network | magic packet (except in help text) |
| **Take control** | Remote desktop | RDP, VNC |
| **Terminal** | Shell in the browser | console, PTY |
| **Pair** | Let a browser use the Dashboard | authenticate |
| **Add device** | Enroll a new Agent | provision, register |
| **Alert** | Notification rule or event | trigger, hook |

## 4. Platform capability matrix

✅ = full, 🟡 = works with limits (see note), ❌ = not possible on that OS, 🔜 = later phase

| Capability | Windows | Linux / Pi | macOS | Android | iOS |
|---|---|---|---|---|---|
| Open dashboard (controller) | ✅ | ✅ | ✅ | ✅ | ✅ |
| Run as Hub | ✅ | ✅ | ✅ | ✅ | ❌ |
| Be woken (Wake-on-LAN) | ✅ | ✅ | 🟡 sleep only¹ | ❌ | ❌ |
| Send wake for others (waker) | ✅ | ✅ | ✅ | ✅ | ❌ |
| Live monitoring | ✅ | ✅ | ✅ | ✅ | ❌ |
| GPU stats | 🟡² | 🟡² | 🟡² | ❌ | ❌ |
| Sleep / restart / shut down | ✅ | ✅ | ✅ | ❌³ | ❌ |
| Lock | ✅ | ✅ | ✅ | ✅ | ❌ |
| Remote desktop: view | ✅ | ✅ X11 / 🟡 Wayland⁴ | 🟡⁵ | 🟡⁶ | ❌ |
| Remote desktop: control | ✅ | ✅ X11 / 🟡 Wayland⁴ | 🟡⁵ | 🟡⁶ | ❌ |
| Login screen / UAC control | 🔜 | 🔜 | 🔜 | ❌ | ❌ |
| Terminal | ✅ PowerShell/cmd | ✅ | ✅ | 🟡 app sandbox⁷ | ❌ |
| Files | ✅ | ✅ | ✅ | 🟡⁸ | ❌ |
| Clipboard sync (in remote desktop) | ✅ | ✅ | ✅ | 🟡 | ❌ |
| Alerts (as source) | ✅ | ✅ | ✅ | ✅ | ❌ |
| Receive alerts | ✅ | ✅ | ✅ | ✅ | ✅ (Telegram/ntfy, or Web Push via home-screen app over HTTPS) |

Notes:
1. Macs wake from sleep with "Wake for network access", not from full shutdown.
2. NVIDIA via `nvidia-smi`/NVML everywhere it's installed. AMD/Intel on Linux via sysfs/hwmon. AMD/Intel on Windows only if LibreHardwareMonitor is present (optional integration). Apple Silicon GPU usage via `powermetrics` needs root, so it's optional.
3. Without root, Android doesn't allow apps to power off or reboot.
4. Wayland requires the xdg-desktop-portal RemoteDesktop/ScreenCast portals. The user approves once; a restore token is kept when the portal supports it.
5. Requires the user to grant Screen Recording + Accessibility once in System Settings.
6. Screen view requires a consent tap on the phone per session (MediaProjection). Control requires enabling Rouse's Accessibility service (with "Allow restricted settings" on Android 13+ for sideloaded apps).
7. Shell runs as the Rouse app user. It can't touch other apps' data without root.
8. Shared storage via "All files access" (sideloaded build) or the Storage Access Framework.

## 5. Features

### 5.1 MVP (v1.0)

**Dashboard (browser)**
- **Home:** a grid/list of all devices with status, a live mini-stat strip (CPU, RAM, temp or battery), and quick actions (Wake / Take control / ⋯).
- **Device page** with tabs: **Overview** (live charts), **Control** (remote desktop), **Terminal**, **Files**, **Power**, **Settings**.
- **Add device** wizard: choose the platform, get a one-line install command or a QR code that already contains the enrollment code. The new device appears live in the dashboard.
- **Pair a browser** by scanning a QR from the Hub or from any already-paired browser.
- **Alerts** page: rules, channels, history.
- **Activity log:** who did what, from which browser, when (power actions, control sessions, terminal, file changes).
- Settings: Hub info, paired browsers (revoke), theme, security options.
- Installable to the home screen. Light/dark. 320 px to 4K. Keyboard and screen-reader accessible.

**Agent (every platform)**
- Enrolls with a one-time code. After that it connects to the Hub automatically and reconnects forever.
- Streams metrics: every 2 s while anyone is viewing that device, every 30 s otherwise (stored for history).
- Executes power actions, wake requests (as waker), file operations, terminal sessions, and remote desktop sessions.
- Starts on boot. Runs headless. Shows a tray/notification indicator while a remote session is active (**always visible to the person at the device**).
- **Session privacy controls** (per device, set locally on that device and also visible in the dashboard):
  - "Ask before remote control": a prompt on the device must be accepted. **Default ON for Android and macOS, OFF for Windows/Linux** (set during install, changeable).
  - "Allow unattended control" toggle.
  - "Pause Rouse" (temporarily disables all remote actions except monitoring).

**Hub**
- Everything an Agent does, plus: serves the Dashboard, stores devices, metrics history (7 days at 1-min resolution by default), alert rules, and the activity log.
- Wakes offline PCs. It picks the best waker: an online Agent on the same subnet as the target, else the Hub itself.
- Evaluates alerts and delivers them through the configured channels.

**Remote desktop (MVP quality bar)**
- 1080p at ≥ 20 fps on LAN/Tailscale with JPEG tiles; ≥ 30–60 fps after hardware H.264 (milestone 9).
- Mouse, keyboard (including Ctrl+Alt+Del button on Windows, special-key toolbar on mobile), scroll, clipboard text sync.
- Multi-monitor switcher.
- Touch-friendly on phones: trackpad mode (default) or direct-touch mode, pinch zoom, on-screen keyboard button.
- Quality modes: Auto / Sharp / Smooth / Data saver.
- Stats overlay (fps, bitrate, latency) toggled with one button.

**Terminal**
- xterm.js in the browser. Windows: PowerShell (default) or cmd via ConPTY. Linux/macOS: the user's login shell via a PTY. Android: `/system/bin/sh` in the app sandbox.
- Copy/paste, resize, font size, mobile key bar (Esc, Tab, Ctrl, arrows).

**Files**
- Browse, breadcrumb navigation, upload (drag-drop, resumable chunked), download (folders as zip), rename, delete (to trash where the OS supports it), new folder, search within the current folder.

**Alerts (built-in rules, all editable)**
- Device offline for more than N min (default 5)
- CPU or GPU temperature above X °C for more than N min (defaults 90 °C / 2 min)
- Disk above X % full (default 90 %)
- Android battery below X % and not charging (default 15 %)
- Device came online / went to sleep (off by default)
- A remote control session started (on by default, so you're told if anyone takes control)
- Channels: Web Push (HTTPS only), Telegram bot, ntfy topic, Discord webhook. Quiet hours. Test-send button.

### 5.2 v1.x
- Hardware H.264 everywhere, with adaptive bitrate (milestone 9).
- Windows login screen + UAC control (SYSTEM helper on the secure desktop).
- Audio streaming in remote desktop.
- File drag-and-drop into the remote desktop.
- Scheduled actions (wake at 18:00 on weekdays, shut down at 02:00).
- "Open in Moonlight" quick action for game streaming.
- Scripts library: saved commands to run on one or many devices.
- Multiple languages (English first, Vietnamese second; strings are i18n-ready from day one).
- Multi-user with roles (owner / viewer).

### 5.3 Non-goals
- No public cloud relay, accounts, telemetry, or ads.
- No exposing the Hub or Agents to the public internet; the docs warn against port forwarding.
- No controlling devices you don't own: no stealth mode. The session indicator can't be hidden.
- No iOS agent (platform limitation).

## 6. User stories & acceptance criteria

**US1 – First run (north star)**
- [ ] Hub install on an old Android phone, Agent on Windows, control from iPhone over 4G: ≤ 20 min, guides only.
- [ ] No typing of IPs, ports, or tokens. QR codes and one-line commands carry everything.
- [ ] Every error says **what happened + what to do next**.

**US2 – Add a device**
- [ ] Add device → pick a platform → copy one command (or scan a QR) → the device appears on the dashboard within 10 s of the Agent starting, with a celebratory "Connected" state.
- [ ] Enrollment codes are single use and expire in 15 min, with a visible countdown.

**US3 – Wake and take control**
- [ ] Tap Wake → "Waking…" with a progress ring and elapsed time → becomes Online automatically when the Agent reconnects (or a port check succeeds).
- [ ] After 2 min without success: a "Didn't wake up" state with the 3 most likely causes and a troubleshooting link.
- [ ] Once Online, "Take control" opens the remote desktop in ≤ 3 s on Tailscale.

**US4 – Monitoring and alerts**
- [ ] Live charts update every 2 s while visible. History for 24 h / 7 d.
- [ ] Overheat alert reaches Telegram within 30 s of the condition being met.

**US5 – Security**
- [ ] Revoking a browser or removing a device takes effect immediately (open sessions are dropped within 2 s).
- [ ] Every control/terminal/file/power action appears in the Activity log.
- [ ] A person sitting at a controlled device always sees that a session is active.

## 7. Quality targets
- Dashboard initial JS+CSS < 90 KB gzipped. Terminal (xterm.js) and remote-desktop viewer are lazy-loaded chunks.
- First paint < 1 s on a 2018 mid-range Android over Tailscale.
- Agent idle: < 1 % CPU, < 40 MB RAM (desktop); Android battery drain < 2 %/day when not streaming.
- Remote desktop input latency (LAN): < 50 ms with H.264, < 90 ms with JPEG tiles.
- Go binary < 25 MB per platform.
