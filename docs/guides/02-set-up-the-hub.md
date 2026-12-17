# 2 · Set up your Hub (older setup)

> **You probably don't need this page.** Since v0.10, Rouse works without a Hub: install it on each device and sign in with Tailscale. See **[Install Rouse on your devices](02-install-rouse.md)**. This page is for people who still want one always-on Hub with Rouse passwords (install with `-AsHub` on Windows or `rouse service install --hub`).

Pick the section for your Hub device. You only need **one** Hub.

---

## Option A: Old Android phone (recommended)

1. On the phone, open **github.com/Yozway/Rouse/releases/latest** and download **`rouse-android.apk`**.
2. Open the downloaded file. If Android asks, allow your browser to **install unknown apps**, then tap **Install**.
3. Open **Rouse** → **Get started** → **Make this the Hub**.
4. Follow the **checklist**. Each row has a **Fix** button that takes you to the right setting:
   - Allow notifications
   - Battery: **Don't optimize** (very important, or Android will stop Rouse while you're away)
   - Connected to your home Wi-Fi
   - Tailscale installed and connected
5. When everything is green, tap **Continue**. A big **QR code** appears.
6. **Scan the QR with your main phone's camera** (or tap **Share link** and open it on a computer with Tailscale).
7. Choose your **username and password**. This creates the **Owner** account, and the dashboard opens. 🎉

> Lost the QR before you finished? Open Rouse on the Hub phone. It shows the setup code again until the owner account exists.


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
   curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh | sudo sh -s -- --as-hub
   ```
3. When it finishes, it prints a **QR code** and a link. Scan it with your phone (or open the link), then choose your **username and password**.
   - Lost the QR? Run `sudo rouse setup-code` to show it again (works over SSH too).
4. Rouse is now a system service and starts on boot. Check it with `rouse status`.

---

## Option C: Windows PC (always on)

1. Open **PowerShell as administrator** (Start → type *PowerShell* → right-click → **Run as administrator**).
2. Paste and press Enter:
   ```powershell
   & ([scriptblock]::Create((irm https://github.com/Yozway/Rouse/releases/latest/download/install.ps1))) -AsHub
   ```
   - Rouse isn't code-signed. If SmartScreen ever warns about `rouse.exe`, click **More info → Run anyway**.
3. It installs Rouse as a service, allows it through the firewall **only** on private networks and Tailscale, and prints a setup link and QR.
4. Scan the QR (or open the link) and choose your **username and password**.
5. Make sure this PC **never sleeps**: Settings → System → Power → **Screen and sleep → When plugged in, put my device to sleep after: Never**.

---

## Option D: Mac (always on)

1. Open **Terminal** and run:
   ```bash
   curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh | sudo sh -s -- --as-hub
   ```
   - Rouse isn't code-signed. If macOS ever says it can't be opened: **System Settings → Privacy & Security → scroll down → Open Anyway**.
2. Scan the QR it prints (or open the link) and choose your **username and password**.
3. Prevent sleep: **System Settings → Energy (or Battery → Options) → turn on "Prevent automatic sleeping when the display is off"**.

---

## Invite other people (optional)
**Settings → People → Add a person.** Pick a role, copy the one-time link and send it (it expires in 7 days). They choose their own username and password.

| Role | Can |
|---|---|
| **Owner** | Everything, including people and Hub settings |
| **Admin** | Everything except managing the Owner |
| **Operator** | Use devices (wake, power, control, terminal, files) in the groups you give them |
| **Viewer** | Watch status and charts only |

Device **groups** (Settings → Groups) let you give someone rights to only some devices, for example "Kids' PCs: wake and view only".

✅ **Done?** Your phone now shows the Rouse dashboard with your Hub listed.
Tip: add it to your home screen now. See [Use Rouse from anywhere](08-use-rouse-anywhere.md#add-to-home-screen).

👉 Next, add your devices: [Windows](03-add-windows.md) · [Linux & Pi](04-add-linux-and-pi.md) · [Mac](05-add-mac.md) · [Android](06-add-android.md)
