# 9 · Alerts

Get a message when something needs your attention. Rouse comes with these alerts, ready to switch on:

| Alert | Default |
|---|---|
| Device offline for 5 min | On |
| CPU or GPU above 90 °C for 2 min | On |
| Disk more than 90 % full | On |
| Android battery below 15 % and not charging | On |
| Someone started remote control | On |
| Device came online / went to sleep | Off |

Change any of them in **Alerts → Rules**. Tap the bold words to edit.

## Pick where alerts go (Alerts → Channels)

### Telegram (recommended: free, works on every phone)
1. In Telegram, open **@BotFather** → send `/newbot` → pick a name → copy the **bot token** it gives you.
2. In Rouse: **Alerts → Channels → Telegram → Connect** → paste the token.
3. Rouse shows a link to your new bot. Open it and press **Start**.
4. Rouse detects your chat automatically → tap **Send test**. 📩

### ntfy (no account needed)
1. Install the **ntfy** app (iOS/Android).
2. In Rouse: **Alerts → Channels → ntfy → Connect**. Rouse creates a private random topic and shows a QR code.
3. In the ntfy app, tap **＋** and subscribe to that topic (or scan the QR) → **Send test**.

### Discord
1. In your Discord server: **Server settings → Integrations → Webhooks → New Webhook → Copy Webhook URL**.
2. In Rouse: **Alerts → Channels → Discord** → paste → **Send test**.

### Push notifications
Only available when you use the dashboard over HTTPS ([see guide](08-use-rouse-anywhere.md#optional-https-enables-push-notifications-and-offline-loading)). On iPhone, Rouse must be added to the Home Screen first.

## Quiet hours
**Alerts → Quiet hours.** Choose a time range. Critical alerts (offline, overheating) can still come through if you want.
