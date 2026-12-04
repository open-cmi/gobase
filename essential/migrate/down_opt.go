package migrate

import (
	"github.com/jmoiron/sqlx"
	"github.com/open-cmi/gobase/essential/logger"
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
		Format: format,
		Input:  input,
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

	db := o.DB
	co := &CurrentOpt{
		DB: db,
	}
	migrations := co.GetMigrationList()
	if len(migrations) == 0 {
		logger.Debugf("no migration to down\n")
		return nil
	}

	if o.Count == 0 {
		o.Count = len(migrations)
	}

	for idx := len(migrations) - 1; idx >= 0 && o.Count > 0; idx-- {
		m := migrations[idx]
		logger.Debugf("start to down migrate: %s %s\n", m.Seq, m.Description)

		var err error
		switch m.Ext {
		case "sql":
			err = ExecSQLMigrate(db, &m, "down")
		case "go":
			err = ExecGoMigrate(db, &m, "down")
		}

		if err == nil {
			dbexec := db.Rebind("DELETE FROM migrations WHERE seq = ?")
			_, err = db.Exec(dbexec, m.Seq)
			if err != nil {
				logger.Errorf("delete migrations failed: %s\n", err.Error())
				return err
			}
			logger.Debugf("successfully!!\n")
		} else {
			logger.Errorf("migrate down failed: %s\n", err.Error())
			return err
		}
		o.Count--
	}

	return nil
}
