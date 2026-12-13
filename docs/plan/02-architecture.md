# Rouse: Architecture

## 1. Big picture

```
┌──────────────────────────── Browser (any device) ────────────────────────────┐
│  Dashboard (Preact SPA)                                                       │
│   • REST + WebSocket  ──────────────▶ HUB                                     │
│   • WebRTC / HTTPS (desktop, terminal, files) ──▶ AGENT directly (Tailscale)  │
│                                     └─ fallback: tunneled through the HUB     │
└───────────────────────────────────────────────────────────────────────────────┘

HUB  = rouse (hub mode). Also runs a local agent.
AGENT = rouse (agent mode) on each device. Keeps ONE outbound WebSocket to the Hub.
```

### Why this shape
- **Agents dial out to the Hub.** Agents don't need to be reachable for monitoring and commands. Reconnects are automatic.
- **Heavy traffic goes direct** (browser ↔ agent over Tailscale). An old phone acting as Hub isn't asked to relay 1080p video. If direct fails (agent not on Tailscale, browser on the LAN only), the Hub tunnels it.
- **The Hub is the single source of truth** for devices, metrics history, alerts, auth, and the activity log.

## 2. Code layout

```
rouse/
├── core/                 Go module: github.com/<your-username>/rouse
│   ├── hub/              device registry, auth, pairing, enrollment, alerts, activity log, metrics store, WS fan-out, tunnel
│   ├── agent/            hub link, command dispatcher, capability detection
│   ├── metrics/          collectors (gopsutil + platform extras: GPU, battery, sensors)
│   ├── power/            per-OS power actions
│   ├── wol/              magic packet + broadcast target resolution + port probe
│   ├── files/            file ops, chunked upload, zip streaming
│   ├── term/             PTY (Unix) / ConPTY (Windows) sessions
│   ├── desktop/          capture → encode → WebRTC; input injection; per-OS backends
│   │   ├── capture_windows.go  (DXGI Desktop Duplication)
│   │   ├── capture_x11.go      (XShm via pure-Go X protocol, github.com/jezek/xgb)
│   │   ├── capture_wayland.go  (xdg-desktop-portal + PipeWire, phase 2)
│   │   ├── capture_darwin.go   (ScreenCaptureKit via cgo/ObjC bridge)
│   │   ├── input_*.go          (SendInput / XTest / portal / CGEvent)
│   │   └── encode/             jpegtiles (pure Go), h264 (platform HW encoders, phase 2)
│   ├── store/            SQLite (modernc.org/sqlite, pure Go) for hub data; JSON for agent config
│   ├── secure/           keys (ed25519), tickets, token hashing, rate limiting
│   ├── api/              HTTP handlers + OpenAPI-ish types shared with web/ (generated TS types)
│   └── mobile/           gomobile-bound façade for Android (start/stop, callbacks into Kotlin)
├── cmd/rouse/            CLI
├── web/                  Dashboard (Preact + Vite + TS)
├── android/              Kotlin + Compose app embedding core via gomobile AAR
├── packaging/            Windows installer (Inno Setup), macOS .pkg/.app, Linux install.sh, systemd unit
├── tests/contract/       API contract tests (Vitest) run against a live hub
└── docs/                 guides
```

## 3. Modes and process model

**Desktop (Windows / Linux / macOS / Pi)**: one binary, `rouse`:

| Command | Purpose |
|---|---|
| `rouse` (no args, double-click) | Friendly first-run: detects state. If not set up, opens a local setup page (`http://localhost:8765/setup`) offering **"Make this the Hub"** or **"Join an existing Hub"** |
| `rouse hub` | Run as Hub (+ local agent) in the foreground |
| `rouse agent` | Run as Agent in the foreground |
| `rouse enroll <hub-url> <code>` | Join a Hub. Used by the one-line install commands |
| `rouse service install\|uninstall\|start\|stop\|status` | System service via `github.com/kardianos/service` |
| `rouse pair` | Print a browser-pairing QR in the terminal (Hub only) |
| `rouse wake <name\|mac>` | Wake from the CLI |
| `rouse status` | Show the connection state, Hub URL, and capabilities |
| `rouse doctor` | Diagnostics: Tailscale, firewall, permissions, WoL readiness. Prints fixes |

**Windows process model** (needed for desktop capture and login-screen support):
- `rouse` runs as a **Windows service (LocalSystem)**: hub link, metrics, power, files (as SYSTEM, with a configurable default root at the user profile), terminal (spawned as the logged-in user via `WTSQueryUserToken` + `CreateProcessAsUser`).
- For remote desktop, the service launches **`rouse session-helper`** in the active console session (`WTSGetActiveConsoleSessionId`). It does the DXGI capture + SendInput and talks to the service over a named pipe secured to SYSTEM. Phase 3 also launches the helper on the Winlogon desktop for login screen and UAC.

