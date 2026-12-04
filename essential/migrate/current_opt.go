package migrate

import (
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// CurrentOpt get current migration
type CurrentOpt struct {
	DB *sqlx.DB
}

func NewCurrentOpt(db *sqlx.DB) *CurrentOpt {
	return &CurrentOpt{
		DB: db,
	}
}

// GetInstanceFromSeq get instance from seq
func GetInstanceFromSeq(seq string) DBMigration {
	for _, ins := range GoMigrationList {
		if ins.Seq == seq {
			return ins.Instance
		}
	}
	return nil
}

func ensureMigrationsTable(db *sqlx.DB) error {
	if db == nil {
		return errors.New("database is nil")
	}
	initSQL := `CREATE TABLE IF NOT EXISTS migrations (
		seq varchar(14) UNIQUE NOT NULL,
		description varchar(100) NOT NULL default '',
		ext varchar(100) NOT NULL default 'sql'
	)`
	_, err := db.Exec(initSQL)
	return err
}

func (o *CurrentOpt) getMigrationListWithError() ([]SeqInfo, error) {
	if err := ensureMigrationsTable(o.DB); err != nil {
		return nil, err
	}

	dbquery := `select seq, description, ext from migrations order by seq asc`
	r, err := o.DB.Query(dbquery)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	var migrations []SeqInfo
	for r.Next() {
		var row SeqInfo
		if err := r.Scan(&row.Seq, &row.Description, &row.Ext); err != nil {
			return nil, err
		}
		if row.Ext == "go" {
			row.Instance = GetInstanceFromSeq(row.Seq)
			if row.Instance == nil {
				fmt.Printf("\033[1;31;40mWarning\033[0m seq %s's Ext is go, but it's instance is not found\n", row.Seq)
			}
		}
		migrations = append(migrations, row)
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	return migrations, nil
}

// GetMigrationList get migration list
func (o *CurrentOpt) GetMigrationList() (migrations []SeqInfo) {
	list, err := o.getMigrationListWithError()
	if err != nil {
		fmt.Printf("get migrations failed: %s\n", err.Error())
		return nil
	}
	return list
}

// Run run
func (o *CurrentOpt) Run() error {
	migrations, err := o.getMigrationListWithError()
	if err != nil {
		return err
	}
	if len(migrations) == 0 {
		fmt.Printf("no migrations\n")
		return nil
	}
	for _, m := range migrations {
		fmt.Printf("%s %s %s\n", m.Seq, m.Description, m.Ext)
	}
	return nil
}
