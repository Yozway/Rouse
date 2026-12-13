# Rouse: UI/UX Design System

The goal: **it should feel like a premium consumer app, not an admin panel.** Calm, confident, and obvious. Anyone should know what to tap without reading.

## 1. Design principles

1. **One obvious next step.** Every screen has one primary action, visually dominant. Everything else is secondary or tucked into ⋯.
2. **Show state, not data.** "Gaming PC · Online · 42 °C, cool" beats a table of numbers. Numbers come one tap deeper.
3. **Never a dead end.** Every error says what happened, why (in one line), and offers a button that fixes or explains it.
4. **Feedback in under 100 ms.** Every tap visibly responds immediately (press state, haptic on Android), even before the network answers.
5. **Progressive disclosure.** Beginners see simple choices. Power users find details in "Advanced" and "Details" disclosures.
6. **Trust is visible.** Security state is always clear: who's connected, what's being controlled, what's allowed.
7. **Thumb-first, then desktop-rich.** Design for a phone held in one hand; enhance for large screens.

## 2. Brand

- **Name:** Rouse. **Tagline:** *Wake, watch, and take control.*
- **Concept:** *dawn*, the moment things wake up. A warm amber→coral gradient on calm, deep neutrals.
- **Logo mark:** a rounded square with a half-sun rising over a horizon line, the sun's rays forming a subtle power-symbol arc. Two-color: gradient sun + neutral horizon. Must read at 16 px. Provide SVG + PNGs (16, 32, 180, 192, 512, maskable 512).
- **Voice:** friendly, short, plain English. Like a helpful friend who's good with computers. No jargon without a one-line explanation. No exclamation marks except on success moments.

## 3. Design tokens

Define these as CSS custom properties in `web/src/styles/tokens.css`, mirrored in Compose (`android/…/ui/theme/Tokens.kt`). Dark is the default; light follows `prefers-color-scheme` unless the user overrides it.

### 3.1 Color

| Token | Dark | Light | Use |
|---|---|---|---|
| `--bg` | `#0B0D12` | `#F6F7F9` | App background |
| `--surface-1` | `#12151C` | `#FFFFFF` | Cards |
| `--surface-2` | `#1A1E27` | `#F0F2F5` | Inputs, nested surfaces, hover |
| `--surface-3` | `#232834` | `#E6E9EE` | Pressed, selected |
| `--border` | `#262B36` | `#E2E5EA` | Hairlines (1 px) |
| `--text-1` | `#EEF0F4` | `#12151C` | Primary text |
| `--text-2` | `#A3AAB8` | `#4B5363` | Secondary text |
| `--text-3` | `#6B7385` | `#7A8291` | Hints, disabled (never for essential info) |
| `--brand-a` | `#FFB547` | `#F59E0B` | Gradient start (amber) |
| `--brand-b` | `#FF5E7E` | `#F43F5E` | Gradient end (coral) |
| `--brand` | `#FF8A4C` | `#E8622C` | Solid accent (links, focus, icons) |
| `--on-brand` | `#1A1208` | `#1A1208` | Text on the gradient (dark text for AA contrast in both themes) |
| `--online` | `#34D399` | `#059669` | Online |
| `--waking` | `#FBBF24` | `#B45309` | Waking / pending |
| `--asleep` | `#8B9CFF` | `#4F46E5` | Asleep (known sleeping) |
| `--offline` | `#6B7385` | `#7A8291` | Offline / unknown |
| `--danger` | `#F87171` | `#DC2626` | Errors, destructive |
| `--warning` | `#FBBF24` | `#B45309` | Warnings |
| `--focus` | `#FF8A4C` | `#E8622C` | 2 px focus ring + 2 px offset |

The gradient is `linear-gradient(135deg, var(--brand-a), var(--brand-b))`. Use it only for: primary buttons, the Wake button, the logo, active-session indicators, and the progress ring. Scarcity keeps it special.

Charts use `--brand` for the primary series, `--asleep` for the secondary, `--online` for network down, and `--waking` for up. Fill areas at 16 % opacity.

All text/background pairs must meet WCAG 2.2 AA (4.5:1 for body, 3:1 for large text and UI). Verify with a contrast script in CI (`web/scripts/contrast.ts`).

