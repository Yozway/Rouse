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

### Discord
1. In your Discord server: **Server settings → Integrations → Webhooks → New Webhook → Copy Webhook URL**.
2. In Rouse: **Alerts → Channels → Discord** → paste → **Send test**.

## Quiet hours
**Alerts → Quiet hours.** Choose a time range. Critical alerts (offline, overheating) can still come through if you want.
