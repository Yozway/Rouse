## Which file do I download?

Install **Tailscale** first on every device, all signed in to the same account. Then:

| Your device | What to do |
|---|---|
| 🪟 **Windows PC / laptop** (almost all PCs) | Download **[Rouse-Setup.exe](https://github.com/Yozway/Rouse/releases/latest/download/Rouse-Setup.exe)** and double-click it. Or in PowerShell (admin): `irm https://github.com/Yozway/Rouse/releases/latest/download/install.ps1 \| iex` |
| 🪟 Windows on ARM (Surface Pro X, Snapdragon laptops) | Use the PowerShell command. Manual: [rouse-windows-arm64.exe](https://github.com/Yozway/Rouse/releases/latest/download/rouse-windows-arm64.exe) |
| 📱 **Android phone** | Download **[rouse-android.apk](https://github.com/Yozway/Rouse/releases/latest/download/rouse-android.apk)** on the phone, install it, choose **Use Rouse on this phone** |
| 🐧 **Linux PC / Raspberry Pi** | `curl -fsSL https://github.com/Yozway/Rouse/releases/latest/download/install.sh \| sudo sh` |
| 🍎 **Mac** (Apple or Intel chip) | The same `curl … \| sudo sh` command in Terminal |
| 📱 **iPhone / iPad**, or any device you only use as a remote | Nothing to download. Open `http://<any-device-name>:8765` in the browser and **Add to Home Screen** |

Then open the dashboard on any device: `http://localhost:8765` on a PC, **Open dashboard** in the Android app, or `http://<device-name>:8765` from anywhere on your Tailscale. No Hub, no password: your Tailscale account signs you in.

Every file is listed in [SHA256SUMS.txt](https://github.com/Yozway/Rouse/releases/latest/download/SHA256SUMS.txt) and the installers check it. Builds aren't code-signed, so Windows/macOS may warn once ([how to continue](https://github.com/Yozway/Rouse/blob/main/docs/guides/03-add-windows.md)).
