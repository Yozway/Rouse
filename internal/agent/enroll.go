package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/config"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/term"
)

// EnrollRequest is POSTed to /api/enroll.
type EnrollRequest struct {
	Code     string      `json:"code"`
	PubKey   string      `json:"pubKey"`
	Hostname string      `json:"hostname"`
	Platform string      `json:"platform"`
	Version  string      `json:"version"`
	Hello    proto.Hello `json:"hello"`
}

// EnrollResponse is the Hub's answer.
type EnrollResponse struct {
	DeviceID  string   `json:"deviceId"`
	HubPubKey string   `json:"hubPubKey"`
	Name      string   `json:"name"`
	HubURLs   []string `json:"hubUrls"`
}

// Enroll joins this device to a Hub with a one-time code.
func Enroll(dataDir, hubURL, code, version string) (*config.Agent, error) {
	hubURL = strings.TrimRight(strings.TrimSpace(hubURL), "/")
	if !strings.HasPrefix(hubURL, "http://") && !strings.HasPrefix(hubURL, "https://") {
		hubURL = "http://" + hubURL
	}
	cfg, err := config.LoadAgent(dataDir)
	if err != nil {
		return nil, err
	}
	key, err := secure.LoadOrCreateKey(dataDir + string(os.PathSeparator) + "agent.key")
	if err != nil {
		return nil, err
	}
	hn, _ := os.Hostname()
	a := &Agent{Cfg: cfg, ui: NoUI{}}
	_ = a
	addr, macs := Addresses()
	req := EnrollRequest{
		Code: code, PubKey: secure.PubString(key.Pub), Hostname: hn, Platform: runtime.GOOS, Version: version,
		Hello: proto.Hello{Platform: runtime.GOOS, Arch: runtime.GOARCH, Hostname: hn, Addresses: addr, MACs: macs, Version: version,
			Capabilities: proto.Capabilities{Terminal: true, Files: true, Shells: term.Shells()}},
	}
	b, _ := json.Marshal(req)
	cl := &http.Client{Timeout: 20 * time.Second}
	resp, err := cl.Post(hubURL+"/api/enroll", "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("Can't reach the Hub at %s. Check that Tailscale is connected on both devices.", hubURL)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		var e struct {
			Error proto.Error `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if e.Error.Message != "" {
			return nil, errors.New(e.Error.Message)
		}
		return nil, fmt.Errorf("The Hub refused this device (HTTP %d).", resp.StatusCode)
	}
	var er EnrollResponse
	if err := json.NewDecoder(resp.Body).Decode(&er); err != nil {
		return nil, err
	}
	cfg.DeviceID, cfg.HubPubKey, cfg.HubURL, cfg.Name = er.DeviceID, er.HubPubKey, hubURL, er.Name
	cfg.HubURLs = er.HubURLs
	if cfg.Mode == "" {
		cfg.Mode = "agent"
	}
	return cfg, cfg.Save()
}