### 3.2 Typography
- Family: `ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, "Noto Sans", sans-serif`. Mono: `ui-monospace, "SF Mono", "Cascadia Code", "JetBrains Mono", Menlo, monospace`.
- Scale (px / line-height / weight):
  - `display` 32/40/700 (only onboarding and empty-state headlines)
  - `title-1` 24/32/650
  - `title-2` 20/28/600
  - `title-3` 17/24/600
  - `body` 15/22/400 (16 on inputs, to stop iOS zooming)
  - `body-strong` 15/22/550
  - `caption` 13/18/450
  - `micro` 11/14/600, uppercase, +0.04em tracking (labels such as "CPU")
- Metrics use `font-variant-numeric: tabular-nums`, so numbers don't jitter.

### 3.3 Spacing, radius, elevation, motion
- Spacing (4-pt grid): `4, 8, 12, 16, 20, 24, 32, 40, 56, 72`. Page padding: 16 (mobile), 24 (tablet), 32 (desktop).
- Radius: `--r-sm 8` (inputs, chips), `--r-md 12` (buttons), `--r-lg 16` (cards), `--r-xl 24` (sheets, dialogs), `--r-full`.
- Elevation (dark mode uses surface steps + a subtle border, with no big shadows): `--shadow-1: 0 1px 2px rgb(0 0 0 / .2)`; `--shadow-pop: 0 12px 32px rgb(0 0 0 / .35)` for menus, sheets and toasts. In light mode, reduce alpha by half.
- Motion: `--dur-fast 120ms`, `--dur-base 200ms`, `--dur-slow 320ms`; easing `--ease-out cubic-bezier(.2,0,0,1)`, `--ease-spring cubic-bezier(.34,1.56,.64,1)` (only for success pops). Honour `prefers-reduced-motion`: crossfades only, no pulses.
- Touch targets ≥ 44×44 px. Primary actions on mobile are 52 px tall.

## 4. Layout & navigation

| Breakpoint | Navigation | Content |
|---|---|---|
| < 768 px (phone) | **Bottom tab bar**: Devices · Alerts · Activity · Settings. Top bar with page title + context action | Single column, 16 px padding |
| 768–1199 (tablet) | **Navigation rail** (72 px, icons + labels) | 2-column device grid |
| ≥ 1200 (desktop) | **Sidebar** (248 px): logo, nav, devices quick list with status dots, Hub status at the bottom | Max width 1280, 3–4 column grid |

- Device page: header (icon, name, status, primary action) + **tabs**: Overview · Control · Terminal · Files · Power · Settings. On phones the tabs are a horizontally scrollable segmented bar under the header, and the active tab stays visible.
- The Control (remote desktop) tab opens **full-screen immersive** on every size, with its own floating toolbar.
- Modals: bottom sheets on phones, centred dialogs (max 520 px) on desktop.
- Toasts: bottom-centre on phones (above the tab bar), bottom-right on desktop. Auto-dismiss after 4 s; errors persist until dismissed.

## 5. Components

Each component lives in `web/src/ui/` with all states documented in a `/#/dev/gallery` route (dev builds only).