**Linux:** a systemd system service runs as root for power and files, and drops privileges for terminals: `su -l <user>`, choosing the user that owns the active graphical session from `loginctl`. The desktop helper runs inside the user's graphical session: `rouse session-helper` started by an XDG autostart entry, and it connects to the service over a Unix socket. X11: XShm + XTest. Wayland: portals (phase 2).

**macOS:** a LaunchDaemon (root) for power and files, plus a LaunchAgent (`rouse session-helper`) in the user session for capture and input. The helper must live inside a signed `.app` bundle (`Rouse.app`), so TCC permissions (Screen Recording, Accessibility) attach to a stable identity. Use at least an ad-hoc signature, with a Developer ID if one becomes available.

**Android:** one app. A foreground service (`specialUse`) hosts the Go core via gomobile (hub and/or agent). Kotlin provides:
- `MediaProjection` → `VirtualDisplay` → `MediaCodec` H.264 encoder (hardware from day one) → passes NAL units to Go for WebRTC.
- `AccessibilityService` → `dispatchGesture` for taps, swipes and long-presses, plus `performGlobalAction` for Back/Home/Recents/Lock and text input on focused fields.
- Battery and thermal stats (`BatteryManager`, `PowerManager.getCurrentThermalStatus`), storage, RAM, network.
- Prompts: the "Allow remote control?" consent dialog, plus the MediaProjection system dialog.

## 4. Identity, enrollment & security

Rouse grants full control of machines, so the security model is non-negotiable.

### 4.1 Keys and identities
- **Hub** has an ed25519 keypair (`hub.key`). Its public key is pinned by every Agent at enrollment.
- **Each Agent** has an ed25519 keypair, generated on first run. Its public key is pinned by the Hub at enrollment.
- **Each browser** gets a random 256-bit **browser token** at pairing. The Hub stores `sha256(token)`. The browser keeps it in `localStorage`.

### 4.2 Enrollment (adding a device)
1. Dashboard → Add device → the Hub creates an **enrollment code** (10 chars, Crockford base32, single use, 15-min expiry, max 5 active; only its hash is kept in memory).
2. The dashboard shows a command with the Hub URL and code embedded, for example:
   - Windows (PowerShell as admin): `irm https://github.com/<your-username>/rouse/releases/latest/download/install.ps1 | iex; rouse enroll http://hub:8765 K7QM-2XRP-9D`
   - Linux/Pi/macOS: `curl -fsSL https://github.com/<your-username>/rouse/releases/latest/download/install.sh | sh -s -- --hub http://hub:8765 --code K7QM-2XRP-9D`
   - Android: a QR code `rouse://enroll?hub=…&code=…` (the app registers the `rouse://` scheme; the camera app opens Rouse directly)
3. The Agent connects with `{code, agentPubKey, deviceInfo}` and receives `{deviceId, hubPubKey}`. Both sides pin keys. The code is burned.
4. From then on, the Agent authenticates each WebSocket connection with a challenge-response signature (the Hub sends a nonce; the Agent signs it).

The Hub URL in commands prefers the Hub's **MagicDNS name** (e.g. `http://old-phone:8765`), falling back to its Tailscale IP, then its LAN IP.

### 4.3 Browser pairing
- First browser: on the Hub's own screen (Android Hub app or `rouse pair` in a terminal), show a QR for `http://<hub>:8765/#/pair/<CODE>`. The code sits in the URL fragment, so it's never sent in requests or logs.
- More browsers: any paired browser → Settings → Browsers → "Pair another browser" shows the QR or a link.
- Pairing codes: 10 chars, single use, 10-min expiry.

### 4.4 Session tickets (direct browser → agent)
For desktop, terminal and files, the browser asks the Hub: `POST /api/devices/:id/sessions {kind}`. The Hub checks permission, logs the action, and returns:
```json
{ "ticket": "<base64url(payload).base64url(ed25519sig)>", "direct": ["http://gaming-pc:8765", "http://100.101.102.103:8765"], "tunnel": "/api/tunnel/<deviceId>" }
```
Ticket payload: `{deviceId, kind: "desktop"|"terminal"|"files", browserId, exp: now+60s, nonce}`, signed by the Hub key. The Agent verifies it against the pinned Hub public key, accepts it once (nonce cache), and binds the session to it. Sessions stay alive after the ticket expires but are **killed immediately** when the Hub sends `revoke` (browser revoked, device paused, etc.).

