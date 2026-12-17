# 6 · Add an Android phone or tablet

Time: about 3 minutes, plus 3 more for the optional remote control setup. Android 8 or newer.

## Steps

1. On the Android device, install Tailscale (Play Store), sign in with **your** account, and turn on **Always-on VPN** ([how](01-getting-started.md#two-useful-tailscale-settings)).
2. Download **[rouse-android.apk](https://github.com/Yozway/Rouse/releases/latest/download/rouse-android.apk)** on the phone and install it.
3. Open **Rouse** → **Use Rouse on this phone**.
4. Follow the checklist (notifications, battery **Don't optimize**). Within about 20 seconds the phone shows up on your other devices, and **Open dashboard** on the phone shows them.

Monitoring, files, terminal, lock and alerts now work.

## Allow remote control (optional, one time)

This lets you see and control the phone's screen from another device.

1. In Rouse, open **Checklist → Remote control of this phone → Set up**.
2. **Android 13 and newer only:** Android blocks this permission for apps installed outside the Play Store until you allow it:
   - Open **Settings → Apps → Rouse**.
   - Tap **⋮** (top-right) → **Allow restricted settings** → confirm.
3. Back in Rouse, tap **Open Accessibility settings** → **Rouse** → turn it **on** → **Allow**.
4. Done! ✓

**Each time you connect**, the phone shows Android's screen-sharing prompt. Someone must tap **Start now** (or **Entire screen**). This is an Android security rule and can't be skipped.

## You're always in charge at the phone
Rouse → **Privacy** has switches that always win over the dashboard: **Allow remote control**, **Ask me first**, and **Pause everything**. While anyone is connected, a notification shows who, with a **Stop** button, and the Rouse home screen has **End all sessions now**.

You can also use the phone **as a remote**: Rouse → **Dashboard** opens the full dashboard inside the app.

## Limits (set by Android)
- Rouse can't **shut down** or **restart** a phone (Android doesn't allow it without root). **Lock** works.
- Android phones can't be woken from off.

## Uninstall
Dashboard → device → **Settings → Remove device**, then uninstall the app normally.
