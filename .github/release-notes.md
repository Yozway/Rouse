## Which file do I download?

| Your device | What to do |
|---|---|
| 📱 **Android phone** (Hub, or a phone you want to control) | Download **[rouse-android.apk](https://github.com/Yozway/Rouse/releases/latest/download/rouse-android.apk)** on the phone and install it |
| 🪟 **Windows PC / laptop** (almost all PCs) | Don't download anything by hand: in the dashboard tap **Add device → Windows → Download setup file** and double-click it on that PC (Windows Hubs), or paste the command into PowerShell (admin). It picks the right file. Manual: [rouse-windows-amd64.exe](https://github.com/Yozway/Rouse/releases/latest/download/rouse-windows-amd64.exe) |
| 🪟 Windows on ARM (Surface Pro X, Snapdragon laptops) | Same command. Manual: [rouse-windows-arm64.exe](https://github.com/Yozway/Rouse/releases/latest/download/rouse-windows-arm64.exe) |
| 🐧 **Linux PC** | **Add device → Linux** and paste the command in a terminal. Manual: [rouse-linux-amd64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-linux-amd64) |
| 🍓 Raspberry Pi 4/5 (64-bit OS) | Same command. Manual: [rouse-linux-arm64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-linux-arm64) |
| 🍓 Raspberry Pi 2/3 (32-bit OS) | Same command. Manual: [rouse-linux-armv7](https://github.com/Yozway/Rouse/releases/latest/download/rouse-linux-armv7) |
| 🍎 **Mac with Apple chip** (M1–M4) | **Add device → Mac** and paste the command in Terminal. Manual: [rouse-darwin-arm64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-darwin-arm64) |
| 🍎 Mac with Intel chip | Same command. Manual: [rouse-darwin-amd64](https://github.com/Yozway/Rouse/releases/latest/download/rouse-darwin-amd64) |
| 📱 **iPhone / iPad**, or any device you only use as a remote | Nothing to download. Open the dashboard in the browser and **Add to Home Screen** |

Not sure which Windows/Mac you have? Windows: *Settings → System → About → System type*. Mac: *Apple menu → About This Mac → Chip*.

The install commands check every file against [SHA256SUMS.txt](https://github.com/Yozway/Rouse/releases/latest/download/SHA256SUMS.txt). Builds aren't code-signed, so Windows/macOS may warn once ([how to continue](https://github.com/Yozway/Rouse/blob/main/docs/guides/03-add-windows.md)).
