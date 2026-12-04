package migrate

import (
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/open-cmi/gobase/essential/logger"
)

// UpOpt up operation
type UpOpt struct {
	DB     *sqlx.DB
	Input  string
	Format string
	Count  int
}

func NewUpOpt(db *sqlx.DB, format string, input string, count int) *UpOpt {
	return &UpOpt{
		DB:     db,
		Input:  input,
		Format: format,
		Count:  count,
	}
}

// Run up operation run
func (o *UpOpt) Run() error {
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
		DB: o.DB,
	}
	migrations, err := co.getMigrationListWithError()
	if err != nil {
		return err
	}

	applied := make(map[string]bool, len(migrations))
	for _, m := range migrations {
		applied[m.Seq] = true
	}

	lo := &ListOpt{}
	filelist := lo.GetMigrationList()

	limit := o.Count
	if limit <= 0 {
		limit = len(filelist)
	}

	ran := 0
	for idx := 0; idx < len(filelist) && ran < limit; idx++ {
		fl := filelist[idx]
		if fl.Ignore || applied[fl.Seq] {
			continue
		}
		logger.Debugf("start to up migrate: %s %s\n", fl.Seq, fl.Description)

		recordFn := func(exec sqlx.Execer) error {
			if fl.AlterOpertion {
				return nil
			}
			dbexec := db.Rebind("INSERT INTO migrations(seq, description, ext) VALUES(?, ?, ?)")
			_, execErr := exec.Exec(dbexec, fl.Seq, fl.Description, fl.Ext)
			return execErr
		}

		switch fl.Ext {
		case "sql":
			err = execSQLMigrateWithTx(db, &fl, "up", recordFn)
		case "go":
			if err = ExecGoMigrate(db, &fl, "up"); err == nil {
				err = recordFn(db)
			}
		default:
			err = fmt.Errorf("unsupported migration ext: %s", fl.Ext)
		}

		if err != nil {
			logger.Errorf("migrate %s %s failed, error: %s\n", fl.Seq, fl.Description, err.Error())
			return err
		}

		logger.Debugf("successfully!!\n")
		ran++
	}
	return nil
}
