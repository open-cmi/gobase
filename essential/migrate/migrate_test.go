package migrate

import (
	"os"
	"path/filepath"
	"strings"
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

func TestUpForwardOnlyByLatestSeq(t *testing.T) {
	db := setupMigrateTestState(t)

	ran2 := 0
	RegisterSchema(&SeqInfo{Seq: "20260102", Description: "second", Ext: "go", Instance: testDBMigration{table: "t2", ran: &ran2}})
	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("initial Up failed: %v", err)
	}
	if ran2 != 1 || !tableExists(t, db, "t2") {
		t.Fatalf("expected t2 to be created once, ran2=%d", ran2)
	}

	// Register an older seq (20260101 <= latest 20260102) and a newer seq (20260103 > latest)
	ran1, ran3 := 0, 0
	RegisterSchema(&SeqInfo{Seq: "20260101", Description: "first", Ext: "go", Instance: testDBMigration{table: "t1", ran: &ran1}})
	RegisterSchema(&SeqInfo{Seq: "20260103", Description: "third", Ext: "go", Instance: testDBMigration{table: "t3", ran: &ran3}})

	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("second Up failed: %v", err)
	}
	if ran1 != 0 || ran2 != 1 || ran3 != 1 {
		t.Fatalf("expected ran1=0, ran2=1, ran3=1; got %d, %d, %d", ran1, ran2, ran3)
	}
	if tableExists(t, db, "t1") || !tableExists(t, db, "t3") {
		t.Fatalf("expected t1 skipped and t3 created")
	}
}

func TestFreshInstallSkipsUpgradesAndSetsWatermark(t *testing.T) {
	db := setupMigrateTestState(t)

	ranSchema, ranUpgradeOld, ranUpgradeNew := 0, 0, 0
	RegisterSchema(&SeqInfo{Seq: "20260102", Description: "base_table", Ext: "go", Instance: testDBMigration{table: "base_table", ran: &ranSchema}})
	RegisterUpgrade(&SeqInfo{Seq: "20260101", Description: "old_alter", Ext: "go", Instance: testDBMigration{table: "u_old", ran: &ranUpgradeOld}})
	RegisterUpgrade(&SeqInfo{Seq: "20260105", Description: "new_alter", Ext: "go", Instance: testDBMigration{table: "u_new", ran: &ranUpgradeNew}})

	// Fresh install: only schema runs, upgrades are skipped and watermark advances to 20260105.
	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("fresh install Up failed: %v", err)
	}
	if ranSchema != 1 || ranUpgradeOld != 0 || ranUpgradeNew != 0 {
		t.Fatalf("expected only schema to run on fresh install, got schema=%d old=%d new=%d", ranSchema, ranUpgradeOld, ranUpgradeNew)
	}

	// Subsequent restart: nothing should run.
	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("second Up failed: %v", err)
	}
	if ranSchema != 1 || ranUpgradeOld != 0 || ranUpgradeNew != 0 {
		t.Fatalf("expected no re-runs on restart, got schema=%d old=%d new=%d", ranSchema, ranUpgradeOld, ranUpgradeNew)
	}

	// Future upgrade (> 20260105) runs once and updates watermark in-place.
	ranFuture := 0
	RegisterUpgrade(&SeqInfo{Seq: "20260110", Description: "future_alter", Ext: "go", Instance: testDBMigration{table: "u_future", ran: &ranFuture}})
	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("future upgrade Up failed: %v", err)
	}
	if ranFuture != 1 {
		t.Fatalf("expected future upgrade to run once, got %d", ranFuture)
	}
	// Running again must not re-run future upgrade.
	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("restart after future upgrade failed: %v", err)
	}
	if ranFuture != 1 {
		t.Fatalf("expected future upgrade not to re-run, got %d", ranFuture)
	}

	var upgradeRowCount int
	if err := db.Get(&upgradeRowCount, "SELECT count(*) FROM migrations WHERE kind = 'upgrade'"); err != nil {
		t.Fatal(err)
	}
	if upgradeRowCount != 1 {
		t.Fatalf("expected exactly 1 upgrade watermark row, got %d", upgradeRowCount)
	}
}

