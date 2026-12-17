# 7 · Prepare your PC for Wake-on-LAN

Wake-on-LAN lets Rouse turn on a PC that's **off or asleep**. It needs three things:

1. ✅ The PC is connected to the router **with an Ethernet cable**
2. ✅ Wake-on-LAN is on in the **BIOS/UEFI**
3. ✅ Wake-on-LAN is on in **Windows** (or Linux)

When you tap **Wake**, Rouse asks **any of your devices that is on at home** to send the wake-up signal (a laptop, a phone on the home Wi-Fi, a Pi). Nothing has to be on all the time; if nothing is on right then, see [below](#when-nothing-else-is-on-at-home).

Do these steps **at home**, then test before you rely on it.

---

## Part 1: BIOS / UEFI settings

1. Restart the PC and press the setup key while it starts: usually **Del** or **F2** (some laptops: **F10**, **F12**, **Esc**).
2. Look in **Advanced**, **Power Management**, or **APM** for these and set them as shown. Names vary by brand:

| Brand | Turn **ON** | Turn **OFF** |
|---|---|---|
| ASUS | Power On By PCI-E | ErP Ready |
| MSI | Resume By PCI-E Device / Wake Up Event Setup | ErP Ready |
| Gigabyte | Wake on LAN / Resume by PCIe | ErP |
| ASRock | PCIE Devices Power On | Deep Sleep |
| Dell / HP / Lenovo | Wake on LAN (sometimes "LAN Only") | Deep Sleep Control / Energy Efficient |

3. **Optional but handy:** set **Restore on AC Power Loss** to **Power On**, so the PC turns itself back on after a power cut.
4. **Save and exit** (usually F10).

> Can't find it? Search for "<your motherboard model> wake on lan bios" or ask Claude with your exact model.

---

## Part 2: Windows settings

### 2a. Network adapter
1. Right-click **Start → Device Manager**.
2. Expand **Network adapters** → double-click your **Ethernet** adapter (e.g. *Intel Ethernet…* or *Realtek PCIe GbE…*).
3. **Power Management** tab:
   - ☑ Allow this device to wake the computer
   - ☑ Only allow a magic packet to wake the computer
4. **Advanced** tab. Set whichever of these exist:
   - **Wake on Magic Packet** → Enabled
   - **Shutdown Wake-On-Lan** / **Wake on LAN after shutdown** → Enabled
   - **Energy Efficient Ethernet**, **Green Ethernet** → Disabled
5. Click **OK**.

### 2b. Turn off Fast Startup
Fast Startup often stops Wake-on-LAN from working after a shutdown.
1. Press **Win + R**, type `powercfg.cpl`, press Enter.
2. **Choose what the power buttons do** → **Change settings that are currently unavailable**.
3. Untick **Turn on fast startup** → **Save changes**.

---

## Part 2 (Linux instead)
```bash
# Find your Ethernet interface name (e.g. enp3s0)
ip link
# Enable now
sudo ethtool -s enp3s0 wol g
# Make it permanent (NetworkManager)
nmcli connection show            # find the wired connection's name
sudo nmcli connection modify "Wired connection 1" 802-3-ethernet.wake-on-lan magic
```
`rouse doctor` will tell you if Wake-on-LAN is still off.

---

## Part 3: Test it
1. On the dashboard, open the PC → make sure **Settings → Wake** shows its network card (Rouse learns this automatically).
2. **Shut down** the PC normally.
3. Wait 30 seconds, then tap **Wake** on the dashboard.
4. 🎉 It should be **Online** within about a minute.

Didn't work? See [Troubleshooting → Wake-on-LAN](10-troubleshooting.md#wake-on-lan-doesnt-work).

---

## Devices without Rouse (NAS, other PCs)
**＋ Add device → Something without Rouse (wake only)**. Enter its name and MAC address, or tap **Find on my network** (available when your Hub is a PC or Pi).

How to find a MAC address:
- **Windows:** Command Prompt → `ipconfig /all` → *Physical Address* under your Ethernet adapter.
- **Linux:** `ip link` → the `link/ether` value.
- **Mac:** System Settings → Network → Ethernet → Details → Hardware.
- **NAS / router:** usually on its status or network page.

## When nothing else is on at home

Wake-on-LAN has to come from inside your home network, so if every device is off or away, Rouse has no one to ask. Options that don't need an always-on device:

- **Your router.** Many routers can send Wake-on-LAN from their app or web page (ASUS, FRITZ!Box, TP-Link Deco/Omada, OpenWrt, UniFi, MikroTik and others). Use it from the router's own phone app, which works from away.
- **A smart plug** (any with an app). In the BIOS set **Restore on AC Power Loss → Power On**. Shut the PC down normally; to start it, turn the plug off and on again from the plug's app. The PC boots as if after a power cut. Only do this after a proper shutdown.
- **Leave it asleep instead of off.** Sleep uses about 1–3 W. A sleeping PC with Wake-on-LAN still needs a wake-up signal, so this helps only with one of the options above or a device at home.

Once the PC is on, it shows up in Rouse within about 20 seconds.

