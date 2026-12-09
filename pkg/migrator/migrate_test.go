package migrator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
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

func newTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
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
	db := newTestDB(t)
	m := New()

	ran2 := 0
	m.RegisterSchema(&SeqInfo{Seq: "20260102", Description: "second", Ext: "go", Instance: testScript{table: "t2", ran: &ran2}})
	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatalf("initial Up failed: %v", err)
	}
	if ran2 != 1 || !tableExists(t, db, "t2") {
		t.Fatalf("expected t2 to be created once, ran2=%d", ran2)
	}

	// Register an older seq (20260101 <= latest 20260102) and a newer seq (20260103 > latest)
	ran1, ran3 := 0, 0
	m.RegisterSchema(&SeqInfo{Seq: "20260101", Description: "first", Ext: "go", Instance: testScript{table: "t1", ran: &ran1}})
	m.RegisterSchema(&SeqInfo{Seq: "20260103", Description: "third", Ext: "go", Instance: testScript{table: "t3", ran: &ran3}})

	if err := m.Up(db, "go", "", 0); err != nil {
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
	db := newTestDB(t)
	m := New()

	ranSchema, ranUpgradeOld, ranUpgradeNew := 0, 0, 0
	m.RegisterSchema(&SeqInfo{Seq: "20260102", Description: "base_table", Ext: "go", Instance: testScript{table: "base_table", ran: &ranSchema}})
	m.RegisterUpgrade(&SeqInfo{Seq: "20260101", Description: "old_alter", Ext: "go", Instance: testScript{table: "u_old", ran: &ranUpgradeOld}})
	m.RegisterUpgrade(&SeqInfo{Seq: "20260105", Description: "new_alter", Ext: "go", Instance: testScript{table: "u_new", ran: &ranUpgradeNew}})

	// Fresh install: only schema runs, upgrades are skipped and watermark advances to 20260105.
	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatalf("fresh install Up failed: %v", err)
	}
	if ranSchema != 1 || ranUpgradeOld != 0 || ranUpgradeNew != 0 {
		t.Fatalf("expected only schema to run on fresh install, got schema=%d old=%d new=%d", ranSchema, ranUpgradeOld, ranUpgradeNew)
	}

	// Subsequent restart: nothing should run.
	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatalf("second Up failed: %v", err)
	}
	if ranSchema != 1 || ranUpgradeOld != 0 || ranUpgradeNew != 0 {
		t.Fatalf("expected no re-runs on restart, got schema=%d old=%d new=%d", ranSchema, ranUpgradeOld, ranUpgradeNew)
	}

	// Future upgrade (> 20260105) runs once and updates watermark in-place.
	ranFuture := 0
	m.RegisterUpgrade(&SeqInfo{Seq: "20260110", Description: "future_alter", Ext: "go", Instance: testScript{table: "u_future", ran: &ranFuture}})
	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatalf("future upgrade Up failed: %v", err)
	}
	if ranFuture != 1 {
		t.Fatalf("expected future upgrade to run once, got %d", ranFuture)
	}
	// Running again must not re-run future upgrade.
	if err := m.Up(db, "go", "", 0); err != nil {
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
	db := newTestDB(t)
	m := New()

	ranSchema := 0
	schemaSeq := SeqInfo{Seq: "20260101", Description: "users", Ext: "go", Instance: testScript{table: "users", ran: &ranSchema}}
	m.RegisterSchema(&schemaSeq)
	if err := m.Up(db, "go", "", 0); err != nil {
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
	m.RegisterUpgrade(&SeqInfo{Seq: "20260105", Description: "users_add_phone", Ext: "go", Instance: testScript{table: "u1", ran: &ranUpgrade1}})
	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatalf("first upgrade Up failed: %v", err)
	}
	if ranUpgrade1 != 1 {
		t.Fatalf("expected first upgrade to run once, got %d", ranUpgrade1)
	}

	// Second upgrade updates the single watermark row in-place
	ranUpgrade2 := 0
	m.RegisterUpgrade(&SeqInfo{Seq: "20260106", Description: "users_add_avatar", Ext: "go", Instance: testScript{table: "u2", ran: &ranUpgrade2}})
	if err := m.Up(db, "go", "", 0); err != nil {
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
	m2 := New()
	m2.RegisterSchema(&schemaSeq)
	schemas := m2.NewCurrentOpt(db).GetMigrationList()
	if len(schemas) != 1 || schemas[0].Seq != "20260101" {
		t.Fatalf("expected only schema in CurrentOpt, got %+v", schemas)
	}
	if err := m2.Down(db, "go", "", 0); err != nil {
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
	db := newTestDB(t)
	m := New()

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
	m.RegisterUpgrade(&SeqInfo{Seq: "20260101", Description: "very_old_upgrade", Ext: "go", Instance: testScript{table: "u_old", ran: &ranOld}})
	m.RegisterUpgrade(&SeqInfo{Seq: "20260103", Description: "new_upgrade", Ext: "go", Instance: testScript{table: "u_new", ran: &ranNewUpgrade}})
	m.RegisterSchema(&SeqInfo{Seq: "20260104", Description: "new_schema", Ext: "go", Instance: testScript{table: "s_new", ran: &ranNewSchema}})

	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatalf("Up on legacy table failed: %v", err)
	}
	if ranOld != 0 || ranNewUpgrade != 1 || ranNewSchema != 1 {
		t.Fatalf("expected ranOld=0 ranNewUpgrade=1 ranNewSchema=1, got %d %d %d", ranOld, ranNewUpgrade, ranNewSchema)
	}
}

func TestSQLMigrationAtomicity(t *testing.T) {
	db := newTestDB(t)
	m := New()
	dir := t.TempDir()

	badSQL := "CREATE TABLE sql_rollback (id INTEGER PRIMARY KEY); INVALID SQL SYNTAX;"
	if err := os.WriteFile(filepath.Join(dir, "20260101_bad.up.sql"), []byte(badSQL), 0644); err != nil {
		t.Fatal(err)
	}
	if err := m.Up(db, "sql", dir, 0); err == nil {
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
	if err := m.Up(db, "sql", dir, 0); err != nil {
		t.Fatalf("expected valid SQL migration to succeed, got %v", err)
	}
	if !tableExists(t, db, "sql_ok") {
		t.Fatalf("expected sql_ok table to exist")
	}
}

func TestExplicitTableAndClosedDBError(t *testing.T) {
	db := newTestDB(t)
	m := New()
	_ = db.Close()

	if err := m.Up(db, "go", "", 0); err == nil {
		t.Fatalf("expected error when running UpOpt on closed DB")
	}
}

func TestRegisterDuplicateSeqPanics(t *testing.T) {
	m := New()
	m.Register(&SeqInfo{Seq: "20260101", Description: "a", Ext: "go", Instance: testScript{table: "a"}})

	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("expected panic on duplicate seq registration")
		}
	}()
	m.Register(&SeqInfo{Seq: "20260101", Description: "b", Ext: "go", Instance: testScript{table: "b"}})
}

