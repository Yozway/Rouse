package store

import (
	"database/sql"
	"errors"

	"github.com/yozway/rouse/internal/proto"
)

// Device is a row in devices plus live fields filled in by the Hub.
type Device struct {
	ID           string             `json:"id"`
	GroupID      string             `json:"groupId"`
	Name         string             `json:"name"`
	Icon         string             `json:"icon"`
	Hostname     string             `json:"hostname"`
	Platform     string             `json:"platform"`
	OS           string             `json:"os"`
	Arch         string             `json:"arch"`
	Version      string             `json:"version"`
	PubKey       string             `json:"-"`
	WakeOnly     bool               `json:"wakeOnly"`
	IsHub        bool               `json:"isHub"`
	MACs         []string           `json:"macs"`
	Addresses    proto.Addresses    `json:"addresses"`
	Capabilities proto.Capabilities `json:"capabilities"`
	Details      proto.Details      `json:"details"`
	DevPrivacy   proto.Privacy      `json:"devicePrivacy"` // what the device itself allows
	Port         int                `json:"port"`
	WakeIP       string             `json:"wakeIp"`
	WakePorts    []int              `json:"wakePorts"`
	Tags         []string           `json:"tags"`
	Notes        string             `json:"notes"`
	AllowControl bool               `json:"allowControl"` // hub-side switch
	AskConsent   bool               `json:"askConsent"`
	Paused       bool               `json:"paused"`
	Blocked      bool               `json:"blocked"` // disconnected for security: key revoked
	CreatedAt    int64              `json:"createdAt"`
	LastSeen     int64              `json:"lastSeen"`
	LastMetrics  *proto.Metrics     `json:"metrics"`
	// No-Hub mode: another Rouse device, reached at PeerURL. PeerNode is its
	// Tailscale node ID.
	PeerURL  string `json:"peer,omitempty"`
	PeerNode string `json:"-"`

	// Live, not stored.
	Status   string `json:"status"` // online, offline, asleep, waking
	WakingAt int64  `json:"wakingAt,omitempty"`
	WakedBy  string `json:"wakedBy,omitempty"`
	Sessions int    `json:"sessions"` // active remote sessions
	Rights   int    `json:"rights"`   // caller's rights on this device
}

const devCols = `id, group_id, name, icon, hostname, platform, os, arch, version, pubkey, wake_only, is_hub, macs, addresses,
 capabilities, details, privacy, port, wake_ip, wake_ports, tags, notes, allow_control, ask_consent, paused, blocked,
 created_at, last_seen, last_metrics, peer_url, peer_node`

func scanDevice(r interface{ Scan(...any) error }) (*Device, error) {
	var d Device
	var wo, hub, ac, ask, pa, bl int
	var macs, addr, caps, det, priv, wp, tags, lm string
	err := r.Scan(&d.ID, &d.GroupID, &d.Name, &d.Icon, &d.Hostname, &d.Platform, &d.OS, &d.Arch, &d.Version, &d.PubKey,
		&wo, &hub, &macs, &addr, &caps, &det, &priv, &d.Port, &d.WakeIP, &wp, &tags, &d.Notes, &ac, &ask, &pa, &bl,
		&d.CreatedAt, &d.LastSeen, &lm, &d.PeerURL, &d.PeerNode)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d.WakeOnly, d.IsHub, d.AllowControl, d.AskConsent, d.Paused, d.Blocked = wo == 1, hub == 1, ac == 1, ask == 1, pa == 1, bl == 1
	unjs(macs, &d.MACs)
	unjs(addr, &d.Addresses)
	unjs(caps, &d.Capabilities)
	unjs(det, &d.Details)
	unjs(priv, &d.DevPrivacy)
	unjs(wp, &d.WakePorts)
	unjs(tags, &d.Tags)
	if lm != "" {
		d.LastMetrics = &proto.Metrics{}
		unjs(lm, d.LastMetrics)
	}
	if d.MACs == nil {
		d.MACs = []string{}
	}
	if d.Tags == nil {
		d.Tags = []string{}
	}
	if d.WakePorts == nil {
		d.WakePorts = []int{}
	}
	return &d, nil
}

