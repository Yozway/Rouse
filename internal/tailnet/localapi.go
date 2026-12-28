package tailnet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// macAPIDir is where Tailscale's Mac app from tailscale.com leaves the port and
// password of its local API, readable by root and administrators. Tailscale's
// own command line tool uses the same files.
const macAPIDir = "/Library/Tailscale"

var apiHTTP = &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil}}

// callAPI asks the local API described in dir what `tailscale <args>` would print.
func callAPI(ctx context.Context, dir string, args []string) ([]byte, error) {
	port, err := os.Readlink(filepath.Join(dir, "ipnport"))
	if err != nil {
		return nil, ErrUnavailable
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return nil, ErrUnavailable
	}
	token, err := os.ReadFile(filepath.Join(dir, "sameuserproof-"+port))
	if err != nil {
		return nil, ErrUnavailable
	}
	path := ""
	switch args[0] {
	case "status":
		path = "status"
	case "whois":
		path = "whois?addr=" + url.QueryEscape(args[len(args)-1])
	default:
		return nil, fmt.Errorf("unknown question %q", args[0])
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+port+"/localapi/v0/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("", strings.TrimSpace(string(token)))
	res, err := apiHTTP.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	switch {
	case err != nil:
		return nil, ErrUnavailable
	case res.StatusCode == http.StatusNotFound:
		return nil, errors.New("unknown device")
	case res.StatusCode != 200: // e.g. Tailscale restarted with a new password
		return nil, ErrUnavailable
	}
	return b, nil
}
