//go:build !android && (cgo || !darwin)

package main

import (
	"fmt"
	"sync"

	"fyne.io/systray"
	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/proto"
)

type tray struct {
	hc       *agent.HelperClient
	mu       sync.Mutex
	status   *systray.MenuItem
	sessHdr  *systray.MenuItem
	endAll   *systray.MenuItem
	allow    *systray.MenuItem
	ask      *systray.MenuItem
	pause    *systray.MenuItem
	reply    *systray.MenuItem
	privacy  proto.Privacy
	sessions []agent.SessionInfo
}

func runTray(hc *agent.HelperClient) {
	t := &tray{hc: hc}
	hc.Tray = t
	systray.Run(func() {
		systray.SetIcon(trayIcon(false))
		systray.SetTitle("")
		systray.SetTooltip("Rouse")
		t.status = systray.AddMenuItem("Rouse: connecting…", "")
		t.status.Disable()
		systray.AddSeparator()
		t.sessHdr = systray.AddMenuItem("Nobody is connected", "")
		t.sessHdr.Disable()
		t.endAll = systray.AddMenuItem("End remote session now", "Disconnect everyone controlling this device")
		t.endAll.Hide()
		t.reply = systray.AddMenuItem("Reply to the person helping you…", "")
		systray.AddSeparator()
		t.allow = systray.AddMenuItemCheckbox("Allow remote control", "Let people with access control this device", true)
		t.ask = systray.AddMenuItemCheckbox("Ask me before anyone connects", "Show a prompt each time", false)
		t.pause = systray.AddMenuItemCheckbox("Pause Rouse", "Turn off everything except monitoring", false)
		go t.loop()
		go hc.Run()
	}, func() {})
}

func (t *tray) loop() {
	for {
		select {
		case <-t.endAll.ClickedCh:
			t.hc.EndAll()
		case <-t.reply.ClickedCh:
			go t.hc.Reply()
		case <-t.allow.ClickedCh:
			t.mu.Lock()
			p := t.privacy
			p.AllowControl = !p.AllowControl
			t.mu.Unlock()
			t.hc.SetPrivacy(p)
		case <-t.ask.ClickedCh:
			t.mu.Lock()
			p := t.privacy
			p.AskConsent = !p.AskConsent
			t.mu.Unlock()
			t.hc.SetPrivacy(p)
		case <-t.pause.ClickedCh:
			t.mu.Lock()
			p := t.privacy
			p.Paused = !p.Paused
			t.mu.Unlock()
			t.hc.SetPrivacy(p)
		}
	}
}

func check(m *systray.MenuItem, on bool) {
	if on {
		m.Check()
	} else {
		m.Uncheck()
	}
}

func (t *tray) SetState(state, hub, name string, p proto.Privacy) {
	t.mu.Lock()
	t.privacy = p
	t.mu.Unlock()
	label := map[string]string{"online": "Connected to your Hub", "offline": "Can't reach the Hub", "connecting": "Connecting…", "blocked": "Disconnected by the Hub owner"}[state]
	if label == "" {
		label = state
	}
	if name != "" {
		label = name + " · " + label
	}
	t.status.SetTitle("Rouse: " + label)
	check(t.allow, p.AllowControl)
	check(t.ask, p.AskConsent)
	check(t.pause, p.Paused)
	tip := "Rouse — " + label
	if p.Paused {
		tip += " (paused)"
	}
	systray.SetTooltip(tip)
}

func (t *tray) SetSessions(s []agent.SessionInfo) {
	t.mu.Lock()
	t.sessions = s
	t.mu.Unlock()
	if len(s) == 0 {
		systray.SetIcon(trayIcon(false))
		t.sessHdr.SetTitle("Nobody is connected")
		t.endAll.Hide()
		return
	}
	systray.SetIcon(trayIcon(true))
	names := ""
	for i, x := range s {
		if i > 0 {
			names += ", "
		}
		names += fmt.Sprintf("%s (%s, %s)", x.User, x.Kind, fmtSince(x.Since))
	}
	t.sessHdr.SetTitle("Connected now: " + names)
	t.endAll.Show()
}