func TestDownPreservesDefaultCountZero(t *testing.T) {
	db := newTestDB(t)
	m := New()
	m.Register(&SeqInfo{Seq: "20260101", Description: "t1", Ext: "go", Instance: testScript{table: "t1"}})
	m.Register(&SeqInfo{Seq: "20260102", Description: "t2", Ext: "go", Instance: testScript{table: "t2"}})

	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatal(err)
	}

	// Count=1 rolls back only 1
	if err := m.Down(db, "go", "", 1); err != nil {
		t.Fatal(err)
	}
	if !tableExists(t, db, "t1") || tableExists(t, db, "t2") {
		t.Fatalf("expected t1 to remain and t2 to be dropped")
	}

	// Count=0 rolls back all remaining
	if err := m.Down(db, "go", "", 0); err != nil {
		t.Fatal(err)
	}
	if tableExists(t, db, "t1") {
		t.Fatalf("expected t1 to be dropped when Count=0")
	}
}

func TestGenerateOpt(t *testing.T) {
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
		!strings.Contains(text, "sqldb.RegisterSchema") ||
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
		!strings.Contains(uText, "sqldb.RegisterUpgrade") ||
		strings.Contains(uText, "AlterOpertion") {
		t.Fatalf("unexpected generated upgrade template:\n%s", uText)
	}

	if err := NewGenerateOptWithKind("bad", "go", upgradeDir, "invalid").Run(); err == nil {
		t.Fatalf("expected error for invalid kind")
	}
}

