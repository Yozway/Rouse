# 10 · Troubleshooting

**First, try this:** on the device with the problem, run `rouse doctor` (Windows: in PowerShell as admin). It checks everything and tells you what to fix. On Android, open Rouse → **Checklist**.

## Can't open the dashboard / "Can't reach Rouse"
1. Is **Tailscale connected** on the device you're holding, with **your** account? Open the Tailscale app and check.
2. Is the device you're opening **on**? Try another one's address: `http://<device-name>:8765`, or `http://localhost:8765` on a PC with Rouse.
3. "isn't allowed to use this Rouse": the device you're holding is signed in to a different Tailscale account. Switch accounts, or have the owner add that login in **Settings → People**.
4. "can't check who you are with Tailscale", or a Mac says "Tailscale isn't running on this device" although it's connected: update Rouse on **that** device to v0.11.1 or newer by running the install command again. Older versions couldn't talk to Tailscale's Mac app. Still there? Run `sudo rouse doctor` on it.
5. **iPhone:** type the whole address, with `http://` and `:8765`. It must be the name of a device that has Rouse, not the iPhone's own name.
6. Android stopped after a while? Battery optimization was probably turned back on, or your phone brand needs extra steps. Open Rouse → Checklist.

## A device is missing
- It appears within about 20 seconds once Rouse runs on it and it's online in Tailscale **with the same account**. Shared devices from someone else's tailnet are never added automatically.
- Run `rouse doctor` on it.

## A device shows Offline but it's on
- Check Tailscale is connected on that device.
- Windows: open **Services** → **Rouse** should be *Running*. Restart it.
- Linux: `sudo systemctl status rouse`.
- Was the device removed from the dashboard? Re-add it with **＋ Add device**.

## Wake-on-LAN doesn't work
Go through these in order. Most problems are the first three.
1. **The PC must use an Ethernet cable.** Wi-Fi wake-up almost never works.
2. **BIOS:** Wake-on-LAN / Power On By PCI-E **on**, **ErP / Deep Sleep off** ([guide](07-wake-on-lan.md#part-1-bios--uefi-settings)).
3. **Windows Fast Startup must be off** ([guide](07-wake-on-lan.md#2b-turn-off-fast-startup)).
4. Network adapter settings: *Wake on Magic Packet* enabled, *Allow this device to wake the computer* ticked.
5. Is there a Rouse device that's **on and on the same home network** as the PC? The dashboard says which device it used ("Woken via Living-room phone").
6. After a power cut, some PCs won't wake until they've been turned on once by hand. Set **Restore on AC Power Loss → Power On** in the BIOS.
7. Some network cards only wake from **sleep**, not from shutdown. Try sleep first to narrow it down.

## Remote desktop problems
| Problem | Fix |
|---|---|
| Black screen (Windows) | Make sure someone is logged in. Login-screen control comes in a later version |
| Black screen (Mac) | Turn on **Screen Recording** for Rouse ([guide](05-add-mac.md#allow-remote-control-one-time)) |
| Can see but can't click (Mac) | Turn on **Accessibility** for Rouse |
| Wayland asks every time | Tick "Remember" in the share dialog; update your desktop if there's no such option |
| Android: can see but can't tap | Turn on Rouse in **Accessibility** (and "Allow restricted settings" first on Android 13+) |
| Laggy | Quality → **Smooth**; check the stats show **Direct**. "Relayed" is slower. Install ffmpeg on the device for H.264 |
| Stats say JPEG although ffmpeg is installed | Restart Rouse on the device after installing ffmpeg; on Firefox, H.264 decoding may be unavailable, so JPEG is used |
| "Waiting for someone to accept" | "Ask before remote control" is on for that device. Turn it off in the device's settings if you want unattended access |

## Terminal or files won't open
- Try again: session links last 60 seconds.
- If it says it's **relayed** and it's slow, the device may not be on Tailscale. Install and sign in to Tailscale there.

## Forgot your password
With the no-Hub setup there is no Rouse password: you sign in with Tailscale. With the older Hub setup:
- An Owner or Admin can open you in **Settings → People** and tap **New password link**.
- Or, on the Hub machine: `sudo rouse reset-password <username>` prints a temporary password.

## The Android app uses too much battery or gets warm
- Make sure it's on Wi-Fi, not mobile data.
- Lower the screen timeout and leave the screen off.
- Remove the case and keep the phone somewhere cool.

## Still stuck?
Open an issue using the **Setup help** template on GitHub, and include the output of `rouse doctor`.
