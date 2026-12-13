package store

// Activity is one append-only audit row.
type Activity struct {
	ID          int64  `json:"id"`
	TS          int64  `json:"ts"`
	UserID      string `json:"userId"`
	UserName    string `json:"userName"`
	SessionName string `json:"sessionName"`
	IP          string `json:"ip"`
	DeviceID    string `json:"deviceId"`
	DeviceName  string `json:"deviceName"`
	Action      string `json:"action"`
	Detail      string `json:"detail"`
	Result      string `json:"result"`
}

func (s *Store) AddActivity(a *Activity) {
	a.TS = now()
	if a.Result == "" {
		a.Result = "ok"
	}
	r, err := s.DB.Exec(`INSERT INTO activity(ts,user_id,user_name,session_name,ip,device_id,device_name,action,detail,result) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		a.TS, a.UserID, a.UserName, a.SessionName, a.IP, a.DeviceID, a.DeviceName, a.Action, a.Detail, a.Result)
	if err == nil {
		a.ID, _ = r.LastInsertId()
	}
}

// ActivityFilter narrows the log.
type ActivityFilter struct {
	Before   int64 // id cursor
	DeviceID string
	UserID   string
	Action   string
	Limit    int
	Devices  map[string]bool // visible devices; nil = all
}

func (s *Store) ListActivity(f ActivityFilter) ([]*Activity, error) {
	q := `SELECT id,ts,user_id,user_name,session_name,ip,device_id,device_name,action,detail,result FROM activity WHERE 1=1`
	var args []any
	if f.Before > 0 {
		q += ` AND id<?`
		args = append(args, f.Before)
	}
	if f.DeviceID != "" {
		q += ` AND device_id=?`
		args = append(args, f.DeviceID)
	}
	if f.UserID != "" {
		q += ` AND user_id=?`
		args = append(args, f.UserID)
	}
	if f.Action != "" {
		q += ` AND action LIKE ?`
		args = append(args, f.Action+"%")
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, f.Limit*4)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Activity{}
	for rows.Next() && len(out) < f.Limit {
		var a Activity
		if err := rows.Scan(&a.ID, &a.TS, &a.UserID, &a.UserName, &a.SessionName, &a.IP, &a.DeviceID, &a.DeviceName, &a.Action, &a.Detail, &a.Result); err != nil {
			return nil, err
		}
		if f.Devices != nil && a.DeviceID != "" && !f.Devices[a.DeviceID] {
			continue
		}
		out = append(out, &a)
	}
	return out, rows.Err()
}
