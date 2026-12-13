package agent

import (
	"bufio"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/desktop"
)

// Repo is the GitHub repository releases come from.
var Repo = "Yozway/Rouse"

// ReleasePubKey (base64 ed25519) verifies SHA256SUMS.txt.sig. Set at build
// time with -ldflags "-X github.com/yozway/rouse/internal/agent.ReleasePubKey=...".
var ReleasePubKey = ""

// UninstallHook removes the service (set by cmd/rouse).
var UninstallHook func()

// RestartHook restarts the service after an update (set by cmd/rouse).
var RestartHook func()

func uninstallSelf() {
	if UninstallHook != nil {
		UninstallHook()
	}
}

func desktopH264() bool { return desktop.H264Available() }

// Release describes the latest GitHub release.
type Release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// LatestRelease asks GitHub for the newest release.
func LatestRelease() (*Release, error) {
	cl := &http.Client{Timeout: 20 * time.Second}
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+Repo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "rouse-updater")
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub answered %d", resp.StatusCode)
	}
	var r Release
	return &r, json.NewDecoder(resp.Body).Decode(&r)
}

// assetName is the raw binary published for this platform.
func assetName() string {
	n := "rouse-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOARCH == "arm" {
		n += "v7"
	}
	if runtime.GOOS == "windows" {
		n += ".exe"
	}
	return n
}

func download(url string, max int64) ([]byte, error) {
	cl := &http.Client{Timeout: 5 * time.Minute}
	resp, err := cl.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("download failed (%d)", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, max))
}

// SelfUpdate downloads, verifies and swaps the binary, then restarts.
func SelfUpdate(current string) error {
	if runtime.GOOS == "android" {
		return errors.New("Android updates install from the APK")
	}
	rel, err := LatestRelease()
	if err != nil {
		return err
	}
	if rel.Tag == current || "v"+current == rel.Tag {
		return nil
	}
	urls := map[string]string{}
	for _, a := range rel.Assets {
		urls[a.Name] = a.URL
	}
	name := assetName()
	if urls[name] == "" || urls["SHA256SUMS.txt"] == "" {
		return errors.New("this release has no binary for this device")
	}
	sums, err := download(urls["SHA256SUMS.txt"], 1<<20)
	if err != nil {
		return err
	}
	if ReleasePubKey != "" {
		sig, err := download(urls["SHA256SUMS.txt.sig"], 4096)
		if err != nil {
			return errors.New("release signature missing")
		}
		pub, _ := base64.StdEncoding.DecodeString(ReleasePubKey)
		s, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
		if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, sums, s) {
			return errors.New("release signature is invalid; update refused")
		}
	}
	want := ""
	sc := bufio.NewScanner(strings.NewReader(string(sums)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = f[0]
		}
	}
	if want == "" {
		return errors.New("checksum missing for this platform")
	}
	bin, err := download(urls[name], 200<<20)
	if err != nil {
		return err
	}
	h := sha256.Sum256(bin)
	if hex.EncodeToString(h[:]) != want {
		return errors.New("checksum mismatch; update refused")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return err
	}
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(tmp, exe); err != nil {
		_ = os.Rename(old, exe)
		return err
	}
	if RestartHook != nil {
		go RestartHook()
	}
	return nil
}
