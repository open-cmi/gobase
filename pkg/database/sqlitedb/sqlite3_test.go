package sqlitedb

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLite3Init(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sub", "test.db")
	db, err := SQLite3Init(&Config{File: dbPath})
	if err != nil {
		t.Fatalf("SQLite3Init failed: %v", err)
	}
	defer db.Close()

	if _, err := db.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT)`); err != nil {
		t.Fatalf("create table failed: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO items (name) VALUES (?)`, "gobase"); err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	var name string
	if err := db.QueryRow(`SELECT name FROM items LIMIT 1`).Scan(&name); err != nil {
		t.Fatalf("select failed: %v", err)
	}
	if name != "gobase" {
		t.Fatalf("got name %q, want %q", name, "gobase")
	}

	var journalMode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("pragma journal_mode failed: %v", err)
	}
	if strings.ToLower(journalMode) != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var busyTimeout int
	if err := db.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatalf("pragma busy_timeout failed: %v", err)
	}
	if busyTimeout != 5000 {
		t.Fatalf("busy_timeout = %d, want 5000", busyTimeout)
	}
}
