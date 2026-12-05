package migrate

import (
	"fmt"

	"github.com/jmoiron/sqlx"
)

// DownOpt down operation
type DownOpt struct {
	DB     *sqlx.DB
	Format string
	Input  string
	Count  int
}

func NewDownOpt(db *sqlx.DB, format string, input string, count int) *DownOpt {
	return &DownOpt{
		DB:     db,
		Input:  input,
		Format: format,
		Count:  count,
	}
}

// Run down operation
func (o *DownOpt) Run() error {
	if o.Format == "" || o.Format == "go" {
		SetMigrateMode("go")
	} else {
		SetMigrateMode("sql")
		if o.Input != "" {
			SetMigrateDir(o.Input)
		}
	}

	release, err := acquireMigrateLock(o.DB)
	if err != nil {
		return err
	}
	defer release()

	db := o.DB
	co := &CurrentOpt{
		DB: db,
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
			err = execSQLMigrateWithTx(db, &m, "down", recordFn)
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
