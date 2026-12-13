package store

import (
	"testing"
	"time"

	"github.com/yozway/rouse/internal/proto"
)

func TestStoreBasics(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	u := &User{ID: "u1", Username: "Alice", PWHash: "x", Role: RoleOperator}
	if err := s.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	if got, err := s.UserByName("alice"); err != nil || got.ID != "u1" {
		t.Fatal("case-insensitive username lookup failed", err)
	}
	g := &Group{ID: "g1", Name: "Home"}
	if err := s.CreateGroup(g); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGroupMember("g1", "u1", RAll); err != nil {
		t.Fatal(err)
	}
	r := s.RightsFor(u)
	if r["g1"]&RManage != 0 {
		t.Fatal("operator must not get manage")
	}
	if r["g1"]&RTerminal == 0 {
		t.Fatal("operator should get terminal")
	}
	d := &Device{ID: "d1", GroupID: "g1", Name: "PC", Tags: []string{"gaming"}}
	if err := s.CreateDevice(d); err != nil {
		t.Fatal(err)
	}
	cpu := 42.0
	m := &proto.Metrics{TS: time.Now().UnixMilli(), CPU: &cpu, MemUsed: 1, MemTotal: 2}
	s.AddRawMetrics("d1", m)
	s.Rollup(24*time.Hour, 7*24*time.Hour)
	if h := s.History("d1", time.Hour, 100); len(h) != 1 || *h[0].CPU != 42 {
		t.Fatalf("history %+v", h)
	}
	if h := s.History("d1", 24*time.Hour, 100); len(h) != 1 {
		t.Fatalf("rollup history %+v", h)
	}
	got, err := s.DeviceByID("d1")
	if err != nil || got.Tags[0] != "gaming" {
		t.Fatal(err)
	}
	s.AddActivity(&Activity{Action: "power.shutdown", DeviceID: "d1"})
	if _, err := s.DB.Exec(`UPDATE activity SET action='x'`); err == nil {
		t.Fatal("activity must be append-only")
	}
	s.AddPowerEvent("d1", "online")
	s.AddPowerEvent("d1", "online")
	if tl := s.PowerTimeline("d1", 0); len(tl) != 1 {
		t.Fatal("duplicate power events", tl)
	}
}

func TestMigrationsRunOnce(t *testing.T) {
	old := migrations
	defer func() { migrations = old }()
	migrations = []string{"CREATE TABLE extra_a (x INTEGER)", "ALTER TABLE extra_a ADD COLUMN y TEXT"}
	dir := t.TempDir()
	for i := 0; i < 2; i++ { // second open must not re-run them
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		var v int
		s.DB.QueryRow("PRAGMA user_version").Scan(&v)
		if v != 2 {
			t.Fatalf("user_version = %d", v)
		}
		s.Close()
	}
}