The browser tries the `direct` URLs in parallel (first one to answer `/api/agent/hello` within 1.5 s wins), else it uses the tunnel.

> Mixed-content note: if the dashboard is served over HTTPS (`tailscale serve`), direct `http://` agent URLs would be blocked by the browser. In HTTPS mode, the Hub provides agents' HTTPS URLs if they also use `tailscale serve`; otherwise it automatically uses the tunnel. The UI shows "Connected via Hub" in the session stats.

### 4.5 Hardening checklist
- Constant-time token comparisons. Rate limit auth/pair/enroll attempts: 10 per IP per 10 min, then 429.
- Agent listener binds to Tailscale + LAN interfaces only, never `0.0.0.0` on public interfaces. A `--bind` override exists.
- The Hub's HTTP server sets security headers (CSP: `default-src 'self'`, `frame-ancestors 'none'`, etc.).
- File operations: resolve and clean paths, reject `..` traversal outside the allowed roots, refuse to follow symlinks out of the roots. Roots are configurable (default: user home on desktops, shared storage on Android).
- Terminal and desktop sessions show a **visible indicator** on the controlled device (tray icon change + notification on desktops; persistent notification on Android).
- "Ask before remote control" prompts on the device time out after 30 s → denied.
- Activity log is append-only in SQLite: timestamp, browser, device, action, result.
- Never log tokens, codes, tickets, or file contents. Redact `Authorization`.
- Optional per-action re-confirmation: Settings → Security → "Require a PIN for Terminal and Take control". The PIN is checked by the Hub and hashed with argon2id.

## 5. Protocols

### 5.1 Agent ⇄ Hub: WebSocket `/api/agent/ws`
JSON messages `{t: "<type>", id?, ...}`. The Hub sends ping every 20 s. The Agent reconnects with exponential backoff (1 s → 30 s, with jitter).

| Direction | Type | Payload |
|---|---|---|
| A→H | `hello` | `{deviceId, sig, version, platform, capabilities, addresses:{tailscale[], lan[], magicdns?}, macs[], hostname}` |
| A→H | `metrics` | `{ts, cpu:{pct, perCore[]}, mem:{used,total}, swap, disks:[{mount,used,total}], net:{rxBps,txBps}, temps:{cpu?, gpu?}, gpu?:{pct, memUsed, memTotal, name}, battery?:{pct, charging, tempC}, uptimeS, procs?}` |
| A→H | `event` | `{kind: "session_started"|"session_ended"|"consent_denied"|"error", ...}` |
| H→A | `watch` | `{interval: 2000|30000}` (switches when browsers are viewing this device) |
| H→A | `cmd` | `{id, action:"power", op:"sleep"|"restart"|"shutdown"|"lock"}` |
| H→A | `cmd` | `{id, action:"wake", mac, broadcast?}` (Agent acting as waker) |
| H→A | `cmd` | `{id, action:"probe", host, ports[]}` |
| H→A | `revoke` | `{browserId?}` (drop matching sessions) |
| H→A | `config` | `{askBeforeControl, unattended, paused, fileRoots[]}` |
| A→H | `result` | `{id, ok, error?}` |

### 5.2 Browser ⇄ Hub: REST + WebSocket
REST under `/api` (§6). Live updates over `GET /api/live` (WebSocket): `device_status`, `metrics` (only for devices the browser subscribed to), `alert`, `activity`, `enroll_completed`.

### 5.3 Remote desktop
Signaling over the agent's `/api/agent/desktop` WebSocket (ticket in the first message):
1. Browser → `offer` (SDP), plus `{monitor, quality}`.
2. Agent → `answer`. ICE candidates are trickled. Tailscale addresses work as host candidates; no STUN/TURN is needed inside a tailnet.
3. Channels:
   - **Video:** WebRTC video track (H.264, phase 2 / Android from day one), or DataChannel `frames` (reliable=false, ordered=false) carrying JPEG tiles: `{seq, x, y, w, h, jpeg}`. Changed 64×64 tiles are detected by hashing (xxhash) per frame. A keyframe (full screen) arrives every 5 s or on request.
   - **DataChannel `input`** (reliable, ordered): `{t:"mm", x, y}` normalized 0–1, `{t:"md"|"mu", b}`, `{t:"wh", dx, dy}`, `{t:"kd"|"ku", code, key}` (DOM `KeyboardEvent.code`), `{t:"cad"}`, `{t:"text", s}` (mobile IME), `{t:"tap"|"swipe"|"long", …}` (Android).
   - **DataChannel `ctl`:** `{t:"clip", text}` both ways, `{t:"monitors", list}`, `{t:"quality", mode}`, `{t:"stats", fps, kbps, rttMs}`, `{t:"cursor", shape?, x, y}` (draw the cursor client-side for responsiveness).
