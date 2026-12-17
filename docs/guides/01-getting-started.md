# 1 · Getting started

Welcome! By the end of these guides you'll be able to wake, monitor, and control your devices from anywhere. Total time is about 15 minutes.

## What you'll need

- ✅ **The devices you want to use**: Windows, Linux, Raspberry Pi, Mac, Android, plus any phone or tablet you control from.
- ✅ **A free Tailscale account.** It connects your devices privately from anywhere, and it's also how you sign in to Rouse.
- ✅ **For waking PCs:** the PC should be connected to your router **with a cable** (Wi-Fi wake-up rarely works).

You **don't** need a Hub, a server, or anything that stays on all the time. Every device runs Rouse, and you can open the dashboard on whichever one is on.

> 💡 **How waking works without a Hub.** A PC that's off can't hear the internet, so something at home has to "ring its doorbell". Rouse asks any of your devices that happens to be on at home (a laptop, a phone on the home Wi-Fi). If nothing is on, see [other ways to wake it](07-wake-on-lan.md#when-nothing-else-is-on-at-home).

## Step 1: Install Tailscale everywhere

1. Go to **tailscale.com/download** and install Tailscale on **every device**: the ones you control and the ones you control from (including an iPhone, if you have one).
2. Sign in on all of them with **the same account** (Google, Microsoft, GitHub, or Apple). This account *is* your Rouse login.
3. Open the **Tailscale admin console** (login.tailscale.com/admin/machines). You should see all your devices listed.

### Two useful Tailscale settings

**Turn off key expiry for PCs you want to reach while away.** By default, Tailscale signs devices out every 180 days.
- In the admin console, click **⋯** next to the PC → **Disable key expiry**.

**On Android, keep Tailscale connected:**
- Android **Settings → Network & internet → VPN → ⚙ next to Tailscale → turn on "Always-on VPN"**.
- Set Tailscale's battery usage to **Unrestricted** (Settings → Apps → Tailscale → Battery).

👉 Next: **[Install Rouse on your devices](02-install-rouse.md)**

## Keeping it safe (read once)

- **Never port-forward Rouse** on your router. Tailscale already gives you secure access from anywhere.
- Your Tailscale account protects everything, so give it a strong password or passkey and turn on two-step sign-in with Google/Microsoft/GitHub/Apple.
- Don't share your whole tailnet. To give someone access, share only the devices they need in Tailscale, then add their login in **Rouse → Settings → People**.
- If you lose a phone, remove it in the Tailscale admin console. That cuts it off from Rouse too.
- To cut off a device you no longer trust: device → **Settings → Disconnect**.
