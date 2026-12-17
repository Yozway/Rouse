package hub

import (
	"net/http"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
)

// GET /api/me
func (h *Hub) apiMe(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	writeJSON(w, 200, map[string]any{"user": c.User, "session": c.Session, "rights": c.Rights})
}

// PATCH /api/me {display, currentPassword, newPassword, pin}
func (h *Hub) apiPatchMe(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	var in struct {
		Display         *string `json:"display"`
		CurrentPassword string  `json:"currentPassword"`
		NewPassword     string  `json:"newPassword"`
		PIN             *string `json:"pin"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	u := c.User
	if in.Display != nil {
		u.Display = strings.TrimSpace(*in.Display)
	}
	if in.NewPassword != "" || in.PIN != nil {
		if !secure.CheckPassword(u.PWHash, in.CurrentPassword) {
			writeErr(w, errf(403, "bad_password", "Your current password isn't right.", ""))
			return
		}
	}
	if in.NewPassword != "" {
		if e := validPassword(in.NewPassword); e != nil {
			writeErr(w, e)
			return
		}
		u.PWHash = secure.HashPassword(in.NewPassword)
	}
	if in.PIN != nil {
		p := strings.TrimSpace(*in.PIN)
		if p == "" {
			u.PINHash = ""
		} else {
			if len(p) < 4 || len(p) > 12 {
				writeErr(w, errf(400, "bad_pin", "Use a PIN of 4 to 12 digits.", ""))
				return
			}
			u.PINHash = secure.HashPassword(p)
		}
	}
	if err := h.st.UpdateUser(u); err != nil {
		writeErr(w, err)
		return
	}
	if in.NewPassword != "" {
		// Sign out everywhere else.
		ss, _ := h.st.ListSessions(u.ID)
		for _, s := range ss {
			if s.ID != c.Session.ID {
				_ = h.st.DeleteSession(s.ID)
				h.revokeSession(s.ID)
			}
		}
		h.audit(r, "", "auth.password_changed", "")
	}
	u.HasPIN = u.PINHash != ""
	writeJSON(w, 200, u)
}

// GET /api/users
func (h *Hub) apiUsers(w http.ResponseWriter, r *http.Request) {
	if !ctxOf(r).isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	us, err := h.st.ListUsers()
	if err != nil {
		writeErr(w, err)
		return
	}
	if us == nil {
		us = []*store.User{}
	}
	writeJSON(w, 200, us)
}

// POST /api/users {username, display, role, groups: {groupId: rights}} → user + invite link
func (h *Hub) apiCreateUser(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	if !c.isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	var in struct {
		Username string         `json:"username"`
		Display  string         `json:"display"`
		Role     string         `json:"role"`
		Groups   map[string]int `json:"groups"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if h.opt.PeerMode {
		// No Hub: people are Tailscale accounts and sign in with Tailscale.
		in.Username = strings.ToLower(strings.TrimSpace(in.Username))
		if !tsLoginRe.MatchString(in.Username) {
			writeErr(w, errf(400, "bad_username", "Type their Tailscale login, for example alex@gmail.com or alex@github.", ""))
			return
		}
	} else if !usernameRe.MatchString(in.Username) {
		writeErr(w, errf(400, "bad_username", "Usernames use 2–32 letters, numbers, dots, dashes or underscores.", ""))
		return
	}
	if !store.ValidRole(in.Role) || in.Role == store.RoleOwner {
		writeErr(w, errf(400, "bad_role", "Pick a role: Admin, Operator or Viewer.", ""))
		return
	}
	if in.Role == store.RoleAdmin && !c.isOwner() {
		writeErr(w, errf(403, "forbidden", "Only the owner can add admins.", ""))
		return
	}
	if _, err := h.st.UserByName(in.Username); err == nil {
		writeErr(w, errf(409, "exists", "Someone already uses that username.", ""))
		return
	}
	if in.Display == "" {
		in.Display = in.Username
	}
	// No usable password until the invite is accepted.
	pw := "invite-pending"
	if h.opt.PeerMode {
		pw = "tailscale" // never matches a bcrypt hash: password sign-in stays impossible
		if in.Display == in.Username {
			in.Display = strings.SplitN(in.Username, "@", 2)[0]
		}
	}
	u := &store.User{ID: secure.RandomID(), Username: in.Username, Display: in.Display, Role: in.Role, PWHash: pw}
	if err := h.st.CreateUser(u); err != nil {
		writeErr(w, err)
		return
	}
	for g, rights := range in.Groups {
		if _, err := h.st.GroupByID(g); err == nil {
			_ = h.st.SetGroupMember(g, u.ID, rights&store.RAll)
		}
	}
	h.audit(r, "", "user.create", u.Username+" ("+u.Role+")")
	if h.opt.PeerMode {
		writeJSON(w, 200, map[string]any{"user": u})
		return
	}
	code := h.newInvite(u.ID, c.User.Username)
	writeJSON(w, 200, map[string]any{"user": u, "invite": code, "expiresAt": time.Now().Add(7 * 24 * time.Hour).UnixMilli()})
}

func (h *Hub) newInvite(userID, by string) string {
	code := secure.NewCode()
	h.mu.Lock()
	for k, v := range h.invites {
		if v.UserID == userID || time.Now().After(v.Expires) {
			delete(h.invites, k)
		}
	}
	h.invites[secure.HashToken(secure.NormalizeCode(code))] = &oneTime{Code: code, UserID: userID, By: by, Expires: time.Now().Add(7 * 24 * time.Hour)}
	h.mu.Unlock()
	return code
}

// POST /api/users/{id}/invite → new invite link (also resets the password)
func (h *Hub) apiReinvite(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	if h.opt.PeerMode {
		writeErr(w, errf(400, "no_passwords", "People sign in with Tailscale here, so there are no password links.", ""))
		return
	}
	u, err := h.st.UserByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, errNotFound)
		return
	}
	if !c.isAdmin() || (u.Role == store.RoleOwner && !c.isOwner()) || (u.Role == store.RoleAdmin && !c.isOwner()) {
		writeErr(w, errForbidden)
		return
	}
	code := h.newInvite(u.ID, c.User.Username)
	h.audit(r, "", "user.invite", u.Username)
	writeJSON(w, 200, map[string]any{"invite": code, "expiresAt": time.Now().Add(7 * 24 * time.Hour).UnixMilli()})
}

