package migrator

import (
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// CurrentOpt get current migration
type CurrentOpt struct {
	DB       *sqlx.DB
	Migrator *Migrator
}

func NewCurrentOpt(db *sqlx.DB, m *Migrator) *CurrentOpt {
	return &CurrentOpt{
		DB:       db,
		Migrator: m,
	}
}

func ensureMigrationsTable(db *sqlx.DB) error {
	if db == nil {
		return errors.New("database is nil")
	}
	initSQL := `CREATE TABLE IF NOT EXISTS migrations (
		seq varchar(14) UNIQUE NOT NULL,
		description varchar(100) NOT NULL default '',
		ext varchar(100) NOT NULL default 'sql',
		kind varchar(32) NOT NULL default 'schema'
	)`
	if _, err := db.Exec(initSQL); err != nil {
		return err
	}
	// Auto-upgrade legacy migrations tables that lack the kind column.
	rows, err := db.Query(`SELECT kind FROM migrations LIMIT 1`)
	if err == nil {
		_ = rows.Close()
		return nil
	}
	_, err = db.Exec(`ALTER TABLE migrations ADD COLUMN kind varchar(32) NOT NULL DEFAULT 'schema'`)
	return err
}

func (o *CurrentOpt) getAllMigrationsWithError() (schemas []SeqInfo, upgrade *SeqInfo, latestSeq string, err error) {
	if err = ensureMigrationsTable(o.DB); err != nil {
		return nil, nil, "", err
	}

	dbquery := `SELECT seq, description, ext, kind FROM migrations ORDER BY seq ASC`
	r, err := o.DB.Query(dbquery)
	if err != nil {
		return nil, nil, "", err
	}
	defer r.Close()

	for r.Next() {
		var row SeqInfo
		if err = r.Scan(&row.Seq, &row.Description, &row.Ext, &row.Kind); err != nil {
			return nil, nil, "", err
		}
		if row.Seq > latestSeq {
			latestSeq = row.Seq
		}
		if row.Kind == KindUpgrade {
			u := row
			upgrade = &u
			continue
		}
		row.Kind = KindSchema
		if row.Ext == "go" {
			if o.Migrator != nil {
				row.Instance = o.Migrator.GetInstanceFromSeq(row.Seq)
			}
			if row.Instance == nil {
				fmt.Printf("\033[1;31;40mWarning\033[0m seq %s's Ext is go, but it's instance is not found\n", row.Seq)
			}
		}
		schemas = append(schemas, row)
	}
	if err = r.Err(); err != nil {
		return nil, nil, "", err
	}
	return schemas, upgrade, latestSeq, nil
}

func (o *CurrentOpt) getMigrationListWithError() ([]SeqInfo, error) {
	schemas, _, _, err := o.getAllMigrationsWithError()
	return schemas, err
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
	schemas, upgrade, _, err := o.getAllMigrationsWithError()
	if err != nil {
		return err
	}
	if len(schemas) == 0 && upgrade == nil {
		fmt.Printf("no migrations\n")
		return nil
	}
	for _, m := range schemas {
		fmt.Printf("%s %s %s\n", m.Seq, m.Description, m.Ext)
	}
	if upgrade != nil {
		fmt.Printf("upgrade watermark: %s %s %s\n", upgrade.Seq, upgrade.Description, upgrade.Ext)
	}
	return nil
}
