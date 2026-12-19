package hub

import (
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/store"
)

// SetLocalAgent lets the Hub serve its own device's sessions in-process.
func (h *Hub) SetLocalAgent(a *agent.Agent) {
	h.mu.Lock()
	h.localAgent = a
	h.mu.Unlock()
}

// Handler returns the full HTTP handler (API, agent endpoints, dashboard).
func (h *Hub) Handler(agentMux func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()
	auth := h.requireAuth

	// Public.
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]bool{"ok": true}) })
	mux.HandleFunc("GET /api/info", h.apiInfo)
	mux.HandleFunc("POST /api/setup", h.hubOnly(h.apiSetup))
	mux.HandleFunc("POST /api/login", h.hubOnly(h.apiLogin))
	mux.HandleFunc("POST /api/local-login", h.apiLocalLogin)
	mux.HandleFunc("POST /api/tailscale-login", h.apiTailscaleLogin)
	mux.HandleFunc("GET /api/invite/{code}", h.hubOnly(h.apiInviteInfo))
	mux.HandleFunc("POST /api/invite/accept", h.hubOnly(h.apiInviteAccept))
	mux.HandleFunc("POST /api/enroll", h.apiEnroll)

	// Agents.
	mux.HandleFunc("GET /api/agent/ws", h.handleAgentWS)
	mux.HandleFunc("GET /api/agent/tunnel", h.handleAgentTunnel)

	// Signed in.
	mux.HandleFunc("GET /api/live", h.handleLive)
	mux.HandleFunc("POST /api/logout", auth(h.apiLogout))
	mux.HandleFunc("GET /api/me", auth(h.apiMe))
	mux.HandleFunc("PATCH /api/me", auth(h.apiPatchMe))
	mux.HandleFunc("GET /api/users", auth(h.apiUsers))
	mux.HandleFunc("POST /api/users", auth(h.apiCreateUser))
	mux.HandleFunc("PATCH /api/users/{id}", auth(h.apiPatchUser))
	mux.HandleFunc("DELETE /api/users/{id}", auth(h.apiDeleteUser))
	mux.HandleFunc("POST /api/users/{id}/invite", auth(h.apiReinvite))
	mux.HandleFunc("GET /api/sessions", auth(h.apiSessions))
	mux.HandleFunc("PATCH /api/sessions/{id}", auth(h.apiRenameSession))
	mux.HandleFunc("DELETE /api/sessions/{id}", auth(h.apiRevokeSession))
	mux.HandleFunc("GET /api/groups", auth(h.apiGroups))
	mux.HandleFunc("POST /api/groups", auth(h.apiCreateGroup))
	mux.HandleFunc("PATCH /api/groups/{id}", auth(h.apiPatchGroup))
	mux.HandleFunc("DELETE /api/groups/{id}", auth(h.apiDeleteGroup))

	mux.HandleFunc("GET /api/devices", auth(h.apiDevices))
	mux.HandleFunc("POST /api/devices/wake-only", auth(h.apiAddWakeOnly))
	mux.HandleFunc("GET /api/devices/{id}", auth(h.apiDevice))
	mux.HandleFunc("PATCH /api/devices/{id}", auth(h.apiPatchDevice))
	mux.HandleFunc("DELETE /api/devices/{id}", auth(h.apiDeleteDevice))
	mux.HandleFunc("POST /api/devices/{id}/block", auth(h.apiBlockDevice))
	mux.HandleFunc("GET /api/devices/{id}/metrics", auth(h.apiMetrics))
	mux.HandleFunc("GET /api/devices/{id}/timeline", auth(h.apiTimeline))
	mux.HandleFunc("POST /api/devices/{id}/wake", auth(h.apiWake))
	mux.HandleFunc("POST /api/devices/{id}/power", auth(h.apiPower))
	mux.HandleFunc("POST /api/devices/{id}/sessions", auth(h.apiSession))
	mux.HandleFunc("POST /api/devices/{id}/update", auth(h.apiUpdateDevice))
	mux.HandleFunc("POST /api/devices/{id}/autoupdate", auth(h.apiAutoUpdate))
	mux.HandleFunc("GET /api/devices/{id}/messages", auth(h.apiMessages))
	mux.HandleFunc("POST /api/devices/{id}/messages", auth(h.apiSendMessage))

	mux.HandleFunc("POST /api/enroll/new", auth(h.apiEnrollNew))
	mux.HandleFunc("POST /api/enroll/setup-file", auth(h.apiSetupFile))
	mux.HandleFunc("GET /api/qr", auth(h.apiQR))

	mux.HandleFunc("GET /api/alerts/rules", auth(h.apiRules))
	mux.HandleFunc("POST /api/alerts/rules", auth(h.apiSaveRule))
	mux.HandleFunc("PATCH /api/alerts/rules/{id}", auth(h.apiSaveRule))
	mux.HandleFunc("DELETE /api/alerts/rules/{id}", auth(h.apiDeleteRule))
	mux.HandleFunc("GET /api/alerts/channels", auth(h.apiChannels))
	mux.HandleFunc("POST /api/alerts/channels", auth(h.apiSaveChannel))
	mux.HandleFunc("PATCH /api/alerts/channels/{id}", auth(h.apiSaveChannel))
	mux.HandleFunc("DELETE /api/alerts/channels/{id}", auth(h.apiDeleteChannel))
	mux.HandleFunc("POST /api/alerts/channels/{id}/test", auth(h.apiTestChannel))
	mux.HandleFunc("POST /api/alerts/telegram/chats", auth(h.apiTelegramChats))
	mux.HandleFunc("GET /api/alerts/history", auth(h.apiAlertHistory))

	mux.HandleFunc("GET /api/scripts", auth(h.apiScripts))
	mux.HandleFunc("POST /api/scripts", auth(h.apiSaveScript))
	mux.HandleFunc("PATCH /api/scripts/{id}", auth(h.apiSaveScript))
	mux.HandleFunc("DELETE /api/scripts/{id}", auth(h.apiDeleteScript))
	mux.HandleFunc("POST /api/scripts/run", auth(h.apiRunScript))
	mux.HandleFunc("GET /api/scripts/runs", auth(h.apiRuns))
	mux.HandleFunc("GET /api/schedules", auth(h.apiSchedules))
	mux.HandleFunc("POST /api/schedules", auth(h.apiSaveSchedule))
	mux.HandleFunc("PATCH /api/schedules/{id}", auth(h.apiSaveSchedule))
	mux.HandleFunc("DELETE /api/schedules/{id}", auth(h.apiDeleteSchedule))

	mux.HandleFunc("GET /api/activity", auth(h.apiActivity))
	mux.HandleFunc("GET /api/settings", auth(h.apiGetSettings))
	mux.HandleFunc("PATCH /api/settings", auth(h.apiPatchSettings))
	mux.HandleFunc("GET /api/update", auth(h.apiUpdateInfo))
	mux.HandleFunc("GET /api/peer/hello", auth(h.apiPeerHello))
	mux.HandleFunc("POST /api/peer/wol", auth(h.apiPeerWake))
	mux.HandleFunc("POST /api/peer/exec", auth(h.apiPeerExec))

	// Relay (tickets authorise WebSockets; files need the bearer token too).
	mux.HandleFunc("GET /api/tunnel/{id}/term", h.handleTunnelWS("term"))
	mux.HandleFunc("GET /api/tunnel/{id}/desktop", h.handleTunnelWS("desktop"))
	mux.HandleFunc("/api/tunnel/{id}/files/", h.tunnelFilesAuth)

	if agentMux != nil {
		agentMux(mux)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, errNotFound) })
	if h.opt.WebFS != nil {
		mux.Handle("/", spa(h.opt.WebFS))
	}
	var hd http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.peerProxy(w, r) {
			return
		}
		mux.ServeHTTP(w, r)
	})
	if h.opt.Dev {
		hd = devCORS(hd)
	}
	// Like agents, the Hub only answers on loopback, LAN and Tailscale.
	// Tailscale Serve/Funnel and local reverse proxies connect via loopback.
	return agent.LocalOnly(securityHeaders(hd))
}

