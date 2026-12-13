package store

import (
	"database/sql"
	"errors"
)

type Group struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	CreatedAt   int64         `json:"createdAt"`
	Members     []GroupMember `json:"members,omitempty"`
}

type GroupMember struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	Rights   int    `json:"rights"`
}

func (s *Store) CreateGroup(g *Group) error {
	g.CreatedAt = now()
	_, err := s.DB.Exec(`INSERT INTO groups(id,name,description,created_at) VALUES(?,?,?,?)`, g.ID, g.Name, g.Description, g.CreatedAt)
	return err
}

func (s *Store) UpdateGroup(g *Group) error {
	_, err := s.DB.Exec(`UPDATE groups SET name=?, description=? WHERE id=?`, g.Name, g.Description, g.ID)
	return err
}

func (s *Store) DeleteGroup(id string) error {
	_, err := s.DB.Exec(`DELETE FROM groups WHERE id=?`, id)
	return err
}

func (s *Store) GroupByID(id string) (*Group, error) {
	var g Group
	err := s.DB.QueryRow(`SELECT id,name,description,created_at FROM groups WHERE id=?`, id).Scan(&g.ID, &g.Name, &g.Description, &g.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g.Members, _ = s.GroupMembers(id)
	return &g, nil
}

func (s *Store) ListGroups() ([]*Group, error) {
	rows, err := s.DB.Query(`SELECT id,name,description,created_at FROM groups ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	var out []*Group
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.ID, &g.Name, &g.Description, &g.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, &g)
	}
	rows.Close()
	for _, g := range out {
		g.Members, _ = s.GroupMembers(g.ID)
	}
	return out, nil
}

func (s *Store) GroupMembers(groupID string) ([]GroupMember, error) {
	rows, err := s.DB.Query(`SELECT gu.user_id, u.username, gu.rights FROM group_users gu JOIN users u ON u.id=gu.user_id WHERE gu.group_id=? ORDER BY u.username`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GroupMember{}
	for rows.Next() {
		var m GroupMember
		if err := rows.Scan(&m.UserID, &m.Username, &m.Rights); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) SetGroupMember(groupID, userID string, rights int) error {
	if rights == 0 {
		_, err := s.DB.Exec(`DELETE FROM group_users WHERE group_id=? AND user_id=?`, groupID, userID)
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO group_users(group_id,user_id,rights) VALUES(?,?,?) ON CONFLICT(group_id,user_id) DO UPDATE SET rights=excluded.rights`, groupID, userID, rights)
	return err
}

// RightsFor returns the user's rights in every group (already capped by role).
func (s *Store) RightsFor(u *User) map[string]int {
	out := map[string]int{}
	cap := RoleCap(u.Role)
	if u.Role == RoleOwner || u.Role == RoleAdmin {
		gs, _ := s.ListGroups()
		for _, g := range gs {
			out[g.ID] = RAll
		}
		return out
	}
	rows, err := s.DB.Query(`SELECT group_id, rights FROM group_users WHERE user_id=?`, u.ID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var g string
		var r int
		if rows.Scan(&g, &r) == nil {
			out[g] = r & cap
		}
	}
	return out
}