| Component | Spec |
|---|---|
| **Button** | Variants: `primary` (gradient, `--on-brand` text), `secondary` (surface-2 + border), `ghost`, `danger` (danger-tinted bg at 14 %, danger text), `icon`. Sizes S 36 / M 44 / L 52. States: hover (+4 % lightness), pressed (scale .98, surface-3), disabled (40 % opacity, no pointer), **loading** (spinner replaces the label, width locked, stays disabled) |
| **WakeButton** | 56 px circle with gradient and power glyph. Waking: a rotating gradient ring around it + elapsed-time label. Online: morphs into a check → then into "Take control". Haptic `navigator.vibrate(10)` on Android |
| **StatusPill** | Dot + label: Online (green, with a soft 2 s pulse ring; static if reduced motion) · Waking… (amber, spinner dot) · Asleep (indigo, moon icon) · Offline (grey) · Paused (grey, pause icon) · Controlling (gradient dot, "In use"). Never colour-only: always icon + text |
| **DeviceCard** | 16 px radius surface-1. Top row: device icon in a 40 px rounded square (tinted by status), name (title-3, truncate), StatusPill. Middle: **stat strip**, three mini meters (CPU %, RAM %, Temp or Battery), each with a 4 px bar + value. Offline/asleep: replaced with "Last seen 2 h ago". Bottom: primary action (Wake if off, Take control if on) + ⋯ menu (Terminal, Files, Power, Settings). The whole card is clickable to open the device; inner buttons stop propagation |
| **Meter** | Label (micro), value (title-3, tabular), thin bar. Bar colour: normal `--brand`, ≥ 80 % `--warning`, ≥ 95 % `--danger`. Temps: < 70 °C "cool", 70–85 "warm", > 85 "hot" |
| **Chart** | Area chart (SVG), 160 px tall on mobile, 220 desktop; range switch 1h / 24h / 7d; scrubbing shows a tooltip with value + time; skeleton shimmer while loading |
| **Sheet / Dialog** | Title, optional description, content, footer with actions (primary right on desktop, full-width stacked on mobile). Escape/back closes. Focus trapped |
| **Stepper** | For wizards: dots + "Step 2 of 4" caption; Back/Next. Next disabled until the step is valid; inline validation messages |
| **Field** | Label above, hint below, error replaces hint (danger colour + icon). 48 px tall. Monospace variant for MAC/codes with auto-formatting |
| **CodeBlock** | For install commands: mono text, horizontal scroll, big **Copy** button → "Copied ✓" for 2 s. OS tabs above it (Windows / Linux / Mac) |
| **QRCard** | QR on a white rounded card (always white, for scanner reliability), code text underneath in `XXXX-XXXX-XX`, a countdown ring "Expires in 9:41", and a "New code" button when expired |
| **EmptyState** | Illustration (simple line art in brand gradient), title, one sentence, primary action |
| **Skeleton** | Surface-2 blocks with a subtle shimmer; matches final layout to avoid layout shift |
| **Banner** | Inline, full-width, for persistent conditions ("Hub is offline", "Connected via Hub (slower)"). Info/warn/danger variants with an action button |
| **Toast** | Icon + one line + optional action ("Undo", "View"). |