func (s *Store) CreateDevice(d *Device) error {
	d.CreatedAt = now()
	_, err := s.DB.Exec(`INSERT INTO devices(`+devCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		d.ID, d.GroupID, d.Name, d.Icon, d.Hostname, d.Platform, d.OS, d.Arch, d.Version, d.PubKey, b2i(d.WakeOnly), b2i(d.IsHub),
		js(nz(d.MACs)), js(d.Addresses), js(d.Capabilities), js(d.Details), js(d.DevPrivacy), d.Port, d.WakeIP, js(nzi(d.WakePorts)),
		js(nz(d.Tags)), d.Notes, b2i(d.AllowControl), b2i(d.AskConsent), b2i(d.Paused), b2i(d.Blocked), d.CreatedAt, d.LastSeen, "", d.PeerURL, d.PeerNode)
	return err
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nzi(s []int) []int {
	if s == nil {
		return []int{}
	}
	return s
}

// SaveDevice writes every stored field.
func (s *Store) SaveDevice(d *Device) error {
	_, err := s.DB.Exec(`UPDATE devices SET group_id=?, name=?, icon=?, hostname=?, platform=?, os=?, arch=?, version=?, pubkey=?,
	  wake_only=?, is_hub=?, macs=?, addresses=?, capabilities=?, details=?, privacy=?, port=?, wake_ip=?, wake_ports=?, tags=?, notes=?,
	  allow_control=?, ask_consent=?, paused=?, blocked=?, last_seen=?, peer_url=?, peer_node=? WHERE id=?`,
		d.GroupID, d.Name, d.Icon, d.Hostname, d.Platform, d.OS, d.Arch, d.Version, d.PubKey, b2i(d.WakeOnly), b2i(d.IsHub),
		js(nz(d.MACs)), js(d.Addresses), js(d.Capabilities), js(d.Details), js(d.DevPrivacy), d.Port, d.WakeIP, js(nzi(d.WakePorts)),
		js(nz(d.Tags)), d.Notes, b2i(d.AllowControl), b2i(d.AskConsent), b2i(d.Paused), b2i(d.Blocked), d.LastSeen, d.PeerURL, d.PeerNode, d.ID)
	return err
}

func (s *Store) SaveLastMetrics(id string, m *proto.Metrics) {
	_, _ = s.DB.Exec(`UPDATE devices SET last_metrics=?, last_seen=? WHERE id=?`, js(m), now(), id)
}

func (s *Store) DeviceByID(id string) (*Device, error) {
	return scanDevice(s.DB.QueryRow(`SELECT `+devCols+` FROM devices WHERE id=?`, id))
}

func (s *Store) ListDevices() ([]*Device, error) {
	rows, err := s.DB.Query(`SELECT ` + devCols + ` FROM devices ORDER BY is_hub DESC, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) CountDevices() int {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM devices`).Scan(&n)
	return n
}

func (s *Store) DeleteDevice(id string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM metrics_raw WHERE device_id=?`, `DELETE FROM metrics_1m WHERE device_id=?`,
		`DELETE FROM power_events WHERE device_id=?`, `DELETE FROM messages WHERE device_id=?`, `DELETE FROM devices WHERE id=?`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// ---- power timeline ----

type PowerEvent struct {
	TS    int64  `json:"ts"`
	State string `json:"state"`
}

func (s *Store) AddPowerEvent(dev, state string) {
	var last string
	_ = s.DB.QueryRow(`SELECT state FROM power_events WHERE device_id=? ORDER BY ts DESC LIMIT 1`, dev).Scan(&last)
	if last == state {
		return
	}
	_, _ = s.DB.Exec(`INSERT INTO power_events(device_id,ts,state) VALUES(?,?,?)`, dev, now(), state)
}

// PowerTimeline returns events since `since` plus the state just before it.
func (s *Store) PowerTimeline(dev string, since int64) []PowerEvent {
	out := []PowerEvent{}
	var prev PowerEvent
	if s.DB.QueryRow(`SELECT ts,state FROM power_events WHERE device_id=? AND ts<? ORDER BY ts DESC LIMIT 1`, dev, since).Scan(&prev.TS, &prev.State) == nil {
		prev.TS = since
		out = append(out, prev)
	}
	rows, err := s.DB.Query(`SELECT ts,state FROM power_events WHERE device_id=? AND ts>=? ORDER BY ts`, dev, since)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var e PowerEvent
		if rows.Scan(&e.TS, &e.State) == nil {
			out = append(out, e)
		}
	}
	return out
}