// PATCH /api/users/{id} {display, role, disabled, groups}
func (h *Hub) apiPatchUser(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	u, err := h.st.UserByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, errNotFound)
		return
	}
	if !c.isAdmin() || (u.Role == store.RoleOwner && !c.isOwner()) || (u.Role == store.RoleAdmin && !c.isOwner() && u.ID != c.User.ID) {
		writeErr(w, errForbidden)
		return
	}
	var in struct {
		Display  *string        `json:"display"`
		Role     *string        `json:"role"`
		Disabled *bool          `json:"disabled"`
		Groups   map[string]int `json:"groups"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.Display != nil {
		u.Display = strings.TrimSpace(*in.Display)
	}
	if in.Role != nil && *in.Role != u.Role {
		if !store.ValidRole(*in.Role) || u.Role == store.RoleOwner || *in.Role == store.RoleOwner || (*in.Role == store.RoleAdmin && !c.isOwner()) {
			writeErr(w, errf(400, "bad_role", "That role change isn't allowed.", "Only the owner can make admins; the owner can't be changed."))
			return
		}
		u.Role = *in.Role
	}
	if in.Disabled != nil {
		if u.Role == store.RoleOwner {
			writeErr(w, errf(400, "owner", "The owner account can't be turned off.", ""))
			return
		}
		u.Disabled = *in.Disabled
	}
	if err := h.st.UpdateUser(u); err != nil {
		writeErr(w, err)
		return
	}
	for g, rights := range in.Groups {
		if _, err := h.st.GroupByID(g); err == nil {
			_ = h.st.SetGroupMember(g, u.ID, rights&store.RAll)
		}
	}
	if u.Disabled {
		for _, sid := range h.st.DeleteUserSessions(u.ID) {
			h.revokeSession(sid)
		}
	} else {
		h.refreshUserLives(u.ID)
	}
	h.audit(r, "", "user.change", u.Username)
	writeJSON(w, 200, u)
}

// DELETE /api/users/{id}
func (h *Hub) apiDeleteUser(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	u, err := h.st.UserByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, errNotFound)
		return
	}
	if !c.isAdmin() || u.Role == store.RoleOwner || (u.Role == store.RoleAdmin && !c.isOwner()) || u.ID == c.User.ID {
		writeErr(w, errForbidden)
		return
	}
	for _, sid := range h.st.DeleteUserSessions(u.ID) {
		h.revokeSession(sid)
	}
	if err := h.st.DeleteUser(u.ID); err != nil {
		writeErr(w, err)
		return
	}
	h.audit(r, "", "user.delete", u.Username)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- sign-ins (browsers) ----

// GET /api/sessions?all=1
func (h *Hub) apiSessions(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	uid := c.User.ID
	if r.URL.Query().Get("all") == "1" && c.isAdmin() {
		uid = ""
	}
	ss, err := h.st.ListSessions(uid)
	if err != nil {
		writeErr(w, err)
		return
	}
	if ss == nil {
		ss = []*store.Session{}
	}
	writeJSON(w, 200, map[string]any{"sessions": ss, "current": c.Session.ID})
}

// DELETE /api/sessions/{id}
func (h *Hub) apiRevokeSession(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	id := r.PathValue("id")
	ss, _ := h.st.ListSessions("")
	var target *store.Session
	for _, s := range ss {
		if s.ID == id {
			target = s
		}
	}
	if target == nil {
		writeErr(w, errNotFound)
		return
	}
	if target.UserID != c.User.ID && !c.isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	_ = h.st.DeleteSession(id)
	h.revokeSession(id)
	h.audit(r, "", "auth.revoke", target.Name+" ("+target.UserName+")")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// PATCH /api/sessions/{id} {name}
func (h *Hub) apiRenameSession(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	var in struct{ Name string }
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	ss, _ := h.st.ListSessions(c.User.ID)
	for _, s := range ss {
		if s.ID == r.PathValue("id") {
			_ = h.st.RenameSession(s.ID, trunc(strings.TrimSpace(in.Name), 60))
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
	}
	writeErr(w, errNotFound)
}

// ---- groups ----

func (h *Hub) apiGroups(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	gs, err := h.st.ListGroups()
	if err != nil {
		writeErr(w, err)
		return
	}
	out := []*store.Group{}
	for _, g := range gs {
		if c.Rights[g.ID] != 0 {
			if !c.isAdmin() {
				g.Members = nil
			}
			out = append(out, g)
		}
	}
	writeJSON(w, 200, out)
}

func (h *Hub) apiCreateGroup(w http.ResponseWriter, r *http.Request) {
	if !ctxOf(r).isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	var in store.Group
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeErr(w, errf(400, "name", "Give the group a name.", ""))
		return
	}
	in.ID = secure.RandomID()
	if err := h.st.CreateGroup(&in); err != nil {
		writeErr(w, err)
		return
	}
	h.audit(r, "", "group.create", in.Name)
	writeJSON(w, 200, in)
}

func (h *Hub) apiPatchGroup(w http.ResponseWriter, r *http.Request) {
	if !ctxOf(r).isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	g, err := h.st.GroupByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, errNotFound)
		return
	}
	var in struct {
		Name        *string        `json:"name"`
		Description *string        `json:"description"`
		Members     map[string]int `json:"members"` // userId → rights (0 removes)
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		g.Name = strings.TrimSpace(*in.Name)
	}
	if in.Description != nil {
		g.Description = *in.Description
	}
	if err := h.st.UpdateGroup(g); err != nil {
		writeErr(w, err)
		return
	}
	for uid, rights := range in.Members {
		if _, err := h.st.UserByID(uid); err == nil {
			_ = h.st.SetGroupMember(g.ID, uid, rights&store.RAll)
			h.refreshUserLives(uid)
		}
	}
	h.audit(r, "", "group.change", g.Name)
	g, _ = h.st.GroupByID(g.ID)
	writeJSON(w, 200, g)
}

func (h *Hub) apiDeleteGroup(w http.ResponseWriter, r *http.Request) {
	if !ctxOf(r).isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	id := r.PathValue("id")
	gs, _ := h.st.ListGroups()
	if len(gs) <= 1 {
		writeErr(w, errf(400, "last_group", "You need at least one group.", ""))
		return
	}
	h.mu.RLock()
	for _, d := range h.devices {
		if d.GroupID == id {
			h.mu.RUnlock()
			writeErr(w, errf(409, "not_empty", "Move or remove the devices in this group first.", ""))
			return
		}
	}
	h.mu.RUnlock()
	g, err := h.st.GroupByID(id)
	if err != nil {
		writeErr(w, errNotFound)
		return
	}
	_ = h.st.DeleteGroup(id)
	h.audit(r, "", "group.delete", g.Name)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
