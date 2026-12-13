# 1 · Getting started

Welcome! By the end of these guides you'll be able to wake, monitor, and control your devices from anywhere. Total time is about 20 minutes.

## What you'll need

- ✅ **One always-on device to be your Hub.** Any of these works:
  - an **old Android phone** (Android 8 or newer) kept on a charger, *or*
  - a **Raspberry Pi** or any Linux machine that stays on, *or*
  - a **Windows PC or Mac** that stays on.
- ✅ **The devices you want to control**: Windows, Linux, Raspberry Pi, Mac, or Android.
- ✅ **A free Tailscale account.** This lets your devices reach each other securely from anywhere.
- ✅ **For waking PCs:** the PC should be connected to your router **with a cable** (Wi-Fi wake-up rarely works).

> 💡 **New to this?** The Hub is like a doorbell at home. When you're away, you ring it from your phone, and it wakes up your PC for you.

## Step 1: Install Tailscale everywhere

Tailscale puts all your devices on a private network that works from anywhere, with no router settings to change.

1. Go to **tailscale.com/download** and install Tailscale on:
   - your **Hub** device,
   - **every device you want to control**,
   - **every phone or computer you'll control from** (including your iPhone, if you have one).
2. Sign in on all of them with **the same account** (Google, Microsoft, GitHub, or Apple).
3. Open the **Tailscale admin console** (login.tailscale.com/admin/machines). You should see all your devices listed.


### Two important Tailscale settings

**Turn off key expiry for your Hub and always-on devices.** By default, Tailscale signs devices out every 180 days. Your Hub must never get signed out while you're away.
- In the admin console, click **⋯** next to the Hub (and your PCs) → **Disable key expiry**.

**On Android devices, make Tailscale always on:**
- Android **Settings → Network & internet → VPN → ⚙ next to Tailscale → turn on "Always-on VPN"**.
- Also set Tailscale's battery usage to **Unrestricted** (Settings → Apps → Tailscale → Battery).

## Step 2: Choose your Hub

| Hub device | Good for | Notes |
|---|---|---|
| **Old Android phone** | Most people | Uses about as much power as a phone charger. Keep it plugged in and on Wi-Fi |
| **Raspberry Pi** | Tinkerers | Very reliable; plug it into the router with a cable |
| **Always-on PC/Mac** | If you already have one | Make sure it never sleeps |

👉 Next: **[Set up your Hub](02-set-up-the-hub.md)**

## Keeping it safe (read once)

- **Never port-forward Rouse** on your router. Tailscale already gives you secure access from anywhere.
- Use a strong password for your account. Invite other people with their own accounts instead of sharing yours.
- If you lose a phone, sign it out from another device right away: **Settings → Signed-in browsers → Sign out**.
- To cut off a device you no longer trust: device → **Settings → Disconnect**. It stays listed but can't be reached until you allow it again.