func TestMultipleMigratorsIsolated(t *testing.T) {
	db1 := newTestDB(t)
	db2 := newTestDB(t)

	m1 := New()
	m2 := New()

	// Both migrators can register the exact same Seq independently without panicking.
	ran1, ran2 := 0, 0
	m1.RegisterSchema(&SeqInfo{Seq: "20260101", Description: "db1_users", Ext: "go", Instance: testScript{table: "db1_users", ran: &ran1}})
	m2.RegisterSchema(&SeqInfo{Seq: "20260101", Description: "db2_orders", Ext: "go", Instance: testScript{table: "db2_orders", ran: &ran2}})

	if list1 := m1.NewListOpt("go", "").GetMigrationList(); len(list1) != 1 || list1[0].Description != "db1_users" {
		t.Fatalf("unexpected m1 list: %+v", list1)
	}
	if list2 := m2.NewListOpt("go", "").GetMigrationList(); len(list2) != 1 || list2[0].Description != "db2_orders" {
		t.Fatalf("unexpected m2 list: %+v", list2)
	}

	if err := m1.Up(db1, "go", "", 0); err != nil {
		t.Fatalf("m1 Up failed: %v", err)
	}
	if err := m2.Up(db2, "go", "", 0); err != nil {
		t.Fatalf("m2 Up failed: %v", err)
	}

	if ran1 != 1 || ran2 != 1 {
		t.Fatalf("expected ran1=1 ran2=1, got %d %d", ran1, ran2)
	}
	if !tableExists(t, db1, "db1_users") || tableExists(t, db1, "db2_orders") {
		t.Fatalf("db1 tables polluted by m2")
	}
	if !tableExists(t, db2, "db2_orders") || tableExists(t, db2, "db1_users") {
		t.Fatalf("db2 tables polluted by m1")
	}

	cur1 := m1.NewCurrentOpt(db1).GetMigrationList()
	cur2 := m2.NewCurrentOpt(db2).GetMigrationList()
	if len(cur1) != 1 || cur1[0].Description != "db1_users" {
		t.Fatalf("unexpected db1 current: %+v", cur1)
	}
	if len(cur2) != 1 || cur2[0].Description != "db2_orders" {
		t.Fatalf("unexpected db2 current: %+v", cur2)
	}

	if err := m1.Down(db1, "go", "", 0); err != nil {
		t.Fatalf("m1 Down failed: %v", err)
	}
	if tableExists(t, db1, "db1_users") {
		t.Fatalf("expected db1_users dropped after m1 Down")
	}
	if !tableExists(t, db2, "db2_orders") {
		t.Fatalf("expected db2_orders unaffected by m1 Down")
	}
}

type dropTableScript struct {
	table string
}

func (s dropTableScript) Up(db *sqlx.DB) error {
	_, err := db.Exec("DROP TABLE IF EXISTS " + s.table)
	return err
}

func (s dropTableScript) Down(db *sqlx.DB) error {
	return nil
}

func TestUpgradePruneSeqsRemovesSchemaRecords(t *testing.T) {
	db := newTestDB(t)
	m1 := New()
	m1.RegisterSchema(&SeqInfo{Seq: "20260101", Description: "t1", Ext: "go", Instance: testScript{table: "t1"}})
	m1.RegisterSchema(&SeqInfo{Seq: "20260102", Description: "t2", Ext: "go", Instance: testScript{table: "t2"}})

	if err := m1.Up(db, "go", "", 0); err != nil {
		t.Fatalf("initial Up failed: %v", err)
	}
	if !tableExists(t, db, "t1") || !tableExists(t, db, "t2") {
		t.Fatalf("expected both t1 and t2 to exist")
	}

	// Remove 20260101 schema registration and add upgrade with PruneSeqs.
	m2 := New()
	m2.RegisterSchema(&SeqInfo{Seq: "20260102", Description: "t2", Ext: "go", Instance: testScript{table: "t2"}})
	m2.RegisterUpgrade(&SeqInfo{
		Seq:         "20260110",
		Description: "drop_t1",
		Ext:         "go",
		Instance:    dropTableScript{table: "t1"},
		PruneSeqs:   []string{"20260101", "nonexistent", ""},
	})

	if err := m2.Up(db, "go", "", 0); err != nil {
		t.Fatalf("upgrade Up failed: %v", err)
	}
	if tableExists(t, db, "t1") {
		t.Fatalf("expected t1 to be dropped")
	}
	if !tableExists(t, db, "t2") {
		t.Fatalf("expected t2 to remain")
	}

	schemas := m2.NewCurrentOpt(db).GetMigrationList()
	if len(schemas) != 1 || schemas[0].Seq != "20260102" {
		t.Fatalf("expected only 20260102 in schema migrations, got %+v", schemas)
	}

	var upgradeSeq string
	if err := db.Get(&upgradeSeq, "SELECT seq FROM migrations WHERE kind = 'upgrade'"); err != nil {
		t.Fatalf("expected upgrade watermark row: %v", err)
	}
	if upgradeSeq != "20260110" {
		t.Fatalf("expected upgrade watermark 20260110, got %s", upgradeSeq)
	}

	// Down should succeed cleanly without failing on removed 20260101.
	if err := m2.Down(db, "go", "", 0); err != nil {
		t.Fatalf("Down failed: %v", err)
	}
	if tableExists(t, db, "t2") {
		t.Fatalf("expected t2 to be dropped on Down")
	}
	var totalRows int
	if err := db.Get(&totalRows, "SELECT count(*) FROM migrations"); err != nil {
		t.Fatal(err)
	}
	if totalRows != 0 {
		t.Fatalf("expected migrations table to be empty after Down, got %d rows", totalRows)
	}
}

