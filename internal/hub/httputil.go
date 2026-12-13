package hub

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/yozway/rouse/internal/proto"
)

// apiErr is a friendly error: Message and Hint are shown to people verbatim.
type apiErr struct {
	Status int
	E      proto.Error
}

func (e *apiErr) Error() string { return e.E.Message }

func errf(status int, code, msg, hint string) *apiErr {
	return &apiErr{Status: status, E: proto.Error{Code: code, Message: msg, Hint: hint}}
}

var (
	errAuth      = errf(401, "auth", "Please sign in again.", "Your session ended or was signed out from another browser.")
	errForbidden = errf(403, "forbidden", "You don't have permission to do that.", "Ask the owner of this Hub to give you access.")
	errNotFound  = errf(404, "not_found", "That doesn't exist anymore.", "It may have been removed. Go back and refresh.")
	errOffline   = errf(409, "offline", "This device is offline.", "Wake it first, or check that Rouse is running on it.")
	errTooMany   = errf(429, "rate_limited", "Too many attempts.", "Wait 10 minutes, then try again.")
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	var ae *apiErr
	if !errors.As(err, &ae) {
		ae = errf(400, "error", err.Error(), "")
	}
	writeJSON(w, ae.Status, map[string]proto.Error{"error": ae.E})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(v); err != nil && err != io.EOF {
		return errf(400, "bad_request", "The request wasn't understood.", "")
	}
	return nil
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// securityHeaders applies the CSP and friends to every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("X-Frame-Options", "DENY")
		if !strings.HasPrefix(r.URL.Path, "/api/agent/") {
			// Agents are reached directly from the dashboard over http on other
			// hosts, so connect-src must allow http/ws on any host.
			hd.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self' http: https: ws: wss:; worker-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
			hd.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		}
		next.ServeHTTP(w, r)
	})
}