// tunnelFilesAuth: OPTIONS pass (CORS preflight); others need sign-in.
func (h *Hub) tunnelFilesAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(204)
		return
	}
	h.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		h.mu.RLock()
		d := h.devices[id]
		h.mu.RUnlock()
		if d == nil || !ctxOf(r).can(d, store.RFiles) {
			writeErr(w, errForbidden)
			return
		}
		h.handleTunnelFiles(w, r)
	})(w, r)
}

// GET /api/info 🔓
func (h *Hub) apiInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"name": h.settings().Name, "version": h.opt.Version, "https": h.isHTTPS(r),
		"needsSetup": h.SetupCode() != "", "dev": h.opt.Dev, "peer": h.opt.PeerMode,
	})
}

var latestCache struct {
	sync.Mutex
	at  time.Time // last attempt
	tag string    // last tag GitHub gave (kept when a later check fails)
	err string    // why the last attempt failed, "" if it worked
}

var latestRelease = agent.LatestRelease // swapped in tests

// How long an update check answer is reused: a good answer for 6 h, a failed one
// only for 5 min (a single failure used to hide updates for 6 h). ?refresh=1
// ("Check now") forces a new check, at most once every 30 s.
const (
	updateOKTTL      = 6 * time.Hour
	updateFailTTL    = 5 * time.Minute
	updateRefreshGap = 30 * time.Second
)

// GET /api/update[?refresh=1] → {latest, current, enabled, checked, error}
func (h *Hub) apiUpdateInfo(w http.ResponseWriter, r *http.Request) {
	current := strings.TrimPrefix(h.opt.Version, "v")
	if !h.settings().UpdateCheck {
		writeJSON(w, 200, map[string]any{"latest": "", "current": current, "enabled": false})
		return
	}
	c := &latestCache
	c.Lock()
	defer c.Unlock()
	ttl := updateOKTTL
	if c.err != "" || c.tag == "" {
		ttl = updateFailTTL
	}
	since := time.Since(c.at)
	if c.at.IsZero() || since > ttl || (r.URL.Query().Get("refresh") == "1" && since > updateRefreshGap) {
		c.at = time.Now()
		if rel, err := latestRelease(); err == nil {
			c.tag, c.err = rel.Tag, ""
		} else {
			c.err = err.Error()
		}
	}
	writeJSON(w, 200, map[string]any{
		"latest": strings.TrimPrefix(c.tag, "v"), "current": current, "enabled": true,
		"checked": c.at.UnixMilli(), "error": c.err,
	})
}

func devCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o == "http://localhost:5173" || o == "http://127.0.0.1:5173" {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Upload-Offset, Upload-Length")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(204)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// spa serves the dashboard; unknown paths get index.html.
func spa(fsys http.FileSystem) http.Handler {
	files := http.FileServer(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p != "/" {
			if f, err := fsys.Open(p); err == nil {
				st, _ := f.Stat()
				f.Close()
				if st != nil && !st.IsDir() {
					if strings.HasPrefix(p, "/assets/") {
						w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					}
					files.ServeHTTP(w, r)
					return
				}
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		files.ServeHTTP(w, r2)
	})
}

var _ fs.FS
