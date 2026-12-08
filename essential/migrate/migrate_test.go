package migrate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	pkgmigrate "github.com/open-cmi/gobase/pkg/migrate"
)

type testScript struct {
	table string
	ran   *int
}

func (m testScript) Up(db *sqlx.DB) error {
	if m.ran != nil {
		*m.ran++
	}
	_, err := db.Exec("CREATE TABLE IF NOT EXISTS " + m.table + " (id INTEGER PRIMARY KEY)")
	return err
}

func (m testScript) Down(db *sqlx.DB) error {
	_, err := db.Exec("DROP TABLE IF EXISTS " + m.table)
	return err
}

func setupMigrateTestState(t *testing.T) *sqlx.DB {
	t.Helper()
	orig := defaultMigrator
	defaultMigrator = pkgmigrate.New()
	t.Cleanup(func() {
		defaultMigrator = orig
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

func TestDefaultWrapperLifecycle(t *testing.T) {
	db := setupMigrateTestState(t)

	if Default() == nil {
		t.Fatalf("expected non-nil Default() migrator")
	}

	ranSchema, ranUpgrade := 0, 0
	RegisterSchema(&SeqInfo{Seq: "20260101", Description: "users", Ext: "go", Instance: testScript{table: "users", ran: &ranSchema}})
	RegisterUpgrade(&SeqInfo{Seq: "20260102", Description: "users_upgrade", Ext: "go", Instance: testScript{table: "u1", ran: &ranUpgrade}})

	if list := NewListOpt("go", "").GetMigrationList(); len(list) != 2 {
		t.Fatalf("expected 2 registered migrations, got %d", len(list))
	}

	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("Up failed: %v", err)
	}
	if ranSchema != 1 || ranUpgrade != 0 {
		t.Fatalf("expected ranSchema=1 ranUpgrade=0 on fresh install, got %d %d", ranSchema, ranUpgrade)
	}
	if !tableExists(t, db, "users") {
		t.Fatalf("expected users table to exist")
	}

	if cur := NewCurrentOpt(db).GetMigrationList(); len(cur) != 1 || cur[0].Seq != "20260101" {
		t.Fatalf("expected 1 current schema migration, got %+v", cur)
	}

	if err := NewDownOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("Down failed: %v", err)
	}
	if tableExists(t, db, "users") {
		t.Fatalf("expected users table to be dropped")
	}
}

func TestRegisterAndGenerateWrappers(t *testing.T) {
	_ = setupMigrateTestState(t)

	Register(&SeqInfo{Seq: "20260101", Description: "a", Ext: "go", Instance: testScript{table: "a"}})
	if GetInstanceFromSeq("20260101") == nil {
		t.Fatalf("expected GetInstanceFromSeq to find registered migration")
	}

	dir := filepath.Join(t.TempDir(), "schema")
	if err := NewGenerateOpt("api_token", "go", dir).Run(); err != nil {
		t.Fatalf("NewGenerateOpt failed: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 generated file, got %d (err=%v)", len(entries), err)
	}
}
