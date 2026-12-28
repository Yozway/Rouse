package hub

// No-Hub mode, part 1: signing in with Tailscale.
//
// Every device runs Rouse. Instead of Rouse passwords, a request is trusted
// when the local Tailscale says it comes from a device signed in to the same
// Tailscale account as this one (the owner), or from an account the owner
// added in Settings → People.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
	"github.com/yozway/rouse/internal/tailnet"
)

// PeerMode reports whether this Rouse runs without a Hub.
func (h *Hub) PeerMode() bool { return h.opt.PeerMode }

// ownerLogin is the Tailscale account this device is signed in to.
func (h *Hub) ownerLogin() string {
	if h.opt.Tailnet == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(h.srvCtx, 5*time.Second)
	defer cancel()
	if st, err := h.opt.Tailnet.Status(ctx); err == nil && st.Self.Login != "" {
		login := strings.ToLower(st.Self.Login)
		h.mu.Lock()
		h.tsOwner = login
		h.mu.Unlock()
		return login
	}
	h.mu.RLock()
	last := h.tsOwner
	h.mu.RUnlock()
	if last != "" {
		return last
	}
	if _, ok := h.opt.Tailnet.(tailnet.TrustAll); ok {
		return tailnet.OwnerLogin
	}
	return ""
}

var errNotTailnet = errf(403, "not_tailnet", "Open Rouse through Tailscale.",
	"The device you're using must be signed in to Tailscale with your account.")

// whoIsCaller asks Tailscale who sent r.
func (h *Hub) whoIsCaller(r *http.Request) (*tailnet.Identity, error) {
	ip := net.ParseIP(clientIP(r))
	if ip == nil {
		return nil, errNotTailnet
	}
	if ip.IsLoopback() {
		// Tailscale Funnel exposes a port to the whole internet: never trust it.
		if r.Header.Get("Tailscale-Funnel-Request") != "" {
			return nil, errf(403, "funnel", "Rouse can't be used through Tailscale Funnel.", "Use the device's Tailscale address instead.")
		}
		// `tailscale serve` (HTTPS) tells us who is calling.
		if login := r.Header.Get("Tailscale-User-Login"); login != "" {
			return &tailnet.Identity{Login: login, Display: r.Header.Get("Tailscale-User-Name"), Node: "this device"}, nil
		}
		// Someone at this device (or its own app).
		owner := h.ownerLogin()
		if owner == "" {
			return nil, errf(503, "tailscale_off", "Tailscale isn't running on this device.", "Open Tailscale and sign in, then try again.")
		}
		return &tailnet.Identity{Login: owner, Node: "this device"}, nil
	}
	if h.opt.Tailnet == nil {
		return nil, errNotTailnet
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	id, err := h.opt.Tailnet.WhoIs(ctx, ip.String())
	if errors.Is(err, tailnet.ErrUnavailable) {
		return nil, errf(503, "tailscale_off", h.selfName()+" can't check who you are with Tailscale.",
			"Your sign-in is fine. On "+h.selfName()+", check that Tailscale is open and connected, then run `rouse doctor`.")
	}
	if err != nil || id == nil {
		return nil, errNotTailnet
	}
	if id.Tagged {
		return nil, errf(403, "tagged", "Tagged Tailscale devices can't use Rouse.", "Use a device signed in to your own Tailscale account.")
	}
	if id.NodeID != "" && h.nodeBlocked(id.NodeID) {
		return nil, errf(403, "blocked", "This device was disconnected from Rouse.", "Reconnect it from another device's dashboard.")
	}
	return id, nil
}

func (h *Hub) nodeBlocked(nodeID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, d := range h.devices {
		if d.Blocked && d.PeerNode == nodeID {
			return true
		}
	}
	return false
}

// userForIdentity maps a Tailscale account to a Rouse user, creating the
// owner the first time they show up.
func (h *Hub) userForIdentity(id *tailnet.Identity) (*store.User, error) {
	login := strings.ToLower(strings.TrimSpace(id.Login))
	if u, err := h.st.UserByName(login); err == nil {
		if u.Disabled {
			return nil, errf(403, "disabled", "This account is turned off.", "Ask the owner to turn it back on in Settings → People.")
		}
		return u, nil
	}
	owner := h.ownerLogin()
	if owner == "" || login != owner {
		return nil, errf(403, "not_allowed", id.Login+" isn't allowed to use this Rouse.",
			"The owner can add this Tailscale account in Settings → People.")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if u, err := h.st.UserByName(login); err == nil { // raced
		return u, nil
	}
	display := id.Display
	if display == "" {
		display = strings.SplitN(login, "@", 2)[0]
	}
	u := &store.User{ID: secure.RandomID(), Username: login, Display: display, Role: store.RoleOwner, PWHash: "tailscale"}
	if err := h.st.CreateUser(u); err != nil {
		return nil, err
	}
	h.st.AddActivity(&store.Activity{UserID: u.ID, UserName: u.Username, Action: "hub.setup", Detail: "Owner is the Tailscale account " + login})
	return u, nil
}

// POST /api/tailscale-login {browserName} → token, as /api/login.
func (h *Hub) apiTailscaleLogin(w http.ResponseWriter, r *http.Request) {
	if !h.opt.PeerMode {
		writeErr(w, errNotFound)
		return
	}
	if !h.loginLimit.Allow(clientIP(r)) {
		writeErr(w, errTooMany)
		return
	}
	var in struct {
		BrowserName string `json:"browserName"`
	}
	_ = readJSON(r, &in)
	id, err := h.whoIsCaller(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	u, err := h.userForIdentity(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	name := in.BrowserName
	if name == "" && id.Node != "" && id.Node != "this device" {
		name = guessBrowser(r.UserAgent()) + " on " + id.Node
	}
	tok, se, err := h.newSession(u, name, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, authResp{Token: tok, User: u, Session: se})
}

// hubOnly refuses password sign-in, setup codes and invites when there is no
// Hub: everyone signs in with their Tailscale account instead.
func (h *Hub) hubOnly(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.opt.PeerMode {
			writeErr(w, errf(410, "tailscale_signin", "This Rouse signs you in with Tailscale. No password needed.", "Open Rouse from a device signed in to your Tailscale account."))
			return
		}
		f(w, r)
	}
}