4. Adaptive behaviour (JPEG): the agent targets the frame rate allowed by the measured DataChannel bufferedAmount. Quality modes map to JPEG quality 45/70/85 and fps caps 30/20/10.

**Tunnel fallback:** the same signaling and DataChannels via the Hub. The Hub relays the agent WebSocket and the browser WebSocket and carries frames as binary WS messages (no WebRTC). Simpler and acceptable for admin use.

### 5.4 Terminal
WebSocket `/api/agent/term?ticket=…`. Binary frames are raw PTY bytes; text frames are control messages: `{t:"resize", cols, rows}`, `{t:"exit", code}`. The PTY closes when the socket closes.

### 5.5 Files
HTTPS on the agent (ticket in an `Authorization: Ticket …` header, session-scoped):
- `GET /api/agent/files?path=` → list `{name, type, size, mtime, hidden}`
- `GET /api/agent/files/download?path=` → stream (folders → streamed zip)
- `POST /api/agent/files/upload` → tus-like chunked resumable upload (`Upload-Offset` headers, 8 MB chunks)
- `POST /api/agent/files/op` → `{op:"mkdir"|"rename"|"delete"|"move", …}`
- `GET /api/agent/files/roots` → allowed roots (drives on Windows)

## 6. Hub REST API (browser-facing)

Auth: `Authorization: Bearer <browserToken>`, except routes marked 🔓.
Errors: `{error:{code, message, hint}}`. `message` and `hint` are shown to users verbatim, so they must be friendly.

| Method | Path | Purpose |
|---|---|---|
| GET 🔓 | `/api/health`, `/api/info` | Liveness; `{name, version, https, paired:false}` |
| POST 🔓 | `/api/pair` | `{code, browserName}` → `{token, browser}` |
| POST | `/api/pair/new` | New pairing code/QR for another browser |
| GET/PATCH/DELETE | `/api/browsers[/:id]` | List / rename / revoke browsers |
| GET | `/api/devices` | All devices with status, capabilities, latest metrics |
| GET/PATCH/DELETE | `/api/devices/:id` | Details / rename, icon, wake settings / remove (agent uninstalls itself if online) |
| GET | `/api/devices/:id/metrics?range=1h|24h|7d` | History (downsampled) |
| POST | `/api/devices/:id/wake` | Wake (Hub picks a waker; response says which) |
| POST | `/api/devices/:id/power` | `{op}` |
| POST | `/api/devices/:id/sessions` | `{kind}` → ticket + routes |
| POST | `/api/enroll/new` | `{platform}` → `{code, expiresAt, commands:{…}, qr}` |
| GET/POST/PATCH/DELETE | `/api/alerts/rules[/:id]` | Alert rules |
| GET/POST/PATCH/DELETE | `/api/alerts/channels[/:id]` | Channels; `POST /:id/test` sends a test |
| GET | `/api/alerts/history` | Fired alerts |
| GET | `/api/activity?cursor=` | Activity log |
| GET/PATCH | `/api/settings` | Hub settings, security options |
| POST | `/api/push/subscribe` | Web Push subscription (HTTPS only) |
| GET | `/api/live` (WS) | Live updates |
| GET (WS) | `/api/tunnel/:deviceId/...` | Fallback tunnel |

