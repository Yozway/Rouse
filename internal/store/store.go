// Package store is the Hub's SQLite database (pure Go, no cgo). It is the
// single source of truth for users, devices, groups, metrics history,
// alerts, scripts, schedules and the activity log.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the database.
type Store struct {
	DB *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS settings (k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE COLLATE NOCASE, display TEXT NOT NULL DEFAULT '',
  pw_hash TEXT NOT NULL, role TEXT NOT NULL, disabled INTEGER NOT NULL DEFAULT 0,
  pin_hash TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, last_login INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS sessions (
  id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash TEXT NOT NULL UNIQUE, name TEXT NOT NULL, user_agent TEXT NOT NULL DEFAULT '', ip TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL, last_seen INTEGER NOT NULL, expires_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS groups (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS group_users (
  group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  rights INTEGER NOT NULL, PRIMARY KEY (group_id, user_id));
CREATE TABLE IF NOT EXISTS devices (
  id TEXT PRIMARY KEY, group_id TEXT NOT NULL REFERENCES groups(id),
  name TEXT NOT NULL, icon TEXT NOT NULL DEFAULT '', hostname TEXT NOT NULL DEFAULT '',
  platform TEXT NOT NULL DEFAULT '', os TEXT NOT NULL DEFAULT '', arch TEXT NOT NULL DEFAULT '', version TEXT NOT NULL DEFAULT '',
  pubkey TEXT NOT NULL DEFAULT '', wake_only INTEGER NOT NULL DEFAULT 0, is_hub INTEGER NOT NULL DEFAULT 0,
  macs TEXT NOT NULL DEFAULT '[]', addresses TEXT NOT NULL DEFAULT '{}', capabilities TEXT NOT NULL DEFAULT '{}',
  details TEXT NOT NULL DEFAULT '{}', privacy TEXT NOT NULL DEFAULT '{}', port INTEGER NOT NULL DEFAULT 8765,
  wake_ip TEXT NOT NULL DEFAULT '', wake_ports TEXT NOT NULL DEFAULT '[]',
  tags TEXT NOT NULL DEFAULT '[]', notes TEXT NOT NULL DEFAULT '',
  allow_control INTEGER NOT NULL DEFAULT 1, ask_consent INTEGER NOT NULL DEFAULT 0, paused INTEGER NOT NULL DEFAULT 0,
  blocked INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, last_seen INTEGER NOT NULL DEFAULT 0,
  last_metrics TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS power_events (device_id TEXT NOT NULL, ts INTEGER NOT NULL, state TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS power_events_dev ON power_events(device_id, ts);
CREATE TABLE IF NOT EXISTS metrics_raw (device_id TEXT NOT NULL, ts INTEGER NOT NULL, data TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS metrics_raw_dev ON metrics_raw(device_id, ts);
CREATE TABLE IF NOT EXISTS metrics_1m (
  device_id TEXT NOT NULL, ts INTEGER NOT NULL, cpu REAL, mem REAL, temp_cpu REAL, temp_gpu REAL, gpu REAL,
  net_rx REAL, net_tx REAL, disk REAL, battery REAL, PRIMARY KEY (device_id, ts));
CREATE TABLE IF NOT EXISTS alert_channels (
  id TEXT PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL, config TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS alert_rules (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, metric TEXT NOT NULL, op TEXT NOT NULL, threshold REAL NOT NULL,
  for_seconds INTEGER NOT NULL, devices TEXT NOT NULL DEFAULT '"all"', channels TEXT NOT NULL DEFAULT '[]',
  enabled INTEGER NOT NULL DEFAULT 1, notify_resolved INTEGER NOT NULL DEFAULT 1, builtin TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS alert_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT, rule_id TEXT NOT NULL, device_id TEXT NOT NULL, state TEXT NOT NULL,
  message TEXT NOT NULL, ts INTEGER NOT NULL, delivered TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS alert_events_ts ON alert_events(ts);
CREATE TABLE IF NOT EXISTS activity (
  id INTEGER PRIMARY KEY AUTOINCREMENT, ts INTEGER NOT NULL, user_id TEXT NOT NULL DEFAULT '', user_name TEXT NOT NULL DEFAULT '',
  session_name TEXT NOT NULL DEFAULT '', ip TEXT NOT NULL DEFAULT '', device_id TEXT NOT NULL DEFAULT '', device_name TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT 'ok');
CREATE INDEX IF NOT EXISTS activity_ts ON activity(ts);
CREATE TRIGGER IF NOT EXISTS activity_append_only_upd BEFORE UPDATE ON activity BEGIN SELECT RAISE(ABORT, 'activity is append-only'); END;
CREATE TABLE IF NOT EXISTS scripts (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, shell TEXT NOT NULL DEFAULT 'auto', body TEXT NOT NULL,
  platforms TEXT NOT NULL DEFAULT '[]', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS script_runs (
  id TEXT PRIMARY KEY, script_id TEXT NOT NULL DEFAULT '', name TEXT NOT NULL, user_name TEXT NOT NULL, ts INTEGER NOT NULL,
  results TEXT NOT NULL DEFAULT '{}');
CREATE TABLE IF NOT EXISTS schedules (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, action TEXT NOT NULL, script_id TEXT NOT NULL DEFAULT '',
  devices TEXT NOT NULL DEFAULT '[]', days INTEGER NOT NULL DEFAULT 127, at TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1, last_run INTEGER NOT NULL DEFAULT 0, created_by TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT, device_id TEXT NOT NULL, ts INTEGER NOT NULL, from_device INTEGER NOT NULL,
  user_name TEXT NOT NULL DEFAULT '', text TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS messages_dev ON messages(device_id, ts);
`

// migrations upgrade an existing database. `schema` above always describes
// version 0 (the first release); to change the database later, append a new
// entry here and never edit or reorder old ones. PRAGMA user_version records
// how many have run.
var migrations = []string{
	// 1: devices that are other Rouse devices on the tailnet (no-Hub mode).
	`ALTER TABLE devices ADD COLUMN peer_url TEXT NOT NULL DEFAULT '';
	 ALTER TABLE devices ADD COLUMN peer_node TEXT NOT NULL DEFAULT '';`,
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("database setup: %w", err)
	}
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("database upgrade %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Open opens (and migrates) the database in datadir.
func Open(datadir string) (*Store, error) {
	path := filepath.Join(datadir, "rouse.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: one writer; keeps the old-phone Hub predictable
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{DB: db}, nil
}

// OpenMemory is for tests.
func OpenMemory() (*Store, error) {
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		return nil, err
	}
	return &Store{DB: db}, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func now() int64 { return time.Now().UnixMilli() }

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func unjs(s string, v any) {
	if s != "" {
		_ = json.Unmarshal([]byte(s), v)
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---- settings ----

func (s *Store) GetSetting(k string) string {
	var v string
	_ = s.DB.QueryRow(`SELECT v FROM settings WHERE k=?`, k).Scan(&v)
	return v
}

func (s *Store) SetSetting(k, v string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
	return err
}

// GetJSON / SetJSON store structured settings.
func (s *Store) GetJSON(k string, v any)       { unjs(s.GetSetting(k), v) }
func (s *Store) SetJSON(k string, v any) error { return s.SetSetting(k, js(v)) }
