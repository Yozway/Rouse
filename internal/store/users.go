package store

import (
	"database/sql"
	"errors"
)

// Roles, from most to least powerful.
const (
	RoleOwner    = "owner"
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"
)

// Rights on a device group (bitmask).
const (
	RView     = 1 << iota // see devices, metrics, details, timeline
	RWake                 // wake
	RPower                // sleep/restart/shutdown/lock
	RControl              // take control (remote desktop)
	RTerminal             // terminal
	RFiles                // files
	RMessage              // send messages / chat
	RScripts              // run commands and scripts
	RManage               // rename, tags, notes, privacy, add/remove devices in this group
)

// RAll is every right.
const RAll = RView | RWake | RPower | RControl | RTerminal | RFiles | RMessage | RScripts | RManage

// RoleCap limits group rights by role.
func RoleCap(role string) int {
	switch role {
	case RoleOwner, RoleAdmin:
		return RAll
	case RoleOperator:
		return RAll &^ RManage
	default:
		return RView
	}
}

// ValidRole reports whether r is a known role.
func ValidRole(r string) bool {
	return r == RoleOwner || r == RoleAdmin || r == RoleOperator || r == RoleViewer
}

type User struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Display   string `json:"display"`
	Role      string `json:"role"`
	Disabled  bool   `json:"disabled"`
	HasPIN    bool   `json:"hasPin"`
	CreatedAt int64  `json:"createdAt"`
	LastLogin int64  `json:"lastLogin"`
	PWHash    string `json:"-"`
	PINHash   string `json:"-"`
}

const userCols = `id, username, display, pw_hash, role, disabled, pin_hash, created_at, last_login`

func scanUser(r interface{ Scan(...any) error }) (*User, error) {
	var u User
	var dis int
	if err := r.Scan(&u.ID, &u.Username, &u.Display, &u.PWHash, &u.Role, &dis, &u.PINHash, &u.CreatedAt, &u.LastLogin); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u.Disabled = dis == 1
	u.HasPIN = u.PINHash != ""
	return &u, nil
}

func (s *Store) CountUsers() int {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n
}

func (s *Store) CreateUser(u *User) error {
	u.CreatedAt = now()
	_, err := s.DB.Exec(`INSERT INTO users(`+userCols+`) VALUES(?,?,?,?,?,?,?,?,?)`,
		u.ID, u.Username, u.Display, u.PWHash, u.Role, b2i(u.Disabled), u.PINHash, u.CreatedAt, 0)
	return err
}

func (s *Store) UserByName(name string) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE username=?`, name))
}

func (s *Store) UserByID(id string) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
}

func (s *Store) ListUsers() ([]*User, error) {
	rows, err := s.DB.Query(`SELECT ` + userCols + ` FROM users ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUser(u *User) error {
	_, err := s.DB.Exec(`UPDATE users SET username=?, display=?, pw_hash=?, role=?, disabled=?, pin_hash=? WHERE id=?`,
		u.Username, u.Display, u.PWHash, u.Role, b2i(u.Disabled), u.PINHash, u.ID)
	return err
}

func (s *Store) TouchLogin(id string) {
	_, _ = s.DB.Exec(`UPDATE users SET last_login=? WHERE id=?`, now(), id)
}

func (s *Store) DeleteUser(id string) error {
	_, err := s.DB.Exec(`DELETE FROM users WHERE id=?`, id)
	return err
}

// ---- login sessions (one per signed-in browser) ----

type Session struct {
	ID        string `json:"id"`
	UserID    string `json:"userId"`
	UserName  string `json:"userName"`
	Name      string `json:"name"`
	UserAgent string `json:"userAgent"`
	IP        string `json:"ip"`
	CreatedAt int64  `json:"createdAt"`
	LastSeen  int64  `json:"lastSeen"`
	ExpiresAt int64  `json:"expiresAt"`
}

func (s *Store) CreateSession(se *Session, tokenHash string) error {
	se.CreatedAt, se.LastSeen = now(), now()
	_, err := s.DB.Exec(`INSERT INTO sessions(id,user_id,token_hash,name,user_agent,ip,created_at,last_seen,expires_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		se.ID, se.UserID, tokenHash, se.Name, se.UserAgent, se.IP, se.CreatedAt, se.LastSeen, se.ExpiresAt)
	return err
}

const sessCols = `s.id, s.user_id, u.username, s.name, s.user_agent, s.ip, s.created_at, s.last_seen, s.expires_at`

func scanSession(r interface{ Scan(...any) error }) (*Session, error) {
	var se Session
	if err := r.Scan(&se.ID, &se.UserID, &se.UserName, &se.Name, &se.UserAgent, &se.IP, &se.CreatedAt, &se.LastSeen, &se.ExpiresAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &se, nil
}

func (s *Store) SessionByTokenHash(h string) (*Session, error) {
	return scanSession(s.DB.QueryRow(`SELECT `+sessCols+` FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>?`, h, now()))
}

func (s *Store) ListSessions(userID string) ([]*Session, error) {
	q := `SELECT ` + sessCols + ` FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.expires_at>?`
	args := []any{now()}
	if userID != "" {
		q += ` AND s.user_id=?`
		args = append(args, userID)
	}
	rows, err := s.DB.Query(q+` ORDER BY s.last_seen DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Session
	for rows.Next() {
		se, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, se)
	}
	return out, rows.Err()
}

func (s *Store) TouchSession(id, ip string, expires int64) {
	_, _ = s.DB.Exec(`UPDATE sessions SET last_seen=?, ip=?, expires_at=? WHERE id=?`, now(), ip, expires, id)
}

func (s *Store) RenameSession(id, name string) error {
	_, err := s.DB.Exec(`UPDATE sessions SET name=? WHERE id=?`, name, id)
	return err
}

func (s *Store) DeleteSession(id string) error {
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE id=?`, id)
	return err
}

// DeleteUserSessions signs a user out everywhere and returns the session ids.
func (s *Store) DeleteUserSessions(userID string) []string {
	var ids []string
	rows, err := s.DB.Query(`SELECT id FROM sessions WHERE user_id=?`, userID)
	if err == nil {
		for rows.Next() {
			var id string
			_ = rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
	}
	_, _ = s.DB.Exec(`DELETE FROM sessions WHERE user_id=?`, userID)
	return ids
}

func (s *Store) PruneSessions() {
	_, _ = s.DB.Exec(`DELETE FROM sessions WHERE expires_at<?`, now())
}