func TestSchemaOnlyFreshInstallThenFirstUpgrade(t *testing.T) {
	db := setupMigrateTestState(t)

	ranSchema := 0
	RegisterSchema(&SeqInfo{Seq: "20260101", Description: "users", Ext: "go", Instance: testDBMigration{table: "users", ran: &ranSchema}})
	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("fresh install Up failed: %v", err)
	}

	var upgradeRowCount int
	if err := db.Get(&upgradeRowCount, "SELECT count(*) FROM migrations WHERE kind = 'upgrade'"); err != nil {
		t.Fatal(err)
	}
	if upgradeRowCount != 0 {
		t.Fatalf("expected 0 upgrade rows when no upgrades exist, got %d", upgradeRowCount)
	}

	// First upgrade added later
	ranUpgrade1 := 0
	RegisterUpgrade(&SeqInfo{Seq: "20260105", Description: "users_add_phone", Ext: "go", Instance: testDBMigration{table: "u1", ran: &ranUpgrade1}})
	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("first upgrade Up failed: %v", err)
	}
	if ranUpgrade1 != 1 {
		t.Fatalf("expected first upgrade to run once, got %d", ranUpgrade1)
	}

	// Second upgrade updates the single watermark row in-place
	ranUpgrade2 := 0
	RegisterUpgrade(&SeqInfo{Seq: "20260106", Description: "users_add_avatar", Ext: "go", Instance: testDBMigration{table: "u2", ran: &ranUpgrade2}})
	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("second upgrade Up failed: %v", err)
	}
	if ranUpgrade1 != 1 || ranUpgrade2 != 1 {
		t.Fatalf("expected ranUpgrade1=1 ranUpgrade2=1, got %d %d", ranUpgrade1, ranUpgrade2)
	}

	if err := db.Get(&upgradeRowCount, "SELECT count(*) FROM migrations WHERE kind = 'upgrade'"); err != nil {
		t.Fatal(err)
	}
	if upgradeRowCount != 1 {
		t.Fatalf("expected exactly 1 upgrade watermark row, got %d", upgradeRowCount)
	}

	// Deleting old upgrade files does not break Current or Down
	GoMigrationList = GoMigrationList[:1] // keep only schema
	schemas := NewCurrentOpt(db).GetMigrationList()
	if len(schemas) != 1 || schemas[0].Seq != "20260101" {
		t.Fatalf("expected only schema in CurrentOpt, got %+v", schemas)
	}
	if err := NewDownOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("Down failed after removing upgrade registrations: %v", err)
	}
	if err := db.Get(&upgradeRowCount, "SELECT count(*) FROM migrations WHERE kind = 'upgrade'"); err != nil {
		t.Fatal(err)
	}
	if upgradeRowCount != 0 {
		t.Fatalf("expected upgrade watermark cleared after full Down, got %d", upgradeRowCount)
	}
}

func TestLegacyMigrationsTableAutoAddsKindColumn(t *testing.T) {
	db := setupMigrateTestState(t)

	// Simulate legacy migrations table without kind column
	_, err := db.Exec(`CREATE TABLE migrations (
		seq varchar(14) UNIQUE NOT NULL,
		description varchar(100) NOT NULL default '',
		ext varchar(100) NOT NULL default 'sql'
	)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO migrations(seq, description, ext) VALUES('20260102', 'legacy_table', 'go')`)
	if err != nil {
		t.Fatal(err)
	}

	ranOld, ranNewUpgrade, ranNewSchema := 0, 0, 0
	RegisterUpgrade(&SeqInfo{Seq: "20260101", Description: "very_old_upgrade", Ext: "go", Instance: testDBMigration{table: "u_old", ran: &ranOld}})
	RegisterUpgrade(&SeqInfo{Seq: "20260103", Description: "new_upgrade", Ext: "go", Instance: testDBMigration{table: "u_new", ran: &ranNewUpgrade}})
	RegisterSchema(&SeqInfo{Seq: "20260104", Description: "new_schema", Ext: "go", Instance: testDBMigration{table: "s_new", ran: &ranNewSchema}})

	if err := NewUpOpt(db, "go", "", 0).Run(); err != nil {
		t.Fatalf("Up on legacy table failed: %v", err)
	}
	if ranOld != 0 || ranNewUpgrade != 1 || ranNewSchema != 1 {
		t.Fatalf("expected ranOld=0 ranNewUpgrade=1 ranNewSchema=1, got %d %d %d", ranOld, ranNewUpgrade, ranNewSchema)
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

func TestGenerateOpt(t *testing.T) {
	_ = setupMigrateTestState(t)

	schemaDir := filepath.Join(t.TempDir(), "schema")
	if err := NewGenerateOpt("api_token", "go", schemaDir).Run(); err != nil {
		t.Fatalf("generate schema failed: %v", err)
	}
	entries, err := os.ReadDir(schemaDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 generated schema file, got %d (err=%v)", len(entries), err)
	}
	content, err := os.ReadFile(filepath.Join(schemaDir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	if !strings.Contains(text, "package schema") ||
		!strings.Contains(text, "type ApiTokenInstance struct") ||
		!strings.Contains(text, "migrate.RegisterSchema") ||
		strings.Contains(text, "AlterOpertion") {
		t.Fatalf("unexpected generated schema template:\n%s", text)
	}

	upgradeDir := filepath.Join(t.TempDir(), "upgrade")
	if err := NewGenerateOptWithKind("license_add_model", "go", upgradeDir, KindUpgrade).Run(); err != nil {
		t.Fatalf("generate upgrade failed: %v", err)
	}
	uEntries, err := os.ReadDir(upgradeDir)
	if err != nil || len(uEntries) != 1 {
		t.Fatalf("expected 1 generated upgrade file, got %d (err=%v)", len(uEntries), err)
	}
	uContent, err := os.ReadFile(filepath.Join(upgradeDir, uEntries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	uText := string(uContent)
	if !strings.Contains(uText, "package upgrade") ||
		!strings.Contains(uText, "type LicenseAddModelInstance struct") ||
		!strings.Contains(uText, "migrate.RegisterUpgrade") ||
		strings.Contains(uText, "AlterOpertion") {
		t.Fatalf("unexpected generated upgrade template:\n%s", uText)
	}

	if err := NewGenerateOptWithKind("bad", "go", upgradeDir, "invalid").Run(); err == nil {
		t.Fatalf("expected error for invalid kind")
	}
}
