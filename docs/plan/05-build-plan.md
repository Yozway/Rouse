# Rouse: Build Plan

Build in this order. Each milestone ends with something **working and testable**. Paste the prompt into a new chat in the Rouse Claude Project.

> **Tip:** A Claude Project chat writes the files and you copy them into your repo. Once the repo gets big (around Milestone 3), consider **Claude Code**. It can open this same repo, edit files directly, and run builds and tests itself. Keep these docs in the repo under `docs/plan/` so Claude Code can read them too.

**Before you start:** install Go (latest stable), Node.js LTS, Git, and Tailscale on your dev machine. Create an empty GitHub repo named `rouse`.

---

## Milestone 0: Skeleton, CI, design system
**Goal:** the repo builds in CI; the dashboard shows a component gallery that matches the design doc.

> **Prompt:** "Start Milestone 0. Create the repo skeleton from 04-repo-ci-release.md §1: go.work, core/ and cmd/rouse with a `rouse version` command, web/ with Preact + Vite + TS, design tokens from 03-ui-ux-design.md §3 as CSS custom properties, and the components in §5 (Button, StatusPill, DeviceCard, Meter, Sheet, Field, CodeBlock, QRCard, EmptyState, Skeleton, Banner, Toast) with all states in a /#/dev/gallery page. Add the Makefile, ci.yml (go + web jobs only for now), LICENSE (MIT), and a minimal README. Embed web/dist into the Go binary and serve it on :8765."

**Done when**
- [ ] `make build && ./rouse hub --dev` → `http://localhost:8765/#/dev/gallery` shows every component in light and dark.
- [ ] Gallery looks right at 320 px and 1440 px. Reduced motion works.
- [ ] CI is green on GitHub.

---

## Milestone 1: Hub, pairing, dashboard shell
**Goal:** a Hub that you can pair a browser with, and a navigable dashboard populated with simulated devices.

> **Prompt:** "Start Milestone 1. Implement the Hub: SQLite store, browser pairing (02 §4.3) including `rouse pair` terminal QR, rate limiting, the REST routes for /api/info, /api/pair, /api/browsers, /api/devices (read), /api/live WebSocket, and `--dev-fake-devices N` simulated agents with realistic metrics. Dashboard: the unpaired landing + pair flow (03 §6.2), app shell with responsive nav (03 §4), Devices home with cards, filters, empty state and Hub-unreachable state (03 §6.3, §6.15), and Settings → Browsers (revoke). Add the contract tests and Playwright test for pairing."

**Done when**
- [ ] Pair your phone by scanning the terminal QR over Tailscale. The dashboard shows 4 fake devices with live-moving stats.
- [ ] Revoking a browser logs it out within 2 s.
- [ ] Wrong/expired code messages match the microcopy.

---

## Milestone 2: Agent, enrollment, live monitoring
**Goal:** a real Windows/Linux/macOS machine joins the Hub and streams live stats.

> **Prompt:** "Start Milestone 2. Implement agent mode: keys, enrollment (02 §4.2) via `rouse enroll`, the Agent⇄Hub WebSocket protocol (02 §5.1) with reconnect/backoff, metrics collectors (02 §9) including NVIDIA GPU via nvidia-smi, `rouse service install` via kardianos/service, `rouse status` and `rouse doctor`. Hub: enrollment codes, /api/enroll/new with generated install commands, metrics storage + rollups, /api/devices/:id/metrics. Dashboard: Add device wizard (03 §6.11, desktop platforms), Device page Overview with ring meters and SVG charts (03 §6.5). Write install.sh and install.ps1 (04 §5), but they can download from a local path for now."

**Done when**
- [ ] Hub on your laptop or PC; your gaming PC enrolled with the one-line command; it appears live with the "Connected!" moment.
- [ ] Charts show 1 h history; GPU stats appear if NVIDIA.
- [ ] Reboot the gaming PC → it reconnects by itself.

---

## Milestone 3: Wake-on-LAN & power
**Goal:** the signature wake flow, plus sleep/restart/shutdown/lock.

> **Prompt:** "Start Milestone 3. Implement core/wol (02 §8) with waker selection, wake-only devices, port probing and LAN discovery (Linux/Windows/macOS ARP). Implement core/power for Windows (shutdown/restart/sleep via SetSuspendState, lock via the session helper or WTS), Linux (systemctl/loginctl), macOS (pmset/osascript). Dashboard: the full wake flow animation and states (03 §6.4), Power tab (03 §6.9), wake-only device form. Write docs/guides/wake-on-lan.md screenshots TODO list."

**Done when**
- [ ] Shut down the gaming PC from the dashboard → wake it from your phone on 4G → it comes Online automatically.
- [ ] "Didn't wake up" state appears after 2 min if WoL is disabled.

---

## Milestone 4: Terminal
> **Prompt:** "Start Milestone 4. Implement session tickets (02 §4.4), direct-vs-tunnel routing, and the terminal (02 §5.4): PTY on Unix (creack/pty), ConPTY on Windows, spawned as the logged-in user. Dashboard: lazy-loaded Terminal tab with xterm.js themed from tokens, mobile key bar, reconnect overlay (03 §6.7). Log sessions to the activity table."

**Done when**
- [ ] PowerShell on Windows and bash on Linux from an iPhone; resize works; `htop` renders correctly.
- [ ] Revoking the browser kills the open terminal.

---

