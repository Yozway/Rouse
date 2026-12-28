# 2 · Install Rouse on your devices

Do this on every device. Each one must already have **Tailscale connected with your account** ([step 1](01-getting-started.md)).

| Device | How |
|---|---|
| 🪟 **Windows** | Download **[Rouse-Setup.exe](https://github.com/Yozway/Rouse/releases/latest/download/Rouse-Setup.exe)** and double-click it. Click **Yes** when Windows asks for permission. If SmartScreen warns, click **More info → Run anyway** (Rouse isn't code-signed). |
| 🐧 **Linux / Raspberry Pi** | In a terminal: `curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh \| sudo sh` |
| 🍎 **Mac** | In Terminal, the same command as Linux. Then see [Mac notes](05-add-mac.md) for screen-sharing permissions. |
| 📱 **Android** | Download **[rouse-android.apk](https://github.com/Yozway/Rouse/releases/latest/download/rouse-android.apk)** on the phone, install it, open it and pick **Use Rouse on this phone**. Follow the checklist. |
| 📱 **iPhone / iPad** | Nothing to install: there is no iPhone app. Install Rouse on at least one computer or Android phone, keep that device on, and open its dashboard in Safari (below). An iPhone can control your devices but can't be controlled. |

That's all. No codes, no passwords.

## Open the dashboard

Open it on **any device that's on**. They all show the same devices.

- **On a PC or Mac with Rouse:** go to `http://localhost:8765`.
- **On the Android phone:** open the Rouse app → **Open dashboard**.
- **From anywhere else** (iPhone, a friend's laptop with your Tailscale): open `http://<device-name>:8765`, where `<device-name>` is the name shown in the Tailscale app, for example `http://home-pc:8765`. You're signed in automatically because Tailscale knows it's you.

Tip: add it to your home screen so it opens like an app ([how](08-use-rouse-anywhere.md#add-to-home-screen)).

New devices appear on their own within about 20 seconds once Rouse is running on them. If one doesn't, check that it's online in the Tailscale app with **the same account**.

## Coming from a Hub (v0.9)?

Run Rouse-Setup.exe (or the install command) again on the Hub and on each device. They switch to the no-Hub setup and keep their history. The old Rouse password stops working; you sign in with Tailscale from now on.

👉 Next: **[Prepare your PC for Wake-on-LAN](07-wake-on-lan.md)**
