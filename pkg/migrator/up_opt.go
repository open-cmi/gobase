package migrator

import (
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

// UpOpt up operation
type UpOpt struct {
	DB       *sqlx.DB
	Input    string
	Format   string
	Count    int
	Migrator *Migrator
}

func NewUpOpt(db *sqlx.DB, format string, input string, count int, m *Migrator) *UpOpt {
	return &UpOpt{
		DB:       db,
		Input:    input,
		Format:   format,
		Count:    count,
		Migrator: m,
	}
}

// Run up operation run
func (o *UpOpt) Run() error {
	release, err := acquireMigrateLock(o.Migrator, o.DB)
	if err != nil {
		return err
	}
	defer release()

	db := o.DB
	co := &CurrentOpt{
		DB:       o.DB,
		Migrator: o.Migrator,
	}
	schemas, upgradeRow, latestSeq, err := co.getAllMigrationsWithError()
	if err != nil {
		return err
	}
	isFreshInstall := len(schemas) == 0 && upgradeRow == nil

	lo := &ListOpt{
		Input:    o.Input,
		Format:   o.Format,
		Migrator: o.Migrator,
	}
	filelist := lo.GetMigrationList()
	if len(filelist) == 0 {
		fmt.Printf("no migration to up\n")
		return nil
	}

	limit := o.Count
	if limit <= 0 {
		limit = len(filelist)
	}

	ran := 0
	var lastSkippedUpgrade *SeqInfo
	maxRanSchemaSeq := ""

	for idx := 0; idx < len(filelist) && ran < limit; idx++ {
		fl := filelist[idx]
		if fl.Ignore {
			continue
		}

		kind := fl.normalizedKind()
		if isFreshInstall {
			if kind == KindUpgrade {
				u := fl
				lastSkippedUpgrade = &u
				continue
			}
		} else {
			if strings.Compare(fl.Seq, latestSeq) <= 0 {
				continue
			}
		}

		fmt.Printf("start to up migrate: %s %s (%s)\n", fl.Seq, fl.Description, kind)

		recordFn := func(exec sqlx.Execer) error {
			if kind == KindUpgrade {
				if err := upsertUpgradeWatermark(exec, db, &fl); err != nil {
					return err
				}
			} else {
				if err := insertSchemaRecord(exec, db, &fl); err != nil {
					return err
				}
			}
			return pruneSchemaRecords(exec, db, fl.Seq, fl.PruneSeqs)
		}

		switch fl.Ext {
		case "sql":
			err = execSQLMigrateWithTx(db, o.Input, &fl, "up", recordFn)
		case "go":
			if err = ExecGoMigrate(db, &fl, "up"); err == nil {
				if len(fl.PruneSeqs) > 0 {
					var tx *sqlx.Tx
					tx, err = db.Beginx()
					if err == nil {
						if err = recordFn(tx); err != nil {
							_ = tx.Rollback()
						} else {
							err = tx.Commit()
						}
					}
				} else {
					err = recordFn(db)
				}
			}
		default:
			err = fmt.Errorf("unsupported migration ext: %s", fl.Ext)
		}

		if err != nil {
			fmt.Printf("migrate %s %s failed, error: %s\n", fl.Seq, fl.Description, err.Error())
			return err
		}

		if kind == KindSchema && fl.Seq > maxRanSchemaSeq {
			maxRanSchemaSeq = fl.Seq
		}
		fmt.Printf("successfully!!\n")
		ran++
	}

	// On a full fresh install, if there are skipped upgrades newer than the latest
	// schema migration, record the latest skipped upgrade as the watermark so those
	// historical upgrades will not run on subsequent startups.
	if isFreshInstall && o.Count <= 0 && lastSkippedUpgrade != nil && strings.Compare(lastSkippedUpgrade.Seq, maxRanSchemaSeq) > 0 {
		if err := upsertUpgradeWatermark(db, db, lastSkippedUpgrade); err != nil {
			fmt.Printf("record upgrade watermark %s failed, error: %s\n", lastSkippedUpgrade.Seq, err.Error())
			return err
		}
	}

	if ran == 0 {
		fmt.Printf("no migration to up\n")
	}

	return nil
}

func insertSchemaRecord(exec sqlx.Execer, db *sqlx.DB, fl *SeqInfo) error {
	dbexec := db.Rebind("INSERT INTO migrations(seq, description, ext, kind) VALUES(?, ?, ?, ?)")
	_, err := exec.Exec(dbexec, fl.Seq, fl.Description, fl.Ext, KindSchema)
	return err
}

func upsertUpgradeWatermark(exec sqlx.Execer, db *sqlx.DB, fl *SeqInfo) error {
	updateSQL := db.Rebind("UPDATE migrations SET seq = ?, description = ?, ext = ? WHERE kind = ?")
	res, err := exec.Exec(updateSQL, fl.Seq, fl.Description, fl.Ext, KindUpgrade)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	insertSQL := db.Rebind("INSERT INTO migrations(seq, description, ext, kind) VALUES(?, ?, ?, ?)")
	_, err = exec.Exec(insertSQL, fl.Seq, fl.Description, fl.Ext, KindUpgrade)
	return err
}

func pruneSchemaRecords(exec sqlx.Execer, db *sqlx.DB, currentSeq string, seqs []string) error {
	if len(seqs) == 0 {
		return nil
	}
	deleteSQL := db.Rebind("DELETE FROM migrations WHERE seq = ? AND kind = ?")
	for _, seq := range seqs {
		seq = strings.TrimSpace(seq)
		if seq == "" || seq == currentSeq {
			continue
		}
		if _, err := exec.Exec(deleteSQL, seq, KindSchema); err != nil {
			return err
		}
	}
	return nil
}