func TestUpgradePruneSeqsOnlySchemaKeepsNonFreshState(t *testing.T) {
	db := newTestDB(t)
	m1 := New()
	m1.RegisterSchema(&SeqInfo{Seq: "20260101", Description: "t1", Ext: "go", Instance: testScript{table: "t1"}})
	if err := m1.Up(db, "go", "", 0); err != nil {
		t.Fatalf("initial Up failed: %v", err)
	}

	m2 := New()
	ranUpgrade := 0
	m2.RegisterUpgrade(&SeqInfo{
		Seq:         "20260110",
		Description: "drop_t1",
		Ext:         "go",
		Instance:    testScript{table: "u_marker", ran: &ranUpgrade},
		PruneSeqs:   []string{"20260101"},
	})
	if err := m2.Up(db, "go", "", 0); err != nil {
		t.Fatalf("upgrade Up failed: %v", err)
	}
	if ranUpgrade != 1 {
		t.Fatalf("expected upgrade to run once, got %d", ranUpgrade)
	}

	var schemaCount int
	if err := db.Get(&schemaCount, "SELECT count(*) FROM migrations WHERE kind = 'schema'"); err != nil {
		t.Fatal(err)
	}
	if schemaCount != 0 {
		t.Fatalf("expected 0 schema rows after pruning, got %d", schemaCount)
	}

	// Subsequent Up must not treat DB as fresh install or re-run 20260110, and must skip older schema 20260105.
	ranOlderSchema := 0
	m2.RegisterSchema(&SeqInfo{Seq: "20260105", Description: "older_schema", Ext: "go", Instance: testScript{table: "t_old", ran: &ranOlderSchema}})
	if err := m2.Up(db, "go", "", 0); err != nil {
		t.Fatalf("subsequent Up failed: %v", err)
	}
	if ranUpgrade != 1 || ranOlderSchema != 0 {
		t.Fatalf("expected ranUpgrade=1 ranOlderSchema=0, got %d %d", ranUpgrade, ranOlderSchema)
	}
}

func TestUpgradePruneSeqsProtectsUpgradeWatermark(t *testing.T) {
	db := newTestDB(t)
	m := New()
	m.RegisterSchema(&SeqInfo{Seq: "20260101", Description: "t1", Ext: "go", Instance: testScript{table: "t1"}})
	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatal(err)
	}

	m.RegisterUpgrade(&SeqInfo{
		Seq:         "20260105",
		Description: "u1",
		Ext:         "go",
		Instance:    testScript{table: "u1"},
	})
	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatal(err)
	}

	// Even if PruneSeqs lists the previous upgrade seq or its own seq, kind='upgrade' row must not be deleted.
	m.RegisterUpgrade(&SeqInfo{
		Seq:         "20260110",
		Description: "u2",
		Ext:         "go",
		Instance:    testScript{table: "u2"},
		PruneSeqs:   []string{"20260105", "20260110"},
	})
	if err := m.Up(db, "go", "", 0); err != nil {
		t.Fatal(err)
	}

	var upgradeSeq string
	if err := db.Get(&upgradeSeq, "SELECT seq FROM migrations WHERE kind = 'upgrade'"); err != nil {
		t.Fatalf("expected upgrade watermark row to remain: %v", err)
	}
	if upgradeSeq != "20260110" {
		t.Fatalf("expected upgrade watermark 20260110, got %s", upgradeSeq)
	}
}
