package hub

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
)

type ctxKey struct{}

// reqCtx is the signed-in caller.
type reqCtx struct {
	User    *store.User
	Session *store.Session
	Rights  map[string]int // group id â†’ rights
	IP      string
}

func ctxOf(r *http.Request) *reqCtx {
	c, _ := r.Context().Value(ctxKey{}).(*reqCtx)
	return c
}

func (c *reqCtx) isAdmin() bool {
	return c != nil && (c.User.Role == store.RoleOwner || c.User.Role == store.RoleAdmin)
}

func (c *reqCtx) isOwner() bool { return c != nil && c.User.Role == store.RoleOwner }

// can reports whether the caller has right on device d.
func (c *reqCtx) can(d *store.Device, right int) bool {
	if c == nil || d == nil {
		return false
	}
	return c.Rights[d.GroupID]&right == right
}

func bearer(r *http.Request) string {
	a := r.Header.Get("Authorization")
	if strings.HasPrefix(a, "Bearer ") {
		return strings.TrimSpace(a[7:])
	}
	return ""
}

// authenticate resolves a bearer token into a caller.
func (h *Hub) authenticate(tok, ip string) (*reqCtx, error) {
	if tok == "" || len(tok) > 200 {
		return nil, errAuth
	}
	se, err := h.st.SessionByTokenHash(secure.HashToken(tok))
	if err != nil {
		return nil, errAuth
	}
	u, err := h.st.UserByID(se.UserID)
	if err != nil || u.Disabled {
		return nil, errAuth
	}
	// Sliding expiry, but never past an absolute cap from sign-in.
	maxAge := maxSessionAge
	if d := time.Duration(h.settings().SessionDays) * 24 * time.Hour; d > maxAge {
		maxAge = d
	}
	hardEnd := time.UnixMilli(se.CreatedAt).Add(maxAge)
	if time.Now().After(hardEnd) {
		_ = h.st.DeleteSession(se.ID)
		return nil, errAuth
	}
	if time.Since(time.UnixMilli(se.LastSeen)) > time.Minute || se.IP != ip {
		exp := time.Now().Add(time.Duration(h.settings().SessionDays) * 24 * time.Hour)
		if exp.After(hardEnd) {
			exp = hardEnd
		}
		h.st.TouchSession(se.ID, ip, exp.UnixMilli())
	}
	return &reqCtx{User: u, Session: se, Rights: h.st.RightsFor(u), IP: ip}, nil
}

// requireAuth wraps API handlers that need a signed-in user.
func (h *Hub) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := bearer(r)
		if tok == "" && queryTokenAllowed(r) {
			tok = r.URL.Query().Get("access_token") // downloads opened as plain links
		}
		c, err := h.authenticate(tok, clientIP(r))
		if err != nil {
			writeErr(w, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, c)))
	}
}

// maxSessionAge caps how long one sign-in lasts, however often it is used.
const maxSessionAge = 90 * 24 * time.Hour