## Milestone 5: Files
> **Prompt:** "Start Milestone 5. Implement core/files (02 §5.5) with root sandboxing and traversal tests, resumable chunked upload, zip streaming for folders, trash where supported. Dashboard: Files tab (03 §6.8) with breadcrumbs, list/grid, multi-select, drag-drop upload tray, previews."

**Done when**
- [ ] Upload a 2 GB file, kill Wi-Fi midway, resume successfully.
- [ ] `../` traversal tests pass; you can't escape the roots.

---

## Milestone 6: Remote desktop v1 (Windows + Linux X11)
> **Prompt:** "Start Milestone 6. Implement the Windows session-helper (02 §3) with DXGI Desktop Duplication capture and SendInput, Linux X11 capture (XShm via xgb) + XTest input, JPEG-tile encoding with dirty-tile detection, WebRTC (Pion) signaling + DataChannels per 02 §5.3, the tunnel fallback, clipboard sync, multi-monitor, and the on-device session indicator. Dashboard: the Control experience (03 §6.6) for desktop and phone: connect stages, toolbar, trackpad/touch modes, special keys, stats overlay."

**Done when**
- [ ] Control the Windows PC from Chrome on a laptop at ≥ 20 fps on LAN, and from an iPhone in trackpad mode.
- [ ] The tray icon on the PC shows the session is active; End works from both sides.

---

## Milestone 7: Android app (Hub + Agent)
> **Prompt:** "Start Milestone 7. Create the Android app: gomobile façade in core/mobile, Kotlin + Compose shell with tokens matching the web, foreground service (specialUse), boot receiver, WifiLock, the native onboarding + checklist + QR pairing + status home (03 §6.1, §6.10), WebView dashboard with the injected token, rouse://enroll deep link, Android metrics (battery, thermal, storage, RAM), WoL with network.bindSocket, files via All-files access, sandbox terminal. Add the android job to ci.yml and release.yml (04 §4.2) with signing secrets fallback."

**Done when**
- [ ] The old phone runs as Hub, survives a reboot, and wakes the gaming PC from outside the home.
- [ ] Battery drain over 24 h idle < 2 %.
- [ ] APK builds in GitHub Actions and installs on a fresh phone.

---

## Milestone 8: Alerts, activity, security extras
> **Prompt:** "Start Milestone 8. Implement the alerts engine (02 §10) with Telegram, ntfy, Discord and Web Push channels, rule state machine, quiet hours; the Activity page; Security settings: PIN for Terminal/Control (argon2id), 'Ask before remote control' prompts on Windows/Linux/macOS (native dialog from the session helper) and Android (notification + dialog), Pause Rouse. Dashboard: Alerts (03 §6.12), Activity (03 §6.13), Settings → Security."

**Done when**
- [ ] Unplugging the PC's network fires a Telegram "offline" alert in ~5 min. Plugging back in sends "resolved".
- [ ] "Ask before control" prompt appears on the PC; declining shows a friendly message in the browser.

---

## Milestone 9: Remote desktop v2: smooth & everywhere
> **Prompt:** "Start Milestone 9. Add hardware H.264 encoding as a WebRTC video track: Windows Media Foundation, macOS VideoToolbox, Linux VA-API (with x264/openh264 software fallback; check licences: openh264 is BSD and Cisco's binary has a patent licence). Add macOS capture (ScreenCaptureKit via a small Objective-C bridge) + CGEvent input inside a signed Rouse.app with TCC permission guidance; Android MediaProjection → MediaCodec H.264 + AccessibilityService control with the setup flow (03 §6.9); Wayland via xdg-desktop-portal RemoteDesktop + ScreenCast + PipeWire with restore tokens. Adaptive bitrate; quality modes."

**Done when**
- [ ] 1080p60 on LAN from Windows, with < 50 ms input latency.
- [ ] Mac and Android control work after their one-time permission setups.

---

## Milestone 10: Polish & 1.0
> **Prompt:** "Start Milestone 10. Final polish pass against 03 §9 visual QA, installers (Inno Setup, .pkg, .deb/.rpm), self-update with minisign verification (04 §6), finish every guide in docs/guides with screenshots placeholders filled from docs/images, SECURITY.md, CONTRIBUTING.md, and the release workflow (04 §4). Run the release test matrix below and fix everything that fails."

---

## Release test matrix (manual, before each release)

| # | Scenario | Win 11 | Ubuntu (X11) | Ubuntu (Wayland) | Pi OS | macOS | Android |
|---|---|---|---|---|---|---|---|
| 1 | Fresh install + enroll via one-liner/QR | | | | | | |
| 2 | Survives reboot, reconnects | | | | | | |
| 3 | Live metrics correct (compare with Task Manager/htop) | | | | | | |
| 4 | Wake from shutdown (wired) | | | n/a | | sleep only | n/a |
| 5 | Sleep / restart / shut down / lock | | | | | | lock only |
| 6 | Terminal: interactive app (htop / vim / PowerShell) | | | | | | sh |
| 7 | Files: upload 1 GB, download folder as zip | | | | | | |
| 8 | Remote desktop from iPhone (trackpad) | | | | | | |
| 9 | Remote desktop from desktop Chrome + Keyboard lock | | | | | | |
| 10 | Revoke browser mid-session → dropped ≤ 2 s | | | | | | |
| 11 | Alert fires + resolves | | | | | | |
| 12 | Hub on Android: 24 h stability, battery < 2 % | — | — | — | — | — | |

Controllers to check: iOS Safari (normal + home-screen app), Android Chrome, desktop Chrome, Firefox, Safari, Edge.
