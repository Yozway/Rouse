package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type Channel struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"` // telegram, discord
	Name      string            `json:"name"`
	Config    map[string]string `json:"config"`
	Enabled   bool              `json:"enabled"`
	CreatedAt int64             `json:"createdAt"`
}

type Rule struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Metric         string          `json:"metric"` // offline, temp_cpu, temp_gpu, disk, battery, online, session, cpu, mem
	Op             string          `json:"op"`     // >, <
	Threshold      float64         `json:"threshold"`
	ForSeconds     int             `json:"forSeconds"`
	Devices        json.RawMessage `json:"devices"` // "all" or ["id",...]
	Channels       []string        `json:"channels"`
	Enabled        bool            `json:"enabled"`
	NotifyResolved bool            `json:"notifyResolved"`
	Builtin        string          `json:"builtin"`
}

type AlertEvent struct {
	ID        int64  `json:"id"`
	RuleID    string `json:"ruleId"`
	DeviceID  string `json:"deviceId"`
	State     string `json:"state"` // firing, resolved
	Message   string `json:"message"`
	TS        int64  `json:"ts"`
	Delivered string `json:"delivered"`
}

// ChannelSecrets are encrypted by the caller; the store keeps opaque strings.
func (s *Store) ListChannels() ([]*Channel, error) {
	rows, err := s.DB.Query(`SELECT id,kind,name,config,enabled,created_at FROM alert_channels ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Channel{}
	for rows.Next() {
		var c Channel
		var cfg string
		var en int
		if err := rows.Scan(&c.ID, &c.Kind, &c.Name, &cfg, &en, &c.CreatedAt); err != nil {
			return nil, err
		}
		unjs(cfg, &c.Config)
		c.Enabled = en == 1
		out = append(out, &c)
	}
	return out, rows.Err()
}

func (s *Store) ChannelByID(id string) (*Channel, error) {
	var c Channel
	var cfg string
	var en int
	err := s.DB.QueryRow(`SELECT id,kind,name,config,enabled,created_at FROM alert_channels WHERE id=?`, id).Scan(&c.ID, &c.Kind, &c.Name, &cfg, &en, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	unjs(cfg, &c.Config)
	c.Enabled = en == 1
	return &c, err
}

func (s *Store) SaveChannel(c *Channel) error {
	if c.CreatedAt == 0 {
		c.CreatedAt = now()
	}
	_, err := s.DB.Exec(`INSERT INTO alert_channels(id,kind,name,config,enabled,created_at) VALUES(?,?,?,?,?,?)
	 ON CONFLICT(id) DO UPDATE SET kind=excluded.kind,name=excluded.name,config=excluded.config,enabled=excluded.enabled`,
		c.ID, c.Kind, c.Name, js(c.Config), b2i(c.Enabled), c.CreatedAt)
	return err
}

func (s *Store) DeleteChannel(id string) error {
	_, err := s.DB.Exec(`DELETE FROM alert_channels WHERE id=?`, id)
	return err
}

func (s *Store) ListRules() ([]*Rule, error) {
	rows, err := s.DB.Query(`SELECT id,name,metric,op,threshold,for_seconds,devices,channels,enabled,notify_resolved,builtin FROM alert_rules ORDER BY builtin DESC, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Rule{}
	for rows.Next() {
		var r Rule
		var dev, ch string
		var en, nr int
		if err := rows.Scan(&r.ID, &r.Name, &r.Metric, &r.Op, &r.Threshold, &r.ForSeconds, &dev, &ch, &en, &nr, &r.Builtin); err != nil {
			return nil, err
		}
		r.Devices = json.RawMessage(dev)
		unjs(ch, &r.Channels)
		if r.Channels == nil {
			r.Channels = []string{}
		}
		r.Enabled, r.NotifyResolved = en == 1, nr == 1
		out = append(out, &r)
	}
	return out, rows.Err()
}

func (s *Store) SaveRule(r *Rule) error {
	if len(r.Devices) == 0 {
		r.Devices = json.RawMessage(`"all"`)
	}
	_, err := s.DB.Exec(`INSERT INTO alert_rules(id,name,metric,op,threshold,for_seconds,devices,channels,enabled,notify_resolved,builtin) VALUES(?,?,?,?,?,?,?,?,?,?,?)
	 ON CONFLICT(id) DO UPDATE SET name=excluded.name,metric=excluded.metric,op=excluded.op,threshold=excluded.threshold,for_seconds=excluded.for_seconds,
	 devices=excluded.devices,channels=excluded.channels,enabled=excluded.enabled,notify_resolved=excluded.notify_resolved`,
		r.ID, r.Name, r.Metric, r.Op, r.Threshold, r.ForSeconds, string(r.Devices), js(nz(r.Channels)), b2i(r.Enabled), b2i(r.NotifyResolved), r.Builtin)
	return err
}

func (s *Store) DeleteRule(id string) error {
	_, err := s.DB.Exec(`DELETE FROM alert_rules WHERE id=?`, id)
	return err
}

func (s *Store) AddAlertEvent(e *AlertEvent) {
	e.TS = now()
	r, err := s.DB.Exec(`INSERT INTO alert_events(rule_id,device_id,state,message,ts,delivered) VALUES(?,?,?,?,?,?)`, e.RuleID, e.DeviceID, e.State, e.Message, e.TS, e.Delivered)
	if err == nil {
		e.ID, _ = r.LastInsertId()
	}
}

func (s *Store) SetAlertDelivered(id int64, d string) {
	_, _ = s.DB.Exec(`UPDATE alert_events SET delivered=? WHERE id=?`, d, id)
}

func (s *Store) ListAlertEvents(before int64, limit int) ([]*AlertEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `SELECT id,rule_id,device_id,state,message,ts,delivered FROM alert_events`
	args := []any{}
	if before > 0 {
		q += ` WHERE id<?`
		args = append(args, before)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AlertEvent{}
	for rows.Next() {
		var e AlertEvent
		if err := rows.Scan(&e.ID, &e.RuleID, &e.DeviceID, &e.State, &e.Message, &e.TS, &e.Delivered); err != nil {
			return nil, err
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}