// queryTokenAllowed: a token in the URL is only accepted where the browser
// can't send a header (file relay, <img> QR codes). Elsewhere it would leak
// into logs and history for no reason.
func queryTokenAllowed(r *http.Request) bool {
	p := r.URL.Path
	return strings.HasPrefix(p, "/api/tunnel/") || (r.Method == http.MethodGet && p == "/api/qr")
}

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{2,32}$`)

// tsLoginRe matches Tailscale login names such as alex@gmail.com or alex@github.
var tsLoginRe = regexp.MustCompile(`^[a-z0-9._%+-]{1,64}@[a-z0-9.-]{1,190}$`)

func validPassword(p string) *apiErr {
	if len(p) < 8 {
		return errf(400, "weak_password", "Use at least 8 characters for the password.", "A short sentence is easy to remember and hard to guess.")
	}
	if len(p) > 256 {
		return errf(400, "weak_password", "That password is too long.", "")
	}
	return nil
}

// newSession signs a browser in and returns its token.
func (h *Hub) newSession(u *store.User, name string, r *http.Request) (string, *store.Session, error) {
	tok := secure.RandomToken(32)
	if name = strings.TrimSpace(name); name == "" {
		name = guessBrowser(r.UserAgent())
	}
	if len(name) > 60 {
		name = name[:60]
	}
	se := &store.Session{ID: secure.RandomID(), UserID: u.ID, Name: name, UserAgent: trunc(r.UserAgent(), 300), IP: clientIP(r),
		ExpiresAt: time.Now().Add(time.Duration(h.settings().SessionDays) * 24 * time.Hour).UnixMilli()}
	if err := h.st.CreateSession(se, secure.HashToken(tok)); err != nil {
		return "", nil, err
	}
	h.st.TouchLogin(u.ID)
	return tok, se, nil
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func guessBrowser(ua string) string {
	dev := "Browser"
	switch {
	case strings.Contains(ua, "iPhone"):
		dev = "iPhone"
	case strings.Contains(ua, "iPad"):
		dev = "iPad"
	case strings.Contains(ua, "Android"):
		dev = "Android"
	case strings.Contains(ua, "Windows"):
		dev = "Windows PC"
	case strings.Contains(ua, "Macintosh"):
		dev = "Mac"
	case strings.Contains(ua, "Linux"):
		dev = "Linux PC"
	}
	br := ""
	switch {
	case strings.Contains(ua, "Edg/"):
		br = "Edge"
	case strings.Contains(ua, "Firefox/"):
		br = "Firefox"
	case strings.Contains(ua, "Chrome/"):
		br = "Chrome"
	case strings.Contains(ua, "Safari/"):
		br = "Safari"
	}
	if br != "" {
		return br + " on " + dev
	}
	return dev
}

type authResp struct {
	Token   string         `json:"token"`
	User    *store.User    `json:"user"`
	Session *store.Session `json:"session"`
}

// POST /api/setup {code, username, password, browserName} — first owner.
func (h *Hub) apiSetup(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !h.codeLimit.Allow(ip) {
		writeErr(w, errTooMany)
		return
	}
	var in struct {
		Code, Username, Password, BrowserName string
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	h.mu.Lock()
	setup := h.setup
	h.mu.Unlock()
	if setup == nil {
		writeErr(w, errf(409, "already_setup", "This Hub already has an owner.", "Sign in instead."))
		return
	}
	if !secure.Equal(secure.NormalizeCode(in.Code), secure.NormalizeCode(setup.Code)) {
		writeErr(w, errf(403, "bad_code", "That setup code isn't right.", "Use the code shown on the Hub's screen, or run `rouse setup-code` on it."))
		return
	}
	if !usernameRe.MatchString(in.Username) {
		writeErr(w, errf(400, "bad_username", "Usernames use 2–32 letters, numbers, dots, dashes or underscores.", ""))
		return
	}
	if e := validPassword(in.Password); e != nil {
		writeErr(w, e)
		return
	}
	u := &store.User{ID: secure.RandomID(), Username: in.Username, Display: in.Username, PWHash: secure.HashPassword(in.Password), Role: store.RoleOwner}
	h.mu.Lock()
	if h.setup == nil { // raced
		h.mu.Unlock()
		writeErr(w, errf(409, "already_setup", "This Hub already has an owner.", "Sign in instead."))
		return
	}
	if err := h.st.CreateUser(u); err != nil {
		h.mu.Unlock()
		writeErr(w, err)
		return
	}
	h.setup = nil
	h.mu.Unlock()
	_ = os.Remove(filepath.Join(h.opt.DataDir, "setup-code"))
	tok, se, err := h.newSession(u, in.BrowserName, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	h.st.AddActivity(&store.Activity{UserID: u.ID, UserName: u.Username, SessionName: se.Name, IP: ip, Action: "hub.setup", Detail: "Owner account created"})
	writeJSON(w, 200, authResp{Token: tok, User: u, Session: se})
}

// POST /api/login {username, password, browserName}
func (h *Hub) apiLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !h.loginLimit.Allow(ip) {
		writeErr(w, errTooMany)
		return
	}
	var in struct {
		Username, Password, BrowserName string
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	// Also limit per account, so guessing from many IPs (e.g. a whole
	// LAN or tailnet) can't hammer one password.
	acct := "user:" + strings.ToLower(strings.TrimSpace(in.Username))
	if !h.loginLimit.Allow(acct) {
		writeErr(w, errTooMany)
		return
	}
	u, err := h.st.UserByName(strings.TrimSpace(in.Username))
	if err != nil {
		secure.DummyPasswordCheck()
		writeErr(w, errf(401, "bad_login", "That username or password isn't right.", "Check for typos. Passwords are case-sensitive."))
		return
	}
	if !secure.CheckPassword(u.PWHash, in.Password) {
		h.st.AddActivity(&store.Activity{UserID: u.ID, UserName: u.Username, IP: ip, Action: "auth.login", Result: "failed", Detail: "Wrong password"})
		writeErr(w, errf(401, "bad_login", "That username or password isn't right.", "Check for typos. Passwords are case-sensitive."))
		return
	}
	if u.Disabled {
		writeErr(w, errf(403, "disabled", "This account is turned off.", "Ask the owner of this Hub to turn it back on."))
		return
	}
	h.loginLimit.Reset(ip)
	h.loginLimit.Reset(acct)
	tok, se, err := h.newSession(u, in.BrowserName, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	h.st.AddActivity(&store.Activity{UserID: u.ID, UserName: u.Username, SessionName: se.Name, IP: ip, Action: "auth.login"})
	writeJSON(w, 200, authResp{Token: tok, User: u, Session: se})
}

// POST /api/local-login — the Hub's own app (Android WebView) signs in as
// the owner using a secret only that app can read.
func (h *Hub) apiLocalLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if h.opt.LocalAuth == "" || (ip != "127.0.0.1" && ip != "::1") || !secure.Equal(r.Header.Get("X-Rouse-Local"), h.opt.LocalAuth) {
		writeErr(w, errForbidden)
		return
	}
	us, _ := h.st.ListUsers()
	for _, u := range us {
		if u.Role == store.RoleOwner && !u.Disabled {
			tok, se, err := h.newSession(u, "This phone (Hub app)", r)
			if err != nil {
				writeErr(w, err)
				return
			}
			writeJSON(w, 200, authResp{Token: tok, User: u, Session: se})
			return
		}
	}
	writeErr(w, errf(409, "no_owner", "Create the owner account first.", ""))
}

func (h *Hub) apiLogout(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	_ = h.st.DeleteSession(c.Session.ID)
	h.revokeSession(c.Session.ID)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// revokeSession drops live connections and remote sessions of a sign-in.
func (h *Hub) revokeSession(sid string) {
	h.broadcastTo(func(l *liveConn) bool { return l.sessionID == sid }, "signed_out", nil)
	h.mu.RLock()
	agents := make([]*agentConn, 0, len(h.agents))
	for _, a := range h.agents {
		agents = append(agents, a)
	}
	h.mu.RUnlock()
	for _, a := range agents {
		a.send("revoke", "", map[string]any{"sid": sid})
	}
	h.closeLives(func(l *liveConn) bool { return l.sessionID == sid })
}

// GET /api/invite/{code} ðŸ”“ â†’ who is being invited
func (h *Hub) apiInviteInfo(w http.ResponseWriter, r *http.Request) {
	if !h.codeLimit.Allow(clientIP(r)) {
		writeErr(w, errTooMany)
		return
	}
	inv := h.lookupInvite(r.PathValue("code"))
	if inv == nil {
		writeErr(w, errf(404, "bad_invite", "This invite link has expired or was already used.", "Ask for a new invite link."))
		return
	}
	u, err := h.st.UserByID(inv.UserID)
	if err != nil {
		writeErr(w, errNotFound)
		return
	}
	writeJSON(w, 200, map[string]any{"username": u.Username, "display": u.Display, "hub": h.settings().Name})
}

func (h *Hub) lookupInvite(code string) *oneTime {
	h.mu.RLock()
	defer h.mu.RUnlock()
	inv := h.invites[secure.HashToken(secure.NormalizeCode(code))]
	if inv == nil || time.Now().After(inv.Expires) {
		return nil
	}
	return inv
}

// POST /api/invite/accept ðŸ”“ {code, password, browserName}
func (h *Hub) apiInviteAccept(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !h.codeLimit.Allow(ip) {
		writeErr(w, errTooMany)
		return
	}
	var in struct{ Code, Password, BrowserName string }
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	inv := h.lookupInvite(in.Code)
	if inv == nil {
		writeErr(w, errf(404, "bad_invite", "This invite link has expired or was already used.", "Ask for a new invite link."))
		return
	}
	if e := validPassword(in.Password); e != nil {
		writeErr(w, e)
		return
	}
	u, err := h.st.UserByID(inv.UserID)
	if err != nil {
		writeErr(w, errNotFound)
		return
	}
	u.PWHash = secure.HashPassword(in.Password)
	u.Disabled = false
	if err := h.st.UpdateUser(u); err != nil {
		writeErr(w, err)
		return
	}
	h.mu.Lock()
	delete(h.invites, secure.HashToken(secure.NormalizeCode(in.Code)))
	h.mu.Unlock()
	// A new password (invite = password reset) signs out every old sign-in.
	for _, sid := range h.st.DeleteUserSessions(u.ID) {
		h.revokeSession(sid)
	}
	tok, se, err := h.newSession(u, in.BrowserName, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	h.st.AddActivity(&store.Activity{UserID: u.ID, UserName: u.Username, SessionName: se.Name, IP: ip, Action: "auth.invite_accepted"})
	writeJSON(w, 200, authResp{Token: tok, User: u, Session: se})
}

// audit records an action by the caller.
func (h *Hub) audit(r *http.Request, deviceID, action, detail string) {
	h.auditResult(r, deviceID, action, detail, "ok")
}

func (h *Hub) auditResult(r *http.Request, deviceID, action, detail, result string) {
	c := ctxOf(r)
	a := &store.Activity{DeviceID: deviceID, Action: action, Detail: detail, Result: result, IP: clientIP(r)}
	if c != nil {
		a.UserID, a.UserName, a.SessionName = c.User.ID, c.User.Username, c.Session.Name
	}
	if deviceID != "" {
		h.mu.RLock()
		if d := h.devices[deviceID]; d != nil {
			a.DeviceName = d.Name
		}
		h.mu.RUnlock()
	}
	h.st.AddActivity(a)
	h.broadcastActivity(a)
}
