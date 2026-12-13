package hub

import (
	"net/http"
	"strings"
)

// Settings are hub-wide options.
type Settings struct {
	Name          string     `json:"name"`
	PublicURL     string     `json:"publicUrl"`
	RetentionDays int        `json:"retentionDays"`
	PinFor        []string   `json:"pinFor"` // "desktop", "terminal", "files", "power"
	QuietHours    QuietHours `json:"quietHours"`
	SessionDays   int        `json:"sessionDays"` // how long a sign-in lasts
	UpdateCheck   bool       `json:"updateCheck"`
}

type QuietHours struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"` // "22:00"
	End     string `json:"end"`   // "07:00"
}

func defaultSettings() Settings {
	return Settings{Name: "Rouse", RetentionDays: 7, PinFor: []string{}, QuietHours: QuietHours{Start: "22:00", End: "07:00"}, SessionDays: 30, UpdateCheck: true}
}

func (h *Hub) settings() Settings {
	s := defaultSettings()
	h.st.GetJSON("settings", &s)
	if s.PinFor == nil {
		s.PinFor = []string{}
	}
	return s
}

func (h *Hub) needsPIN(kind string) bool {
	for _, k := range h.settings().PinFor {
		if k == kind {
			return true
		}
	}
	return false
}

func (h *Hub) apiGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, h.settings())
}

func (h *Hub) apiPatchSettings(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	if !c.isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	s := h.settings()
	if err := readJSON(r, &s); err != nil {
		writeErr(w, err)
		return
	}
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		s.Name = "Rouse"
	}
	if s.RetentionDays < 1 || s.RetentionDays > 90 {
		s.RetentionDays = 7
	}
	if s.SessionDays < 1 || s.SessionDays > 365 {
		s.SessionDays = 30
	}
	if s.PinFor == nil {
		s.PinFor = []string{}
	}
	_ = h.st.SetJSON("settings", s)
	h.audit(r, "", "settings.change", "")
	writeJSON(w, 200, s)
}