**Wakeable-but-offline devices:** for non-agent machines or machines that are off, devices keep their `macs[]` (learned from the agent's `hello`) and their last LAN subnet. Users can also add a **"Wake-only device"** (MAC + optional IP) for machines that don't run Rouse, such as a NAS.

## 7. Data storage (Hub)

SQLite at `<datadir>/rouse.db` (`modernc.org/sqlite`, no cgo). Use WAL mode.

Tables: `devices`, `device_keys`, `browsers`, `metrics_raw` (2-s/30-s samples kept 24 h), `metrics_1m` (1-min rollups kept 7 d; configurable to 30 d), `alert_rules`, `alert_channels` (secrets encrypted at rest with a key in `hub.key`'s directory, file mode 0600), `alert_events`, `activity`, `settings`.

Datadir: Linux `/var/lib/rouse`, Windows `%ProgramData%\Rouse`, macOS `/Library/Application Support/Rouse`, Android `filesDir`.

Agent config is a small JSON file (`agent.json`): deviceId, keys, hub URL, hubPubKey, and local privacy settings.

## 8. Wake-on-LAN details
- Magic packet: `FF×6 + MAC×16` (102 bytes). Send to the subnet-directed broadcast of each **physical** IPv4 interface (skip `tailscale*`, `utun*`, `tun*`, `wg*`, and 100.64.0.0/10) and to `255.255.255.255`, on UDP ports 9 and 7, three times, 100 ms apart. Bind the socket to the interface IP so packets leave the right NIC. Set SO_BROADCAST explicitly.
- Android: get the Wi-Fi/Ethernet `Network` from `ConnectivityManager` and call `network.bindSocket()`, because Tailscale's VPN would otherwise capture the traffic. If no Wi-Fi/Ethernet network exists, return the error *"This phone isn't on your home Wi-Fi, so it can't reach your PC."*
- Waker selection: an online agent whose LAN subnet matches the target's last-known subnet, preferring wired agents, then the Hub. Show the waker in the UI ("Woken via Living-room phone").
- "Online" means the agent's WebSocket is connected. For wake-only devices, it means a TCP probe of chosen ports succeeds (800 ms timeout, parallel).

## 9. Monitoring collectors
- Base: `github.com/shirou/gopsutil/v4` (CPU, mem, disk, net, host, sensors where supported).
- Temperatures:
  - Linux: hwmon/thermal_zone via gopsutil.
  - Windows: WMI `MSAcpi_ThermalZoneTemperature` is unreliable, so prefer LibreHardwareMonitor's WMI namespace when present. Otherwise CPU temp is "unavailable" with a help link.
  - macOS: SMC is hard without private APIs, so show CPU temp only when available via `powermetrics` (root). Otherwise hide it.
- GPU: NVIDIA via `nvidia-smi --query-gpu=utilization.gpu,temperature.gpu,memory.used,memory.total,name --format=csv,noheader,nounits` (cache the binary path; run at most every 2 s). AMD on Linux via `/sys/class/drm/card*/device/gpu_busy_percent` + hwmon.
- Android: Kotlin collects battery, thermal, storage, RAM and network, and pushes them into Go via the gomobile callback.
- Never shell out more than once per interval. All collectors have 1-s timeouts. Missing values are `null`, never 0.

## 10. Alerts engine
- Evaluates on every metrics sample and on connection changes. Rules: `{metric, op, threshold, forSeconds, devices: "all"|[ids], channels[], enabled}`.
- State machine per rule × device: `ok → pending → firing → resolved`. Notifies on `firing` and `resolved` (resolve messages are optional). Dedupe; cooldown 15 min.
- Channels:
  - **Telegram**: bot token + chat id; the setup wizard finds the chat id with `getUpdates` after the user messages the bot.
  - **ntfy**: server URL (default `https://ntfy.sh`) + topic. The wizard generates a random topic.
  - **Discord**: webhook URL.
  - **Web Push**: VAPID keys generated by the Hub. Only offered when the dashboard is on HTTPS. On iOS it only works from the home-screen app.
- Message format: `🔥 Gaming PC is running hot: CPU 94 °C for 2 min` + a link to the device page.

## 11. Dashboard technical notes
- Preact + Vite + TypeScript. Hash router. Preact signals for state.
- Plain CSS with tokens from `03-ui-ux-design.md`. No CSS framework.
- Charts: hand-rolled SVG/canvas sparkline + area chart components (no chart library), to stay inside the bundle budget.
- Lazy chunks: `terminal` (xterm.js + fit addon), `desktop` (viewer), `files`, `alerts`.
- Types: generate TS types from Go structs (`tygo`) into `web/src/api/types.gen.ts`. CI fails on drift.
- Service worker + Web Push only when `isSecureContext`.
- All strings in `web/src/i18n/en.ts`.

## 12. Testing
- **Go unit tests:** wol (bytes, broadcast calc), secure (tickets, signatures, rate limiter, constant-time compare), files (path traversal cases), alerts (state machine), metrics normalization.
- **Contract tests** (`tests/contract`, Vitest) run against `rouse hub --dev`. Dev mode adds **simulated agents** (`--dev-fake-devices 4`) that emit realistic metrics, can be "woken", accept fake desktop sessions (test pattern video), and provide a fake terminal (echo) and an in-memory file system.
- **Playwright E2E** on the dashboard against the dev hub: pair, add device, wake → online, take control (test pattern visible), terminal echo, upload/download, create alert + test send (mock channel), revoke browser.
- **Manual release matrix:** see `05-build-plan.md`.
