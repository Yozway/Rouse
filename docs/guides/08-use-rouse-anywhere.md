# 8 · Use Rouse from anywhere

Any device with a browser and Tailscale can be your remote: iPhone, iPad, Android, Windows, Mac, Linux.

## Open Rouse from a new device
1. Install Tailscale on it and sign in with **your** account.
2. Open `http://<device-name>:8765` in any browser, using the name of any of your devices that is on (from the Tailscale app), for example `http://home-pc:8765`.
3. You're signed in automatically. There's no Rouse password: Tailscale already knows it's you.

Every signed-in browser is listed in **Settings → Signed-in browsers**, where you can sign any of them out. To lock a lost device out for good, remove it in the Tailscale admin console.

## Add to Home Screen
Makes Rouse open like an app, full-screen.

- **iPhone / iPad (Safari):** tap **Share** (□↑) → **Add to Home Screen** → **Add**.
- **Android (Chrome):** tap **⋮** → **Install app** (or **Add to Home screen**).
- **Windows / Mac / Linux (Chrome or Edge):** click the **install icon** in the address bar → **Install**.

## Using it away from home
Just make sure **Tailscale is connected** on the device you're holding. Everything else works the same as at home.

## Remote desktop tips
- **On a phone:** turn it sideways. You start in **trackpad mode**:
  - drag = move the pointer · tap = click · two-finger tap = right-click
  - two-finger drag = scroll · pinch = zoom · long-press then drag = drag
  - Switch to **touch mode** in the toolbar to tap exactly where you touch.
- **Keyboard:** tap ⌨ for your phone's keyboard; the special-keys bar has Esc, Tab, Ctrl, Alt, Win, arrows and F-keys.
- **On a computer:** go full-screen and turn on **Keyboard lock** so shortcuts like Alt+Tab go to the remote PC.
- Laggy? Tap **Quality → Smooth** or **Data saver**. The stats button shows whether you're connected **Direct** (fastest) or **relayed** through the device you opened Rouse on, and whether the device sends **H.264** video or **JPEG** tiles. H.264 needs ffmpeg on that device and a browser with WebCodecs (Chrome, Edge, Safari 16.4+).

## Optional: HTTPS
On a PC, Mac, or Pi you can give the dashboard a proper secure address:
```bash
sudo tailscale serve --bg 8765
```
Tailscale prints an address like `https://my-hub.tail1234.ts.net`. Use that from now on. HTTPS lets the dashboard install as an app everywhere and keeps the clipboard buttons working in every browser.

> Plain `http://` over Tailscale is fine too: Tailscale already encrypts everything.

## Copy and paste between computers

While you control another computer from a desktop browser, the last thing you copied wins, whichever computer you copied it on:

- **Your computer → the remote one:** copy as usual, click the remote screen, press **Ctrl+V** (⌘V on a Mac). This works for text, screenshots and files. Bigger files show their progress at the bottom of the screen and are pasted when they arrive.
- **The remote one → your computer:** copy text on the remote screen, then paste on your computer. For files, use the device's **Files** tab.

Good to know:

- Pasting files with Ctrl+V works on Windows. On Mac, Linux and Android the files are saved in **Downloads › Rouse** on that device instead.
- On Windows, pasting into a folder moves the files there. If you paste into an app instead, such as a chat, a copy stays in **Downloads › Rouse**.
- Folders can't be pasted. Zip them first.
- Text can be up to 1 MB. Send longer text as a file.
- Pasting files needs the **Files** right. Both devices need Rouse v0.11.0 or newer.
