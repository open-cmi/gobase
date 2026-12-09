package migrator

import (
	"fmt"

	"github.com/jmoiron/sqlx"
)

// DownOpt rolls back KindSchema migrations for full database cleanup in development environments only.
// Upgrades are forward-only (use Up only); do NOT use Down in production.
type DownOpt struct {
	DB       *sqlx.DB
	Format   string
	Input    string
	Count    int
	Migrator *Migrator
}

func NewDownOpt(db *sqlx.DB, format string, input string, count int, m *Migrator) *DownOpt {
	return &DownOpt{
		DB:       db,
		Input:    input,
		Format:   format,
		Count:    count,
		Migrator: m,
	}
}

// Run executes the down operation (dev-only full DB cleanup; do NOT use in production).
func (o *DownOpt) Run() error {
	release, err := acquireMigrateLock(o.Migrator, o.DB)
	if err != nil {
		return err
	}
	defer release()

	db := o.DB
	co := &CurrentOpt{
		DB:       db,
		Migrator: o.Migrator,
	}
	migrations, err := co.getMigrationListWithError()
	if err != nil {
		return err
	}
	if len(migrations) == 0 {
		fmt.Printf("no migration to down\n")
		return nil
	}

	count := o.Count
	if count == 0 {
		count = len(migrations)
	}

	for idx := len(migrations) - 1; idx >= 0 && count > 0; idx-- {
		m := migrations[idx]
		fmt.Printf("start to down migrate: %s %s\n", m.Seq, m.Description)

		recordFn := func(exec sqlx.Execer) error {
			dbexec := db.Rebind("DELETE FROM migrations WHERE seq = ?")
			_, execErr := exec.Exec(dbexec, m.Seq)
			return execErr
		}

		switch m.Ext {
		case "sql":
			err = execSQLMigrateWithTx(db, o.Input, &m, "down", recordFn)
		case "go":
			if err = ExecGoMigrate(db, &m, "down"); err == nil {
				err = recordFn(db)
			}
		default:
			err = fmt.Errorf("unsupported migration ext: %s", m.Ext)
		}

		if err != nil {
			fmt.Printf("migrate down failed: %s\n", err.Error())
			return err
		}
		fmt.Printf("successfully!!\n")
		count--
	}

	// If all schema migrations were rolled back, also clear the upgrade watermark.
	if o.Count == 0 || o.Count >= len(migrations) {
		deleteSQL := db.Rebind("DELETE FROM migrations WHERE kind = ?")
		if _, err = db.Exec(deleteSQL, KindUpgrade); err != nil {
			fmt.Printf("clear upgrade watermark failed: %s\n", err.Error())
			return err
		}
	}

	return nil
}
