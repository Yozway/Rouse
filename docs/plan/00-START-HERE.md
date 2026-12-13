# Rouse: Start Here

> **Rouse** — *Wake, watch, and take control of all your devices. One app.*

Rouse is an open-source, self-hosted control center for your own devices. From **one dashboard in any browser** (iPhone, Android, Windows, Mac, Linux) you can:

- **Wake** sleeping or powered-off PCs (Wake-on-LAN)
- **Monitor** everything live: CPU, GPU, RAM, temperatures, disk, network, battery, uptime
- **Control power**: sleep, restart, shut down, lock
- **Remote desktop**: see the screen, use mouse and keyboard
- **Terminal**: a real shell in the browser
- **Files**: browse, upload, download
- **Alerts**: offline, overheating, disk nearly full, battery low, sent to your phone

No cloud and no accounts. Everything runs on your devices and travels over **Tailscale**.

This folder is the complete planning package. Upload it to a **Claude Project** as knowledge and build Rouse step by step.

---

## What's in this package

| File | What it is |
|---|---|
| `00-START-HERE.md` | Overview, honest scope notes, Claude Project instructions |
| `01-product-spec.md` | Features, platforms, capability matrix, user stories, acceptance criteria |
| `02-architecture.md` | Components, protocols, API, data model, security, per-OS implementation notes |
| `03-ui-ux-design.md` | Design system, every screen, flows, microcopy, accessibility |
| `04-repo-ci-release.md` | Repo layout, GitHub Actions builds for every platform, signing, releases |
| `05-build-plan.md` | Milestones with ready-to-paste prompts and test checklists |
| `repo-files/README.md` | The README for the GitHub repo |
| `repo-files/docs/guides/*.md` | Beginner-friendly setup guides for every platform |

---

## How Rouse works (30-second version)

```
                 ┌─────────────────────────────────────────┐
  Any browser ──▶│  HUB  (always-on: old Android phone,    │◀── Agents connect here
  (iPhone, PC…)  │  Raspberry Pi, or an always-on PC)      │    and report live stats
   via Tailscale │  • Dashboard   • Alerts   • Wake-on-LAN │
                 └─────────────────────────────────────────┘
                        │ issues short-lived session tickets
                        ▼
  Browser ═══ remote desktop / terminal / files ═══▶ AGENT on each device
              (direct over Tailscale; via the Hub as fallback)
```

- **Agent**: the Rouse app on every device you want to control (Windows, Linux, Pi, macOS, Android).
- **Hub**: one always-on device that runs Rouse in Hub mode. It's also an Agent. It serves the dashboard, keeps the device list, sends alerts, and wakes PCs that are off.
- **Dashboard**: the web app you open from any browser. No install needed; add it to your home screen.

It's "one app": a single Rouse program per platform, with Hub mode as a switch inside it.

---

## Honest scope notes (read before building)

This is a big, serious project, roughly the size of a smaller RustDesk/MeshCentral. It's very buildable in phases, but some limits come from the operating systems themselves, not from Rouse:

| Reality | What Rouse does about it |
|---|---|
| **iPhone/iPad can't be controlled or monitored by third-party apps.** iOS doesn't allow screen control, background agents, or input injection. | iOS is a full **controller** (the dashboard works perfectly in Safari), but not a controlled device. |
| **Android remote control needs on-device approval.** Screen capture (MediaProjection) needs a consent tap each session on recent Android versions. Touch control needs an Accessibility service, which Android 13+ makes you explicitly allow for sideloaded apps. | A clear guided setup. Monitoring, files, alerts, power-lock, and wake work unattended. Screen view and control need one tap on the phone per session. |
| **Android can't shut down or restart without root.** | Lock screen works. Shut down/restart are shown as unavailable, with a tooltip. |
| **Linux on Wayland** requires a portal permission prompt for screen sharing and control. | Use the RemoteDesktop portal's "restore token" so the user approves once. X11 works fully unattended. |
| **macOS** requires the user to grant Screen Recording and Accessibility permissions manually, once. | Step-by-step guide with screenshots. |
| **Windows login screen and UAC prompts** need a SYSTEM service plus a per-session helper. | Phase 1 controls the logged-in desktop. Phase 3 adds login screen and UAC. |
| **Game-streaming quality** (60–120 fps, low latency) is a specialist job (Sunshine/Moonlight). | Rouse remote desktop targets smooth **desktop control** (30–60 fps with hardware encoding). Gaming-grade streaming is a stretch goal; until then, Rouse can launch Moonlight with one tap. |

