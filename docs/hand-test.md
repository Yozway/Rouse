# Hand-test list (v1)

Automated tests cover the Go packages and the dashboard build; a headless browser run covered every dashboard screen against fake devices. These are the things only real hardware can prove. Tick them on your devices before tagging v1.0.0.

Legend: **W** Windows · **L** Linux X11 · **LW** Linux Wayland · **M** macOS · **A** Android · **P** Pi

## 1. Hub on the old Android phone
- [ ] Install `rouse-android.apk` (allow "install unknown apps")
- [ ] Make this the Hub → checklist all green (notifications, battery unrestricted, Wi-Fi, Tailscale)
- [ ] Scan setup QR from main phone → create owner account → dashboard opens
- [ ] Reboot phone → Rouse starts by itself, dashboard reachable within 2 minutes
- [ ] Leave overnight on charger → still reachable in the morning (no OEM battery kill)
- [ ] In-app **Dashboard** tab signs in automatically

## 2. Adding devices (each platform)
- [ ] W: PowerShell command from Add device → "Connected!" within 60 s; service survives reboot; firewall rules present (`Get-NetFirewallRule -DisplayName Rouse*`)
- [ ] L / P: `curl … | sudo sh` command → connected; `systemctl status rouse` active after reboot
- [ ] M: command → Rouse.app in Applications; grant Screen Recording + Accessibility
- [ ] A: Add device → Android QR → scan in app → connected
- [ ] Wrong / expired code shows a clear error; code can't be used twice

## 3. Wake-on-LAN
- [ ] W desktop on Ethernet, shut down (Fast Startup off) → Wake from dashboard away from home (mobile data + Tailscale) → online, toast shows time
- [ ] Wake from sleep works
- [ ] Wake relayed through another device (Hub on Wi-Fi, PC on Ethernet) — Activity shows "via …"
- [ ] Scheduled wake at a set time fires
- [ ] Failure path: unplug Ethernet → "Didn't wake" sheet with reasons

## 4. Monitoring
- [ ] CPU, RAM, disks, network, uptime correct vs Task Manager / `htop`
- [ ] GPU temp on a Windows NVIDIA PC; CPU temp on Linux/Pi
- [ ] Android battery % and charging state
- [ ] 7-day power timeline fills in over a few days
- [ ] Offline alert arrives on Telegram and Discord after 5 min unplugged; "came back" follows

## 5. Remote desktop
- [ ] W: control from desktop Chrome, mouse/keyboard/wheel/clipboard both ways, Ctrl+Alt+Del button
- [ ] W → W copy and paste with Ctrl+C / Ctrl+V: text from local to remote and back; a file and several files from Explorer into a remote folder; a screenshot (Win+Shift+S) into remote Paint
- [ ] W: copy a picture on the remote and paste it on the remote → it stays the remote's picture
- [ ] W: multi-monitor switch; high-DPI scaling correct
- [ ] W with ffmpeg: stats show H.264 and hardware encoder; without ffmpeg: JPEG
- [ ] W UAC prompt while connected: note whether it is visible and clickable (login-screen control is not promised in v1)
- [ ] L X11 and LW Wayland (portal prompt once, then remembered)
- [ ] M: after permissions, view and control work
- [ ] A: screen-share prompt → view; taps, swipes, back/home/recents, typing via accessibility
- [ ] From iPhone Safari: trackpad mode, touch mode, pinch zoom, keyboard bar
- [ ] "Ask first" ON → consent dialog on target; Deny ends cleanly; 30 s timeout
- [ ] Target shows indicator (tray icon / notification) while connected; "End" on target kills session
- [ ] Via Hub relay (block direct port) still works, stats say "via Hub"

## 6. Terminal and files
- [ ] W PowerShell, L bash, M zsh, A sh: type, resize, Ctrl+C, paste
- [ ] Files: browse, upload 1 GB (pause network mid-way → resumes), download, rename, delete to trash, new folder
- [ ] Read-only file right: upload/delete buttons absent and refused by agent

## 7. People, groups, security
- [ ] Invite an Operator limited to one group → they only see that group's devices and rights
- [ ] Viewer can't wake/control (buttons hidden and API refuses)
- [ ] PIN set → control/terminal/power ask for it
- [ ] Change password → other browsers signed out
- [ ] **Disconnect** a device → sessions end immediately, it can't reconnect until **Reconnect**
- [ ] Device-side switch "Allow remote control" OFF → dashboard can't start control even as Owner
- [ ] Activity log shows all of the above with user and IP; CSV export opens in a spreadsheet

## 8. Automations, chat, alerts
- [ ] Script run on 3 devices by tag → per-device output and exit codes
- [ ] Scheduled shutdown at night fires; offline devices show in Activity
- [ ] Send message to a PC → shows on its screen; reply comes back to the dashboard
- [ ] Quiet hours suppress non-critical alerts

## 9. Updates
- [ ] Tag a release → CI publishes all assets + `SHA256SUMS.txt`
- [ ] Device settings → Update → agent updates and reconnects with the new version
