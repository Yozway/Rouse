# Security

Rouse can wake, power off and fully control your devices, so security bugs matter more than any other kind.

## Reporting a vulnerability

Please **don't open a public issue**. Use GitHub's private reporting instead: **Security → Report a vulnerability** on this repository. Include what you found, how to reproduce it, and which version (`rouse version`). You'll get an answer within a week.

## How Rouse protects you

- **Private network only.** Rouse is meant to be reached over Tailscale (or your home LAN). It never asks you to open router ports, and you never should. The Windows installer's firewall rules only allow private networks and Tailscale's `100.64.0.0/10`.
- **Sign-in with Tailscale (default since v0.10).** There's no Rouse password. Rouse asks the local Tailscale (`tailscale whois`) who is calling. The owner is the Tailscale account the device is signed in to; anyone else must be added by login in Settings → People. Tagged devices, Tailscale Funnel requests and callers outside your tailnet are refused. Devices only link to devices of the same Tailscale account, and every action they take for you is checked against your rights first and recorded in Activity on both ends. The Android app can't ask Tailscale, so it trusts any caller on your tailnet as you: only use it on a tailnet that holds just your own devices.
- **Accounts (older Hub setup).** Passwords are hashed with Argon2id. Sign-in is rate-limited. Sessions are random bearer tokens stored hashed; changing your password signs out every other browser.
- **Roles and groups.** Owner, Admin, Operator, Viewer, plus per-group rights (view, wake, power, control, terminal, files, message, scripts, manage). The Hub checks rights on every request; the dashboard only hides what you can't use.
- **Devices.** Each device has its own ed25519 key, created on the device. It joins with a one-time code that expires in 15 minutes. Any device can be **disconnected** (refused until you reconnect it) or **removed** (its key is forgotten).
- **Session tickets.** Remote desktop, terminal and files need a ticket signed by the Hub that names the user, device, rights and expiry (60 seconds). The device checks the signature itself, so a compromised browser can't skip the Hub's checks.
- **The device decides.** Every device has local switches (allow control, ask first, pause everything) that the dashboard can't override. Someone at a controlled device always sees that a session is active and can end it.
- **Optional PIN** for dangerous actions (control, terminal, power), on top of the password.
- **Audit log.** Sign-ins, wakes, power actions, sessions, file changes, scripts and setting changes are all recorded in Activity, with who and from where.
- **Secrets.** Alert tokens (Telegram, Discord) are encrypted at rest. Rouse never writes passwords, tokens, codes or keys to its logs.
- **Updates.** Self-updates download from GitHub releases and are checked against `SHA256SUMS.txt`. When the release key is set up (`tools/signsums`), that file is also ed25519-signed and agents refuse unsigned updates.

## Known limits

- Builds are **not code-signed** by Microsoft or Apple. Verify downloads with `SHA256SUMS.txt` and the GitHub build attestation (`gh attestation verify <file> -R Yozway/Rouse`).
- The dashboard is served over plain HTTP unless you enable `tailscale serve`; Tailscale encrypts the traffic, but on a plain LAN without Tailscale it is unencrypted. Use Tailscale.
- Anyone with an Owner or Admin account can control every device. Give other people Operator or Viewer roles.
