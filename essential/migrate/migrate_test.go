package migrate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

type testDBMigration struct {
	table string
	ran   *int
}

func (m testDBMigration) Up(db *sqlx.DB) error {
	if m.ran != nil {
		*m.ran++
	}
	_, err := db.Exec("CREATE TABLE IF NOT EXISTS " + m.table + " (id INTEGER PRIMARY KEY)")
	return err
}

func (m testDBMigration) Down(db *sqlx.DB) error {
	_, err := db.Exec("DROP TABLE IF EXISTS " + m.table)
	return err
}

func setupMigrateTestState(t *testing.T) *sqlx.DB {
	t.Helper()
	origList := append([]SeqInfo(nil), GoMigrationList...)
	origMode := MigrateMode
	origDir := MigrateDir

	GoMigrationList = nil
	t.Cleanup(func() {
		GoMigrationList = origList
		MigrateMode = origMode
		MigrateDir = origDir
	})

	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func tableExists(t *testing.T, db *sqlx.DB, name string) bool {
	t.Helper()
	var cnt int
	err := db.Get(&cnt, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name=$1", name)
	if err != nil {
		t.Fatal(err)
	}
	return cnt > 0
}

func TestUpOutOfOrderAndIdempotent(t *testing.T) {
	db := setupMigrateTestState(t)

	ran2 := 0
	Register(&SeqInfo{Seq: "20260102", Description: "second", Ext: "go", Instance: testDBMigration{table: "t2", ran: &ran2}})
	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("initial Up failed: %v", err)
	}
	if ran2 != 1 || !tableExists(t, db, "t2") {
		t.Fatalf("expected t2 to be created once, ran2=%d", ran2)
	}

	// Register an older seq (20260101) and a newer seq (20260103)
	ran1, ran3 := 0, 0
	Register(&SeqInfo{Seq: "20260101", Description: "first", Ext: "go", Instance: testDBMigration{table: "t1", ran: &ran1}})
	Register(&SeqInfo{Seq: "20260103", Description: "third", Ext: "go", Instance: testDBMigration{table: "t3", ran: &ran3}})

	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("second Up failed: %v", err)
	}
	if ran1 != 1 || ran2 != 1 || ran3 != 1 {
		t.Fatalf("expected ran1=1, ran2=1, ran3=1; got %d, %d, %d", ran1, ran2, ran3)
	}
	if !tableExists(t, db, "t1") || !tableExists(t, db, "t3") {
		t.Fatalf("expected t1 and t3 to exist")
	}
}

func TestSQLMigrationAtomicity(t *testing.T) {
	db := setupMigrateTestState(t)
	dir := t.TempDir()

	badSQL := "CREATE TABLE sql_rollback (id INTEGER PRIMARY KEY); INVALID SQL SYNTAX;"
	if err := os.WriteFile(filepath.Join(dir, "20260101_bad.up.sql"), []byte(badSQL), 0644); err != nil {
		t.Fatal(err)
	}
	if err := NewUpOpt(db, "sql", dir, 0).Run(); err == nil {
		t.Fatalf("expected SQL syntax error")
	}
	if tableExists(t, db, "sql_rollback") {
		t.Fatalf("expected sql_rollback table to be rolled back")
	}

	_ = os.Remove(filepath.Join(dir, "20260101_bad.up.sql"))
	goodSQL := "CREATE TABLE sql_ok (id INTEGER PRIMARY KEY);"
	if err := os.WriteFile(filepath.Join(dir, "20260102_good.up.sql"), []byte(goodSQL), 0644); err != nil {
		t.Fatal(err)
	}
	if err := NewUpOpt(db, "sql", dir, 0).Run(); err != nil {
		t.Fatalf("expected valid SQL migration to succeed, got %v", err)
	}
	if !tableExists(t, db, "sql_ok") {
		t.Fatalf("expected sql_ok table to exist")
	}
}

func TestExplicitTableAndClosedDBError(t *testing.T) {
	db := setupMigrateTestState(t)
	_ = db.Close()

	if err := NewUpOpt(db, "go", "", 0).Run(); err == nil {
		t.Fatalf("expected error when running UpOpt on closed DB")
	}
}

func TestRegisterDuplicateSeqPanics(t *testing.T) {
	_ = setupMigrateTestState(t)
	Register(&SeqInfo{Seq: "20260101", Description: "a", Ext: "go", Instance: testDBMigration{table: "a"}})

	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("expected panic on duplicate seq registration")
		}
	}()
	Register(&SeqInfo{Seq: "20260101", Description: "b", Ext: "go", Instance: testDBMigration{table: "b"}})
}

func TestDownPreservesDefaultCountZero(t *testing.T) {
	db := setupMigrateTestState(t)
	Register(&SeqInfo{Seq: "20260101", Description: "t1", Ext: "go", Instance: testDBMigration{table: "t1"}})
	Register(&SeqInfo{Seq: "20260102", Description: "t2", Ext: "go", Instance: testDBMigration{table: "t2"}})

	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatal(err)
	}

	// Count=1 rolls back only 1
	if err := NewDownOpt(db, "go", "", 1).Run(); err != nil {
		t.Fatal(err)
	}
	if !tableExists(t, db, "t1") || tableExists(t, db, "t2") {
		t.Fatalf("expected t1 to remain and t2 to be dropped")
	}

	// Count=0 rolls back all remaining
	if err := NewDownOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatal(err)
	}
	if tableExists(t, db, "t1") {
		t.Fatalf("expected t1 to be dropped when Count=0")
	}
}