Icons: Lucide (MIT), 20 px default, 1.75 stroke. Device icons the user can choose: `monitor` (desktop), `gamepad-2` (gaming PC), `laptop`, `server`, `cpu` (Raspberry Pi / SBC), `smartphone`, `tablet`, `hard-drive` (NAS), `tv`, `apple`-style generic laptop (use `laptop`; don't use brand logos).

## 6. Screens & flows

### 6.1 First run: setting up the Hub

**Android Hub app (native Compose, matches the web tokens)**
1. **Welcome**: logo, "Rouse turns this phone into the home base for all your devices." → [Get started].
2. **Choose role**: two big cards: **"Make this the Hub"** (recommended badge; "Keep this phone plugged in at home") or **"Control this phone from my Hub"** (agent only). The second asks to scan the Hub's QR.
3. **Checklist** (live-updating, each row with a status icon and a Fix button):
   - Notifications allowed → system prompt
   - Battery: "Don't optimize" → opens the exemption dialog
   - Connected to Wi-Fi → shows the SSID
   - Tailscale installed and connected → [Get Tailscale] opens the Play Store; detects the 100.x address
   - (Optional) Remote control of this phone → Accessibility setup flow (§6.9)
   - Phone-specific battery killers (Xiaomi, Samsung, Huawei…): a link to the right dontkillmyapp.com page, detected via `Build.MANUFACTURER`
   - [Continue] is enabled once the required rows are green.
4. **Pair your first browser**: full-screen QRCard. "Scan this with your main phone's camera, or open the link on any computer." [Share link] [Copy link]. Shows the Hub's address underneath.
5. **Done**: a "Hub is running" status screen (see 6.10).

**Desktop (`rouse` double-clicked / first run)**
- The console shows a branded banner (ASCII logo in amber, 3 short lines: what's happening, the URL, Ctrl+C to stop) and opens `http://localhost:8765/setup` in the browser.
- The setup page (same design system) asks the same role question: **Make this computer the Hub** / **Join my Hub** (paste an install command or code). Then, for the Hub: "Install as a service so it starts automatically?" (recommended toggle) → requests admin (Windows UAC prompt explained beforehand: "Windows will ask for permission. Click Yes."). Then the pairing QR.

### 6.2 Pairing a browser (`/#/pair/CODE` or unpaired visit)
- **Unpaired landing:** logo, "This is your Rouse Hub. To use it on this device, pair it first." Two options: [Scan QR] (opens the camera via `BarcodeDetector` where supported, else a file-input photo fallback) · [Enter code] (code field with auto-formatting `XXXX-XXXX-XX`).
- **Auto-pair from a link:** a progress state "Pairing this device…" → success screen: a big check, "You're in!", an editable "Name this device" field (prefilled from the user agent: "iPhone · Safari"), [Go to dashboard]. Then a one-time tip card: **"Add Rouse to your Home Screen"** with OS-specific mini instructions (iOS: Share → Add to Home Screen; Android: ⋮ → Install app; desktop: install icon in the address bar).
- **Errors:** expired → "That code expired. Codes last 10 minutes for safety." [Get a new code: here's how]; already used → "That code was already used."; Hub unreachable → see 6.12.

### 6.3 Home: Devices
- **Top bar:** "Devices" + [+ Add device] (icon button on mobile, labelled button on desktop). A **summary row** of chips: "4 online · 1 asleep · 1 alert". Tapping a chip filters the list.
- **Grid of DeviceCards.** Sort: online first, then by name. A section "Wake-only devices" appears at the bottom if any exist.
- **Empty state** (only the Hub exists): illustration of a sunrise over devices. "Let's add your first device." [Add device]. The Hub itself is shown as a card above it.
- **Hub offline banner** (if the browser can't reach the Hub): "Can't reach your Hub. Check that it's on and connected to Tailscale." [Retry] [Help].
- Pull-to-refresh on mobile (data is live anyway; this gives reassurance).

```
┌─────────────────────────────┐
│ Devices                  ＋ │
│ (● 4 online)(☾ 1 asleep)    │
│ ┌─────────────────────────┐ │
│ │ 🎮 Gaming PC   ● Online │ │
│ │ CPU 12% ▂  RAM 38% ▃    │ │
│ │ GPU 41°C cool           │ │
│ │ [ Take control ]    ⋯   │ │
│ └─────────────────────────┘ │
│ ┌─────────────────────────┐ │
│ │ 💻 Laptop     ☾ Asleep  │ │
│ │ Last seen 2 h ago       │ │
│ │ [ ⏻ Wake ]          ⋯   │ │
│ └─────────────────────────┘ │
├─────────────────────────────┤
│ Devices Alerts Activity  ⚙  │
└─────────────────────────────┘
```

### 6.4 Wake flow (the signature interaction)
1. Tap **Wake**: the button presses in immediately, the gradient ring starts spinning, the label reads "Waking… 0:03", and the card's StatusPill becomes Waking.
2. Subtext rotates gently every 6 s: "Sending wake-up signal via Living-room phone" → "Your PC is starting up" → "Usually takes 20–60 seconds".
3. **Success** (agent connects): ring completes → a check pops (spring) → StatusPill goes Online → the button morphs to **Take control** → toast "Gaming PC is awake".
4. **Timeout (2 min):** the ring stops; the card shows a "Didn't wake up" state with [Try again] [Why?]. *Why?* opens a sheet with the three most likely causes as an expandable checklist (Wake-on-LAN off in BIOS · PC isn't plugged in with a cable · Windows Fast Startup is on), each linking to the guide section.
5. The user can leave the page; the waking state persists (stored on the Hub) and a toast fires when it's done.

### 6.5 Device page: Overview
- **Header:** icon, editable name, StatusPill, IP/MagicDNS in caption, primary action (Take control / Wake), ⋯.
- **Hero meters** (2×2 on mobile, 4 across on desktop): CPU, RAM, GPU or Battery, Temperature. Each is a ring gauge with the value in the centre and a friendly word ("cool", "busy", "charging").
- **Charts:** CPU & GPU, Memory, Network (down/up), Temperature. Range switch.
- **Disks:** a list of bars ("C: 412 of 931 GB used").
- **System card:** OS, version, uptime, Rouse version, waker eligibility ("Can wake other devices on 192.168.1.x"), last boot.
- **Recent activity** for this device (5 items) → "See all".

### 6.6 Control (remote desktop)
**Before connect:** full-screen dark stage, device name, a large animated connecting indicator, and connection steps as ticks: "Checking permission ✓ → Connecting directly ✓ → Starting video…". If "Ask before remote control" is on: "Waiting for someone at Gaming PC to accept…" with a 30 s countdown and [Cancel].

**Connected, desktop browser:**
- The video fills the viewport (letterboxed, `object-fit: contain`). The cursor is drawn locally.
- **Floating toolbar** (top-centre, auto-hides after 2 s idle, revealed by moving to the top edge): Monitors ▾ · Quality ▾ (Auto/Sharp/Smooth/Data saver) · Ctrl+Alt+Del · Clipboard (shows sync status) · Keyboard lock (uses the Keyboard Lock API in full-screen so Alt+Tab etc. go to the remote) · Stats · Full-screen · **End** (danger).
- Stats overlay (top-left, small mono): `1920×1080 · 58 fps · 6.2 Mbps · 18 ms · Direct`.

**Connected, phone:**
- Landscape recommended (a gentle rotate hint the first time).
- **Trackpad mode** (default): drag moves the cursor relatively; tap = click; two-finger tap = right-click; two-finger drag = scroll; pinch = zoom the view; long-press-drag = drag.
- **Touch mode** (toggle): touch = click at that point (best for Android targets and tablets).
- **Bottom toolbar** (thumb zone): ⌨ Keyboard (opens the native keyboard via a hidden input, sending `text` events) · Special keys strip (Esc, Tab, Ctrl, Alt, Win/⌘, arrows, F-keys in an expandable row) · Mode switch · ⋯ (quality, monitors, Ctrl+Alt+Del, clipboard) · **End**.
- For Android targets: Back / Home / Recents buttons in the toolbar.

**Ended:** a summary sheet: "Session ended · 12 min" [Reconnect] [Back to device].

### 6.7 Terminal
- A full-height xterm.js panel with the theme matching the tokens (background `--bg`, cursor `--brand`, ANSI palette tuned for both themes).
- Header: shell selector (PowerShell / cmd on Windows; detected shells on Unix), font size −/+, Copy, Paste, Clear, a [Pop out] window (desktop).
- Mobile key bar above the keyboard: Esc, Tab, Ctrl (sticky toggle), Alt, ↑ ↓ ← →, |, ~, /, -.
- Disconnected: an overlay with "Session ended (exit code 0)" [New session].

### 6.8 Files
- **Breadcrumb** bar + root picker (drives on Windows: "C:", "D:"; Android: "Phone storage").
- List view (default on mobile) and grid view (desktop toggle): icon by type, name, size, modified (relative).
- Multi-select (long-press on mobile, checkboxes on hover on desktop) → action bar: Download · Rename · Move · Delete.
- Upload: a [Upload] button + **drag-and-drop overlay** on desktop ("Drop to upload to /Documents"). An uploads tray (bottom-right) with per-file progress, pause/resume, and retry.
- Delete confirmation dialog: "Move 3 items to the Recycle Bin on Gaming PC?" (or "Permanently delete" where there's no trash; the danger button says exactly that).
- Empty folder: "This folder is empty." [Upload files].
- Preview: images and text files (< 1 MB) open in a sheet; everything else downloads.

### 6.9 Power
- A list of large rows, each with an icon, title and one-line description: **Lock** · **Sleep** · **Restart** · **Shut down** (danger styled). Unavailable actions are shown disabled with the reason ("Android doesn't allow apps to shut down the phone").
- Confirmation sheet for Restart/Shut down: "Restart Gaming PC? Anyone using it will lose unsaved work." [Cancel] [Restart]. An "Ask every time" checkbox stays on by default.
- After shut down: the card shows "Shutting down…" → Offline, and the Wake button appears.

**Android remote-control setup flow** (opened from the checklist or device settings):
1. Explanation screen: "To let you control this phone from another device, Android needs two permissions. You'll only do this once." Illustrated steps.
2. Step: Accessibility → deep link to settings. On Android 13+ the in-app instructions explain first: *App info → ⋮ → Allow restricted settings*, then return and enable Rouse in Accessibility.
3. Step: Screen sharing is asked each session. Shows what the system dialog looks like ("Tap 'Start now' or 'Entire screen'").
4. Success: "Remote control is ready."

### 6.10 Android Hub/Agent home (native)
- A big status card: "Rouse Hub is running" (gradient dot) · "Connected devices: 4" · "Reachable at old-phone (100.101.x.x)".
- Rows: Pair a browser (QR) · Open dashboard (in-app WebView) · Privacy & control (Ask before control, Pause Rouse) · Checklist (shows a red badge if something broke, e.g. battery optimization re-enabled) · About.
- Persistent notification: "Rouse is running · 4 devices" (low importance, silent). During a session: high-visibility "🔴 Gaming-PC-browser is controlling this phone" [Stop].

### 6.11 Add device wizard
1. **"What are you adding?"**: big platform tiles: Windows · Mac · Linux · Raspberry Pi · Android · "Something without Rouse (wake only)".
2. **Install** (per platform):
   - Desktop: a CodeBlock with the one-line command (OS tabs pre-selected), 3 numbered tiny steps ("Open PowerShell as administrator", "Paste this", "Press Enter"), each with a "Show me" link (opens a GIF/screenshot sheet). Also a [Download installer] alternative button (the installer asks for the enrollment code; show the code big with a Copy button).
   - Android: a QRCard ("Scan with the phone you want to add") + "Don't have Rouse yet? Download it first" with a QR to the latest APK.
   - Wake-only: a form: Name, MAC (with a "How do I find this?" expandable per OS, plus "Find on my network" when the Hub supports discovery), optional IP for status checks with [Detect ports].
3. **Waiting**: a live state "Waiting for your device to connect…" with a radar animation and the expiry countdown. Tips rotate underneath.
4. **Connected!**: a spring check, the device's real name and icon, and fields to rename and pick an icon. Toggles for "Ask before remote control" and "Use this device to wake others". [Done] → the device page.

### 6.12 Alerts
- **Rules list:** each rule as a sentence with inline editable tokens: "When **any device** is **offline** for **5 min**, notify **Telegram**." Toggle per rule.
- **Channels:** cards for Telegram, ntfy, Discord, Web Push (disabled with the explanation "Needs the dashboard over HTTPS. See guide."). Each has a step-by-step connect sheet and a [Send test] button with success/failure feedback.
- **History:** a timeline of fired/resolved alerts, grouped by day.
- Quiet hours: time range pickers + "Except critical (offline/overheat)".

### 6.13 Activity
- A timeline grouped by day. Each row: icon, sentence ("**Minh's iPhone** took control of **Gaming PC** · 12 min"), relative time. Filters: device, browser, type.

### 6.14 Settings
- Sections: **This browser** (name, theme, sign out) · **Browsers** (list, revoke, "Pair another") · **Hub** (name, addresses, version, update notice, HTTPS status + guide link) · **Security** (PIN for Terminal/Control, default "Ask before remote control" for new devices) · **Data** (metrics retention, export activity CSV) · **About** (version, licences, GitHub link, docs).

### 6.15 Global states
- **Loading:** skeletons, never blank screens or full-page spinners (except the remote desktop connect stage).
- **Offline device action attempted:** a toast: "Gaming PC is offline. Wake it first?" [Wake].
- **Hub unreachable:** a full-screen friendly state with a sad-sun illustration, the three most likely causes (Tailscale off on this device / Hub phone off or no Wi-Fi / Hub app stopped), [Retry] with auto-retry every 5 s and a countdown.
- **Version mismatch** (agent older than Hub): a subtle badge "Update available" on the device, with instructions.

## 7. Microcopy rules
- Sentence case everywhere. Buttons are verbs: "Wake", "Take control", "Add device", "Send test".
- Say what will happen: "Restart Gaming PC" not "Confirm".
- Errors: *what happened* + *what to do*. ✅ "Couldn't reach Gaming PC. It may be asleep. [Wake it]" ❌ "Error: ECONNREFUSED".
- Time: relative ("2 min ago"), with absolute time in a tooltip/long-press.
- Units: `°C` (setting for °F), `GB` decimal, percentages without decimals except < 10 %.
- Names over IDs always. Show technical details (IP, MAC, error codes) in a collapsible "Details" for power users.

## 8. Accessibility
- WCAG 2.2 AA. Full keyboard navigation; visible focus ring (`--focus`, 2 px + 2 px offset); skip-to-content link.
- Every icon-only button has `aria-label`. StatusPill uses text, not just colour. Live regions announce wake progress and session state.
- Remote desktop: when keyboard focus is in the viewer, an "Exit control (Ctrl+Alt+Shift)" hint is shown, so keyboard users never get trapped.
- `prefers-reduced-motion`, `prefers-contrast: more` (stronger borders, no gradients on text), font scaling to 200 % without breaking layouts.
- Android: content descriptions, TalkBack-tested, minimum 48 dp targets, supports system font scaling.

## 9. Visual QA checklist (each milestone)
- [ ] 320, 390, 768, 1024, 1440 px widths; light & dark; reduced motion.
- [ ] Every screen: loading, empty, error, success states exist and look intentional.
- [ ] No layout shift when data loads (skeletons match).
- [ ] Contrast script passes.
- [ ] Tested in iOS Safari (home-screen mode too), Android Chrome, desktop Chrome/Firefox/Safari/Edge.
- [ ] Screenshots saved to `docs/images/` for the guides.
