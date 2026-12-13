package store

import (
	"database/sql"
	"errors"
)

type Script struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Shell     string   `json:"shell"` // auto, sh, bash, powershell, cmd
	Body      string   `json:"body"`
	Platforms []string `json:"platforms"`
	CreatedAt int64    `json:"createdAt"`
	UpdatedAt int64    `json:"updatedAt"`
}

type ScriptRun struct {
	ID       string                `json:"id"`
	ScriptID string                `json:"scriptId"`
	Name     string                `json:"name"`
	UserName string                `json:"userName"`
	TS       int64                 `json:"ts"`
	Results  map[string]*RunResult `json:"results"`
}

type RunResult struct {
	DeviceName string `json:"deviceName"`
	State      string `json:"state"` // pending, running, done, error, offline
	Code       int    `json:"code"`
	Output     string `json:"output"`
	Error      string `json:"error,omitempty"`
}

func (s *Store) ListScripts() ([]*Script, error) {
	rows, err := s.DB.Query(`SELECT id,name,shell,body,platforms,created_at,updated_at FROM scripts ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Script{}
	for rows.Next() {
		var sc Script
		var pl string
		if err := rows.Scan(&sc.ID, &sc.Name, &sc.Shell, &sc.Body, &pl, &sc.CreatedAt, &sc.UpdatedAt); err != nil {
			return nil, err
		}
		unjs(pl, &sc.Platforms)
		out = append(out, &sc)
	}
	return out, rows.Err()
}

func (s *Store) ScriptByID(id string) (*Script, error) {
	var sc Script
	var pl string
	err := s.DB.QueryRow(`SELECT id,name,shell,body,platforms,created_at,updated_at FROM scripts WHERE id=?`, id).Scan(&sc.ID, &sc.Name, &sc.Shell, &sc.Body, &pl, &sc.CreatedAt, &sc.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	unjs(pl, &sc.Platforms)
	return &sc, err
}

func (s *Store) SaveScript(sc *Script) error {
	if sc.CreatedAt == 0 {
		sc.CreatedAt = now()
	}
	sc.UpdatedAt = now()
	_, err := s.DB.Exec(`INSERT INTO scripts(id,name,shell,body,platforms,created_at,updated_at) VALUES(?,?,?,?,?,?,?)
	 ON CONFLICT(id) DO UPDATE SET name=excluded.name,shell=excluded.shell,body=excluded.body,platforms=excluded.platforms,updated_at=excluded.updated_at`,
		sc.ID, sc.Name, sc.Shell, sc.Body, js(nz(sc.Platforms)), sc.CreatedAt, sc.UpdatedAt)
	return err
}

func (s *Store) DeleteScript(id string) error {
	_, err := s.DB.Exec(`DELETE FROM scripts WHERE id=?`, id)
	return err
}

func (s *Store) SaveRun(r *ScriptRun) error {
	_, err := s.DB.Exec(`INSERT INTO script_runs(id,script_id,name,user_name,ts,results) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET results=excluded.results`,
		r.ID, r.ScriptID, r.Name, r.UserName, r.TS, js(r.Results))
	return err
}

func (s *Store) ListRuns(limit int) ([]*ScriptRun, error) {
	rows, err := s.DB.Query(`SELECT id,script_id,name,user_name,ts,results FROM script_runs ORDER BY ts DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*ScriptRun{}
	for rows.Next() {
		var r ScriptRun
		var res string
		if err := rows.Scan(&r.ID, &r.ScriptID, &r.Name, &r.UserName, &r.TS, &res); err != nil {
			return nil, err
		}
		unjs(res, &r.Results)
		out = append(out, &r)
	}
	_, _ = s.DB.Exec(`DELETE FROM script_runs WHERE id NOT IN (SELECT id FROM script_runs ORDER BY ts DESC LIMIT 200)`)
	return out, rows.Err()
}

// ---- schedules ----

type Schedule struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Action    string   `json:"action"` // wake, sleep, shutdown, restart, lock, script
	ScriptID  string   `json:"scriptId"`
	Devices   []string `json:"devices"`
	Days      int      `json:"days"` // bit 0 = Sunday ... bit 6 = Saturday
	At        string   `json:"at"`   // "HH:MM" in the Hub's local time
	Enabled   bool     `json:"enabled"`
	LastRun   int64    `json:"lastRun"`
	CreatedBy string   `json:"createdBy"`
}

func (s *Store) ListSchedules() ([]*Schedule, error) {
	rows, err := s.DB.Query(`SELECT id,name,action,script_id,devices,days,at,enabled,last_run,created_by FROM schedules ORDER BY at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Schedule{}
	for rows.Next() {
		var sc Schedule
		var dev string
		var en int
		if err := rows.Scan(&sc.ID, &sc.Name, &sc.Action, &sc.ScriptID, &dev, &sc.Days, &sc.At, &en, &sc.LastRun, &sc.CreatedBy); err != nil {
			return nil, err
		}
		unjs(dev, &sc.Devices)
		if sc.Devices == nil {
			sc.Devices = []string{}
		}
		sc.Enabled = en == 1
		out = append(out, &sc)
	}
	return out, rows.Err()
}

func (s *Store) SaveSchedule(sc *Schedule) error {
	_, err := s.DB.Exec(`INSERT INTO schedules(id,name,action,script_id,devices,days,at,enabled,last_run,created_by) VALUES(?,?,?,?,?,?,?,?,?,?)
	 ON CONFLICT(id) DO UPDATE SET name=excluded.name,action=excluded.action,script_id=excluded.script_id,devices=excluded.devices,days=excluded.days,
	 at=excluded.at,enabled=excluded.enabled,last_run=excluded.last_run`,
		sc.ID, sc.Name, sc.Action, sc.ScriptID, js(nz(sc.Devices)), sc.Days, sc.At, b2i(sc.Enabled), sc.LastRun, sc.CreatedBy)
	return err
}

func (s *Store) DeleteSchedule(id string) error {
	_, err := s.DB.Exec(`DELETE FROM schedules WHERE id=?`, id)
	return err
}

// ---- messages (chat with the person at a device) ----

type Message struct {
	ID         int64  `json:"id"`
	DeviceID   string `json:"deviceId"`
	TS         int64  `json:"ts"`
	FromDevice bool   `json:"fromDevice"`
	UserName   string `json:"userName"`
	Text       string `json:"text"`
}

func (s *Store) AddMessage(m *Message) {
	m.TS = now()
	r, err := s.DB.Exec(`INSERT INTO messages(device_id,ts,from_device,user_name,text) VALUES(?,?,?,?,?)`, m.DeviceID, m.TS, b2i(m.FromDevice), m.UserName, m.Text)
	if err == nil {
		m.ID, _ = r.LastInsertId()
	}
}

func (s *Store) ListMessages(dev string, limit int) ([]*Message, error) {
	rows, err := s.DB.Query(`SELECT id,device_id,ts,from_device,user_name,text FROM (SELECT * FROM messages WHERE device_id=? ORDER BY ts DESC LIMIT ?) ORDER BY ts`, dev, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Message{}
	for rows.Next() {
		var m Message
		var fd int
		if err := rows.Scan(&m.ID, &m.DeviceID, &m.TS, &fd, &m.UserName, &m.Text); err != nil {
			return nil, err
		}
		m.FromDevice = fd == 1
		out = append(out, &m)
	}
	return out, rows.Err()
}
