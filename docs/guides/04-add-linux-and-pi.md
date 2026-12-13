# 4 · Add a Linux machine or Raspberry Pi

Time: about 2 minutes. Works on Ubuntu, Debian, Linux Mint, Fedora, Arch, Raspberry Pi OS (64-bit recommended), and most other distros using systemd.

## Steps

1. Make sure Tailscale is connected: `tailscale status`.
2. On your dashboard: **＋ Add device → Linux** (or **Raspberry Pi**). Tap **Copy**.
3. In a terminal on the machine (or over SSH), paste and run the command. It looks like:
   ```bash
   curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh | sudo sh -s -- --hub http://my-hub:8765 --code K7QM-2XRP-9D
   ```
   It asks for your password (sudo) once, checks the download against `SHA256SUMS.txt`, and installs `/usr/local/bin/rouse` as a systemd service.
4. Your dashboard shows **"Connected!"** Name it and tap **Done**.

## Remote desktop on Linux

| Your desktop session | What to expect |
|---|---|
| **X11** (e.g. Linux Mint, Xubuntu, older Ubuntu, Raspberry Pi OS with X11) | Works right away, no prompts |
| **Wayland** (e.g. Ubuntu 22.04+, Fedora with GNOME/KDE) | The first time you connect, a **"Share screen / Allow remote control"** window appears on the machine. Tick **"Remember"** (if shown) and click **Share/Allow**. After that it connects without asking |

Not sure which you have? Run `echo $XDG_SESSION_TYPE`.

**Smoother video (optional):** install ffmpeg (`sudo apt install ffmpeg`, `sudo dnf install ffmpeg`, or `sudo pacman -S ffmpeg`) and restart Rouse. Remote desktop then uses H.264 (with VA-API on Intel/AMD where available). Without it, Rouse sends JPEG tiles.

> On Wayland, someone must be at the machine for that first approval. Do it before you leave home.

> Headless server or a Pi with no desktop? Monitoring, terminal, files, power and wake all work. Remote desktop needs a graphical session.

## Useful commands
```bash
rouse status          # is it connected to the Hub?
rouse doctor          # checks everything and suggests fixes
sudo systemctl restart rouse
journalctl -u rouse -f    # live logs
```

## Uninstall
Dashboard → device → **Settings → Remove device**, or on the machine: `curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh | sudo sh -s -- --uninstall`.
