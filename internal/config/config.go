// Package config knows where Rouse keeps its files and holds the agent's
// local configuration (agent.json).
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/yozway/rouse/internal/proto"
)

// DataDir returns the data directory. ROUSE_DATA overrides it.
func DataDir() string {
	if d := os.Getenv("ROUSE_DATA"); d != "" {
		return d
	}
	switch runtime.GOOS {
	case "windows":
		pd := os.Getenv("ProgramData")
		if pd == "" {
			pd = `C:\ProgramData`
		}
		return filepath.Join(pd, "Rouse")
	case "darwin":
		if os.Geteuid() == 0 {
			return "/Library/Application Support/Rouse"
		}
		h, _ := os.UserHomeDir()
		return filepath.Join(h, "Library", "Application Support", "Rouse")
	default:
		if os.Geteuid() == 0 {
			return "/var/lib/rouse"
		}
		h, _ := os.UserHomeDir()
		return filepath.Join(h, ".local", "share", "rouse")
	}
}

// Agent is agent.json.
type Agent struct {
	DeviceID  string        `json:"deviceId,omitempty"`
	HubURL    string        `json:"hubUrl,omitempty"`
	HubPubKey string        `json:"hubPubKey,omitempty"`
	Name      string        `json:"name,omitempty"`
	Mode      string        `json:"mode,omitempty"` // "hub" or "agent"
	Privacy   proto.Privacy `json:"privacy"`
	// AutoUpdate installs new releases at night when nobody is connected.
	AutoUpdate bool     `json:"autoUpdate,omitempty"`
	FileRoots  []string `json:"fileRoots,omitempty"`
	Bind       []string `json:"bind,omitempty"` // override listen addresses
	Port       int      `json:"port,omitempty"`
	TermUser   string   `json:"termUser,omitempty"` // Linux/macOS: run terminals as this user
	HubURLs    []string `json:"hubUrls,omitempty"`  // alternates (MagicDNS, Tailscale IP, LAN IP)

	path string
	mu   sync.Mutex
}

// LoadAgent reads agent.json from dir, returning defaults if absent.
func LoadAgent(dir string) (*Agent, error) {
	a := &Agent{path: filepath.Join(dir, "agent.json")}
	a.Privacy = DefaultPrivacy()
	b, err := os.ReadFile(a.path)
	if err == nil {
		if err := json.Unmarshal(b, a); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if a.Port == 0 {
		a.Port = proto.DefaultPort
	}
	return a, nil
}

// DefaultPrivacy: control allowed; ask first on macOS and Android (spec 5.1).
func DefaultPrivacy() proto.Privacy {
	ask := runtime.GOOS == "darwin" || runtime.GOOS == "android"
	return proto.Privacy{AllowControl: true, AskConsent: ask}
}

// Save writes agent.json with mode 0600.
func (a *Agent) Save() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.path), 0o700); err != nil {
		return err
	}
	tmp := a.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.path)
}

// Path is the file location.
func (a *Agent) Path() string { return a.path }

// Enrolled reports whether the agent has joined a Hub.
func (a *Agent) Enrolled() bool { return a.DeviceID != "" && a.HubPubKey != "" }
