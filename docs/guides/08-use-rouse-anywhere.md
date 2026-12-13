# 8 · Use Rouse from anywhere

Any device with a browser and Tailscale can be your remote: iPhone, iPad, Android, Windows, Mac, Linux.

## Sign in from a new device
1. Make sure Tailscale is connected on it.
2. Open your Hub's address in any browser, for example `http://old-phone:8765` (the Hub's Tailscale name or `100.x.y.z` address from the Tailscale app).
3. Sign in with your username and password.

Every signed-in browser is listed in **Settings → Signed-in browsers**, where you can sign any of them out. Changing your password signs out all the others.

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
- Laggy? Tap **Quality → Smooth** or **Data saver**. The stats button shows whether you're connected **Direct** (fastest) or **via Hub**, and whether the device sends **H.264** video or **JPEG** tiles. H.264 needs ffmpeg on that device and a browser with WebCodecs (Chrome, Edge, Safari 16.4+).

## Optional: HTTPS
If your Hub is a PC, Mac, or Pi, you can give the dashboard a proper secure address:
```bash
sudo tailscale serve --bg 8765
```
Tailscale prints an address like `https://my-hub.tail1234.ts.net`. Use that from now on and sign in again there. HTTPS lets the dashboard install as an app everywhere and keeps the clipboard buttons working in every browser.

> With an Android phone as the Hub, plain `http://` over Tailscale is fine: Tailscale already encrypts everything.
