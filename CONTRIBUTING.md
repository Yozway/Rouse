# Contributing

Thanks for helping! This page explains how the code fits together so adding a feature is quick.

## Run it locally

```bash
make dev                    # terminal 1: Hub with 4 fake devices on http://localhost:8765
cd web && npm run dev       # terminal 2: dashboard with hot reload on http://localhost:5173
```

The first visit asks for a setup code; `go run ./cmd/rouse setup-code --data ./.devdata` prints it. Gallery of every UI state: `#/dev/gallery`.

Before a pull request: `make test` and `gofmt -l cmd internal tools` (should print nothing). CI runs the same plus Windows/macOS tests and the Android build.

## Layout

| Path | What it is |
|---|---|
| `cmd/rouse` | The single `rouse` binary: hub, agent, service install, CLI, tray helper |
| `internal/hub` | Dashboard API, auth, devices, enrollment, tickets, relay, wake, alerts, scripts, schedules |
| `internal/agent` | What runs on every device: Hub link, terminal/files/desktop sessions, consent, self-update |
| `internal/store` | SQLite (pure Go). Schema and `migrations` in `store.go` |
| `internal/proto` | Messages between Hub and agents |
| `internal/desktop` | Screen capture + input per platform, JPEG tiles and H.264 (ffmpeg) |
| `internal/metrics`, `power`, `wol`, `files`, `term` | One job each, with per-OS files (`_windows.go`, `_linux.go`, …) |
| `internal/notify` | Telegram and Discord |
| `mobile` | gomobile facade used by the Android app (outside `internal/` because gomobile cannot bind internal packages) |
| `web/` | Preact dashboard (TypeScript). Built into `internal/webui/dist` and embedded in the binary |
| `android/` | Kotlin/Compose app around the Go core |

**Go notes for C/C++ people:** files ending in `_linux.go` / `_windows.go`, or with a `//go:build` line, only compile on that OS (like `#ifdef`). A package is a folder. `go vet` is the linter, `gofmt` the formatter.

## Common changes

- **New database column/table:** append a SQL string to `migrations` in `internal/store/store.go`. Never edit old entries.
- **New REST endpoint:** add it in `internal/hub/routes.go`, check rights with the request context (`ctxOf(r)`), record it with `h.audit(...)`, and return errors as `{error:{code,message,hint}}` via `writeErr`.
- **New Hub → agent command:** add the message to `internal/proto`, handle it in the `switch` in `internal/agent/agent.go`.
- **New metric:** fill it in `internal/metrics` for each OS, show it in `web/src/pages/device.tsx`.
- **New alert channel:** add a case to `notify.Send` and a wizard in `web/src/pages/alerts.tsx`.
- **New right:** add a bit to the rights mask in the hub and to `R`/`RightNames` in `web/src/api/types.ts`.
- **New page:** add a lazy route in `web/src/app.tsx`. Every screen needs loading, empty, error and success states, and must use the tokens in `web/src/styles/tokens.css`.

## Rules

- Dependencies must be MIT/BSD/Apache-style. No GPL/AGPL code linked into Rouse (ffmpeg is run as a separate program, never linked).
- Never log secrets. Never suggest port forwarding.
- Any new remote-control capability needs a right, a device-side switch to refuse it, a visible indicator while it runs, and an Activity entry.
- Initial dashboard JS+CSS must stay under 90 KB gzipped (`npm run build` checks).
