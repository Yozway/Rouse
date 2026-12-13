# 2 · Set up your Hub

Pick the section for your Hub device. You only need **one** Hub.

---

## Option A: Old Android phone (recommended)

1. On the phone, open **github.com/Yozway/Rouse/releases/latest** and download **`Rouse-android-….apk`**.
2. Open the downloaded file. If Android asks, allow your browser to **install unknown apps**, then tap **Install**.
3. Open **Rouse** → **Get started** → **Make this the Hub**.
4. Follow the **checklist**. Each row has a **Fix** button that takes you to the right setting:
   - Allow notifications
   - Battery: **Don't optimize** (very important, or Android will stop Rouse while you're away)
   - Connected to your home Wi-Fi
   - Tailscale installed and connected
5. When everything is green, tap **Continue**. A big **QR code** appears.
6. **Scan the QR with your main phone's camera.** The Rouse dashboard opens, already paired. 🎉

![Android Hub checklist](../images/android-hub-checklist.png)

### Keep the Hub phone healthy
- Leave it **plugged in** and **on Wi-Fi**, somewhere it won't get hot (not on a heater or in direct sun).
- If your phone has **"Protect battery"**, **"Charge to 80%"**, or **"Adaptive charging"**, turn it on. It keeps the battery healthy when it's charging all the time.
- **Samsung, Xiaomi, Huawei, OnePlus, Oppo, Vivo** phones are aggressive about closing apps. The checklist shows a link to your brand's extra steps (from dontkillmyapp.com). Follow them.
- If the phone restarts, Rouse starts again by itself.

---

## Option B: Raspberry Pi or Linux

1. Make sure Tailscale is installed and connected (`tailscale status`).
2. Run:
   ```bash
   curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh | sh -s -- --hub
   ```
3. When it finishes, it prints a **QR code** in the terminal. Scan it with your phone's camera.
   - Lost the QR? Run `sudo rouse pair` to show a new one (works over SSH too).
4. Rouse is now a system service and starts on boot. Check it with `rouse status`.

---

## Option C: Windows PC (always on)

1. Download **`Rouse-Setup-x64.exe`** from the [latest release](https://github.com/Yozway/Rouse/releases/latest) and run it.
   - If Windows shows **"Windows protected your PC"**: click **More info → Run anyway**.
2. At the end, the setup page opens in your browser. Choose **Make this computer the Hub**.
3. When Windows asks for permission, click **Yes**. If the Windows Firewall asks, allow **Private networks**.
4. Scan the QR code with your phone.
5. Make sure this PC **never sleeps**: Settings → System → Power → **Screen and sleep → When plugged in, put my device to sleep after: Never**.

---

## Option D: Mac (always on)

1. Download **`Rouse-macOS-universal.pkg`** from the [latest release](https://github.com/Yozway/Rouse/releases/latest) and open it.
   - If macOS says it can't be opened: **System Settings → Privacy & Security → scroll down → Open Anyway**.
2. The setup page opens. Choose **Make this Mac the Hub**, then scan the QR.
3. Prevent sleep: **System Settings → Energy (or Battery → Options) → turn on "Prevent automatic sleeping when the display is off"**.

---

✅ **Done?** Your phone now shows the Rouse dashboard with your Hub listed.
Tip: add it to your home screen now. See [Use Rouse from anywhere](08-use-rouse-anywhere.md#add-to-home-screen).

👉 Next, add your devices: [Windows](03-add-windows.md) · [Linux & Pi](04-add-linux-and-pi.md) · [Mac](05-add-mac.md) · [Android](06-add-android.md)
