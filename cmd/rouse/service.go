package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/kardianos/service"
	"github.com/yozway/rouse/internal/config"
)

type program struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func (p *program) Start(s service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.done = make(chan struct{})
	go func() {
		defer close(p.done)
		if err := run(ctx, "", runFlags{data: config.DataDir()}); err != nil {
			log.Printf("rouse stopped: %v", err)
			os.Exit(1)
		}
	}()
	return nil
}

func (p *program) Stop(s service.Service) error {
	if p.cancel != nil {
		p.cancel()
		<-p.done
	}
	return nil
}

func svcConfig() *service.Config {
	exe, _ := os.Executable()
	c := &service.Config{
		Name:        "rouse",
		DisplayName: "Rouse",
		Description: "Rouse: wake, watch, and take control of your devices.",
		Executable:  exe,
		Arguments:   []string{"run"},
		Option: service.KeyValue{
			"Restart":                "always",
			"RestartSec":             3,
			"OnFailure":              "restart",
			"OnFailureDelayDuration": "5s",
			"KeepAlive":              true,
			"RunAtLoad":              true,
			"DelayedAutoStart":       false,
			"StartType":              "automatic",
		},
	}
	if runtime.GOOS == "linux" {
		c.Dependencies = []string{"After=network-online.target tailscaled.service", "Wants=network-online.target"}
	}
	return c
}

func newService() (service.Service, error) {
	return service.New(&program{}, svcConfig())
}

func isService() bool { return !service.Interactive() }

func runService() {
	s, err := newService()
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Run(); err != nil {
		log.Fatal(err)
	}
}

func serviceControl(action string) error {
	s, err := newService()
	if err != nil {
		return err
	}
	return service.Control(s, action)
}

// installWhenGone installs the service, waiting out a previous copy that is still being removed.
// On Windows, uninstall only marks a service for deletion; it lingers until its process exits,
// and installing over it fails with "already exists". The old copy then disappears, leaving no
// service at all, which is how a reinstall used to end with Rouse not running.
func installWhenGone() error {
	deadline := time.Now().Add(30 * time.Second)
	for {
		err := serviceControl("install")
		if err == nil || !strings.Contains(err.Error(), "already exists") || time.Now().After(deadline) {
			return err
		}
		time.Sleep(time.Second)
	}
}

func serviceStatus() (string, error) {
	s, err := newService()
	if err != nil {
		return "unknown", err
	}
	st, err := s.Status()
	if err != nil {
		if errors.Is(err, service.ErrNotInstalled) {
			return "not installed", nil
		}
		return "unknown", err
	}
	switch st {
	case service.StatusRunning:
		return "running", nil
	case service.StatusStopped:
		return "stopped", nil
	}
	return "unknown", nil
}

func cmdService(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: rouse service install|uninstall|start|stop|restart|status [--peer|--hub]")
	}
	switch args[0] {
	case "status":
		st, err := serviceStatus()
		fmt.Println("Service:", st)
		return err
	case "install":
		if !isAdmin() {
			return errors.New("Run this as administrator (Windows) or with sudo (Linux/macOS).")
		}
		cfg, err := config.LoadAgent(config.DataDir())
		if err != nil {
			return err
		}
		for _, a := range args[1:] {
			switch a {
			case "--hub":
				cfg.Mode = "hub"
			case "--peer":
				cfg.Mode = "peer"
			}
		}
		if cfg.Mode == "" {
			cfg.Mode = "peer" // no Hub: sign in with Tailscale
		}
		if cfg.TermUser == "" {
			cfg.TermUser = installingUser()
		}
		if err := cfg.Save(); err != nil {
			return err
		}
		_ = serviceControl("stop")
		_ = serviceControl("uninstall")
		if err := installWhenGone(); err != nil {
			return err
		}
		if err := installHelperAutostart(); err != nil {
			fmt.Println("! Couldn't set up the tray helper:", err)
		}
		if err := serviceControl("start"); err != nil {
			return err
		}
		startHelperNow()
		fmt.Println("✓ Rouse is installed as a service and starts with the computer.")
		return nil
	case "uninstall":
		if !isAdmin() {
			return errors.New("Run this as administrator (Windows) or with sudo (Linux/macOS).")
		}
		_ = serviceControl("stop")
		removeHelperAutostart()
		if err := serviceControl("uninstall"); err != nil {
			return err
		}
		fmt.Println("✓ Rouse service removed. Your settings are kept in", config.DataDir())
		return nil
	default:
		return serviceControl(args[0])
	}
}