---

## Claude Project setup

1. Create a Claude Project named **Rouse**.
2. Upload every `.md` file in this package (including everything in `repo-files/`).
3. Paste the block below into the Project's **custom instructions**.
4. Open `05-build-plan.md` and start at **Milestone 0**.

### Custom instructions (paste this)

```
You are the lead engineer and designer for Rouse: an open-source, self-hosted,
cross-platform device control center (wake-on-LAN, live monitoring, power
actions, remote desktop, terminal, files, alerts) built as ONE app per platform
with a browser dashboard.

The project knowledge has the spec (01), architecture (02), UI/UX design system
(03), repo/CI plan (04), build plan (05), and end-user guides (repo-files/).
Treat them as the source of truth. If something there is wrong or outdated
(OS APIs change, especially Android/macOS/Wayland), say so, explain, and
propose the fix before deviating. Then update the affected doc.

Rules:
- Build in the milestone order from 05-build-plan.md. One milestone per chat
  unless I say otherwise. Start each chat by restating the milestone goal and
  the files you will create or change.
- Write complete, runnable files with full repo paths, never "..." placeholders.
- UI quality is a top priority. Follow 03-ui-ux-design.md exactly: tokens,
  spacing, components, states, microcopy, accessibility. Every screen needs
  loading, empty, error, and success states.
- Security is critical, because this app grants full remote control. Follow the
  security model in 02 exactly. Never log secrets. Never suggest port forwarding.
  Every remote-control capability must be revocable and audited.
- Keep dependencies minimal and license-compatible with MIT (no GPL/AGPL code).
- After each milestone: list hand-tests and exact commands, and update the
  guides in docs/guides/ if user-facing behaviour changed.
- I'm comfortable with C++, embedded, Linux and the terminal, but new to Go,
  Kotlin/Android, and web front-ends. Explain those parts briefly as they come up.
```

---

## Key decisions (already made)

| Decision | Choice | Why |
|---|---|---|
| Name | **Rouse** (binary `rouse`) | "To wake / stir into action". Short and typeable |
| Core language | **Go**, shared by every platform (Android via `gomobile bind`) | One codebase for networking, hub, monitoring, files, terminal, WebRTC (Pion). Static binaries. Easy cross-compiling |
| Remote desktop transport | **WebRTC** (Pion on the agent, native in the browser) | Low latency, built-in congestion control, hardware-decoded H.264 in every browser, including iOS Safari |
| Video encoding | Phase 1: JPEG tiles over a WebRTC DataChannel (pure Go, works everywhere). Phase 2: hardware H.264 (Media Foundation / VideoToolbox / VA-API / MediaCodec) | Ship something working early, then make it smooth |
| Android app | Kotlin + Jetpack Compose shell + Go core (gomobile) | Kotlin for OS-only bits (MediaProjection, Accessibility, foreground service); Go for everything shared |
| Dashboard | Preact + Vite + TypeScript, hand-written CSS with design tokens | Tiny, fast on old phones, full design control |
| Networking | Tailscale (required for remote access; LAN-only also works) | Encrypted, no port forwarding, works from anywhere |
| Port | **8765** (hub + agent API), WebRTC UDP ephemeral | — |
| Alerts delivery | Web Push (when served over HTTPS), Telegram bot, ntfy, Discord webhook | At least one works for everyone, including iOS |
| License | MIT | — |
