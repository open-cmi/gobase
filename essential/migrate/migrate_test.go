package migrate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/open-cmi/gobase/pkg/migrator"
)

func resetRegistryForTest(t *testing.T) {
	t.Helper()
	regMu.Lock()
	origOrder := regOrder
	origMap := regMap
	regOrder = nil
	regMap = make(map[string]*RegisteredMigrator)
	regMu.Unlock()

	t.Cleanup(func() {
		regMu.Lock()
		regOrder = origOrder
		regMap = origMap
		regMu.Unlock()
	})
}

func TestRegisterAndResolveMigrators(t *testing.T) {
	resetRegistryForTest(t)

	m1 := migrator.New()
	m2 := migrator.New()

	RegisterMigrator("sqldb", m1, func() (*sqlx.DB, func(), error) { return nil, nil, nil })
	RegisterMigrator("cfgstore", m2, func() (*sqlx.DB, func(), error) { return nil, nil, nil })

	if rm, ok := GetMigrator("cfgstore"); !ok || rm.Migrator != m2 {
		t.Fatalf("expected cfgstore migrator to be registered")
	}

	all := Migrators()
	if len(all) != 2 || all[0].Name != "sqldb" || all[1].Name != "cfgstore" {
		t.Fatalf("unexpected migrator order: %+v", all)
	}

	resolvedAll, err := ResolveMigrators("")
	if err != nil || len(resolvedAll) != 2 {
		t.Fatalf("ResolveMigrators('') = %d, err=%v", len(resolvedAll), err)
	}

	resolvedNamed, err := ResolveMigrators("cfgstore")
	if err != nil || len(resolvedNamed) != 1 || resolvedNamed[0].Name != "cfgstore" {
		t.Fatalf("ResolveMigrators('cfgstore') = %+v, err=%v", resolvedNamed, err)
	}

	if _, err := ResolveMigrators("missing"); err == nil {
		t.Fatalf("expected error for unknown migrator")
	}
}

func TestNewGenerateOpt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "schema")
	if err := NewGenerateOpt("api_token", "go", dir).Run(); err != nil {
		t.Fatalf("NewGenerateOpt failed: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 generated file, got %d (err=%v)", len(entries), err)
	}
}
