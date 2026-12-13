# 8 · Use Rouse from anywhere

Any device with a browser and Tailscale can be your remote: iPhone, iPad, Android, Windows, Mac, Linux.

## Pair a new browser
1. On a device that's already paired: **Settings → Browsers → Pair another browser**. A QR code appears.
2. On the new device (with Tailscale connected): **scan the QR with the camera**, or open the link shown below it.
3. Name the device ("Work laptop") → **Go to dashboard**.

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
- Laggy? Tap **Quality → Smooth** or **Data saver**. The stats button shows whether you're connected **Direct** (fastest) or **via Hub**.

## Optional: HTTPS (enables push notifications and offline loading)
If your Hub is a PC, Mac, or Pi, you can give the dashboard a proper secure address:
```bash
sudo tailscale serve --bg 8765
```
Tailscale prints an address like `https://my-hub.tail1234.ts.net`. Use that from now on, and pair your browsers again there. This unlocks **push notifications** (including on iPhone, when Rouse is added to the Home Screen).

> HTTPS mode isn't available when the Hub is an Android phone. Use Telegram or ntfy for alerts instead. They work great on iPhone.
