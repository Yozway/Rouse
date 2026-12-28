package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/config"
	"github.com/yozway/rouse/internal/desktop"
	"github.com/yozway/rouse/internal/tailnet"
	"github.com/yozway/rouse/internal/term"
	"github.com/yozway/rouse/internal/wol"
)

// cmdDoctor checks the usual suspects and prints what to do about each.
func cmdDoctor(args []string) error {
	ok := func(s string) { fmt.Println("  ✓", s) }
	bad := func(s, fix string) { fmt.Println("  ✗", s); fmt.Println("     →", fix) }
	warn := func(s, fix string) { fmt.Println("  !", s); fmt.Println("     →", fix) }

	fmt.Println("Rouse doctor", version, runtime.GOOS+"/"+runtime.GOARCH)
	cfg, _ := config.LoadAgent(config.DataDir())

	fmt.Println("\nNetwork")
	ad, macs := agent.Addresses()
	if len(ad.Tailscale) > 0 {
		ok("Tailscale is connected (" + strings.Join(ad.Tailscale, ", ") + ")")
	} else {
		bad("Tailscale isn't connected on this device", "Install Tailscale from tailscale.com/download and sign in with the same account as your other devices.")
	}
	if len(ad.Tailscale) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		if st, err := tailnet.Shared().Status(ctx); err == nil {
			ok("Rouse signs you in as " + st.Self.Login)
		} else {
			bad("Rouse can't ask Tailscale who you are, so nobody can sign in here", "Open the Tailscale app and check it says Connected. If it does, update Tailscale and Rouse.")
		}
		cancel()
	}
	if ad.MagicDNS != "" {
		ok("MagicDNS name: " + ad.MagicDNS)
	}
	if len(ad.LAN) > 0 {
		ok("On a home network (" + strings.Join(ad.LAN, ", ") + ")")
	} else {
		warn("No home network address found", "Wake-on-LAN only works when this device is on the same network as the PC it wakes.")
	}
	if cfg != nil && cfg.HubURL != "" && cfg.Mode != "hub" {
		cl := &http.Client{Timeout: 4 * time.Second}
		if r, err := cl.Get(strings.TrimRight(cfg.HubURL, "/") + "/api/health"); err == nil {
			r.Body.Close()
			ok("The Hub answers at " + cfg.HubURL)
		} else {
			bad("Can't reach the Hub at "+cfg.HubURL, "Make sure the Hub is on and both devices show as connected in the Tailscale app.")
		}
	}

	fmt.Println("\nService")
	if st, _ := serviceStatus(); st == "running" {
		ok("Rouse service is running")
	} else {
		warn("Rouse service is "+st, "Run `sudo rouse service install` (Windows: as administrator).")
	}

	fmt.Println("\nWake-on-LAN (to be woken)")
	if len(macs) > 0 {
		ok("Network adapter MAC: " + strings.Join(macs, ", "))
	}
	switch runtime.GOOS {
	case "linux":
		for _, n := range wol.PhysicalNets() {
			out, err := exec.Command("ethtool", n.Iface).Output()
			if err != nil {
				warn("Couldn't check Wake-on-LAN on "+n.Iface, "Install ethtool, or check your BIOS: enable \"Wake on LAN\" / \"Power On By PCI-E\".")
				continue
			}
			s := string(out)
			if strings.Contains(s, "Wake-on: g") {
				ok("Wake-on-LAN is on for " + n.Iface)
			} else if strings.Contains(s, "Supports Wake-on") {
				bad("Wake-on-LAN is off for "+n.Iface, "Run `sudo ethtool -s "+n.Iface+" wol g` and see docs/guides/07-wake-on-lan.md to make it permanent.")
			}
		}
	case "windows":
		warn("Check Wake-on-LAN in Device Manager", "Network adapter → Properties → Power Management: tick \"Allow this device to wake the computer\" and \"Only allow a magic packet\". Turn off Fast Startup. See docs/guides/07-wake-on-lan.md.")
	case "darwin":
		warn("Macs wake from sleep only", "System Settings → Battery/Energy → \"Wake for network access\".")
	}

	fmt.Println("\nRemote control")
	if a, note := desktop.Available(); a {
		ok("Screen sharing works here" + suffix(note))
	} else if runningAsSystem() {
		warn("Screen sharing runs through the tray helper", "Sign in to the desktop; the Rouse icon should appear in the tray/menu bar. "+note)
	} else {
		bad("Screen sharing isn't available", note)
	}
	if desktop.H264Available() {
		ok("Smooth video (H.264) using " + desktop.EncoderName())
	} else {
		warn("Smooth video (H.264) is off; Rouse uses sharp still frames instead", "Install ffmpeg for smoother remote desktop (Windows: winget install ffmpeg; macOS: brew install ffmpeg; Linux: apt install ffmpeg).")
	}
	if len(term.Shells()) > 0 {
		ok("Terminal shells: " + strings.Join(term.Shells(), ", "))
	}
	if runtime.GOOS == "linux" && os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		warn("This desktop uses Wayland (beta)", "You'll approve screen sharing once. For best results choose \"Ubuntu on Xorg\" at the sign-in screen.")
	}
	if cfg != nil {
		fmt.Printf("\nPrivacy on this device: remote control %s, ask first %s, paused %s\n", onOff(cfg.Privacy.AllowControl), onOff(cfg.Privacy.AskConsent), onOff(cfg.Privacy.Paused))
	}
	return nil
}

func suffix(s string) string {
	if s == "" {
		return ""
	}
	return " (" + s + ")"
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
