# 3 · Add a Windows PC

Time: about 3 minutes. Works on Windows 10 and 11.

## Before you start
- Tailscale is installed on the PC and signed in ([Getting started](01-getting-started.md)).
- You're signed in to Windows as an **administrator**.

## Easiest: a setup file (no PowerShell)

Download **[Rouse-Setup.exe](https://github.com/Yozway/Rouse/releases/latest/download/Rouse-Setup.exe)** on the PC and double-click it. (With the older Hub setup, the dashboard's **Add device → Windows → Download setup file** makes one that joins your Hub.)

1. On your dashboard: **＋ Add device → Windows → Download setup file**. You get `Rouse-Setup.exe`.
2. Copy or send it to the PC you're adding (USB stick, chat, email).
3. On that PC: check that Tailscale is on, then **double-click** the file and click **Yes** when Windows asks.
4. A message says **"Rouse is installed and connected ✓"**, and the PC appears on your dashboard.

Each setup file has a one-time code built in. It works **once, for 24 hours**. Treat it like a key until it's used. If Windows shows "Windows protected your PC", click **More info → Run anyway** (Rouse isn't code-signed).

## Steps (with PowerShell)

1. On your dashboard, tap **＋ Add device → Windows**. A command appears with a **Copy** button.
2. On the PC, open **PowerShell as administrator**:
   - Click **Start**, type **PowerShell**, then **right-click Windows PowerShell → Run as administrator** → **Yes**.
3. **Paste** the command (right-click inside PowerShell pastes) and press **Enter**.
4. Wait about 30 seconds. You'll see green ✓ steps, and your dashboard shows **"Connected!"** 🎉
5. Give the PC a name and an icon (🎮 for a gaming PC!) and tap **Done**.

![Add Windows device](../images/add-windows.png)

> The command downloads `rouse-windows-amd64.exe` (or arm64) from GitHub, checks it against `SHA256SUMS.txt`, and installs it to `C:\Program Files\Rouse`. Rouse isn't code-signed, so SmartScreen may warn once: **More info → Run anyway**.

### Faster remote desktop (optional)
Install **ffmpeg** (`winget install ffmpeg`), then in PowerShell as administrator copy it where the Rouse service can see it and restart Rouse: `New-Item -ItemType Directory -Force "$env:ProgramFiles\Rouse\ffmpeg\bin"; Copy-Item (Get-Command ffmpeg).Source "$env:ProgramFiles\Rouse\ffmpeg\bin\"; Restart-Service rouse`. (Rouse runs as a system service, so it can't see programs winget installs for your user only.) Remote desktop then uses H.264 video with your graphics card, which is smoother and uses less data. Without it, Rouse sends JPEG tiles, which still works fine on a home network.

## What just happened
- Rouse was installed as a Windows service, so it **starts automatically**, even before you log in.
- A firewall rule was added so Rouse is reachable **only** on private networks and Tailscale.
- A small Rouse icon appears in the system tray. It changes colour whenever someone is remotely controlling the PC.

## Optional settings (on the device's Settings tab)
- **Ask before remote control:** someone at the PC must click *Allow* first. Good for shared or family PCs.
- **Use this device to wake others:** lets this PC wake other computers on your home network.

## Want to wake this PC when it's off?
Follow **[Prepare your PC for Wake-on-LAN](07-wake-on-lan.md)**. It's a few settings in the BIOS and Windows.

## Uninstall
Dashboard → device → **Settings → Remove device**. On the PC, in PowerShell as administrator:
```powershell
& ([scriptblock]::Create((irm https://github.com/Yozway/Rouse/releases/latest/download/install.ps1))) -Uninstall
```
