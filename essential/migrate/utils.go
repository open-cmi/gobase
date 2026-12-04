package migrate

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jmoiron/sqlx"
)

// MigrateMode mode
var MigrateMode string = "go"

// MigrateDir migreate dir
var MigrateDir string = ""

// SetMigrateMode set migrate mode
func SetMigrateMode(mode string) {
	MigrateMode = mode
}

// SetMigrateDir set migrate directory
func SetMigrateDir(dir string) {
	MigrateDir = dir
}

func readSQLMigrateFile(si *SeqInfo, updown string) (string, error) {
	sqlfile := si.Seq + "_" + si.Description + "." + updown + "." + si.Ext
	sqlfilepath := filepath.Join(MigrateDir, sqlfile)

	if _, err := os.Stat(sqlfilepath); err != nil {
		return "", fmt.Errorf("migrate file %s is not existing", sqlfilepath)
	}

	f, err := os.Open(sqlfilepath)
	if err != nil {
		return "", fmt.Errorf("open %s failed", sqlfilepath)
	}
	defer f.Close()

	sqlContent, err := io.ReadAll(f)
	if err != nil {
		return "", fmt.Errorf("read %s failed", sqlfilepath)
	}
	return string(sqlContent), nil
}

func execSQLStatements(exec sqlx.Execer, sqlContent string) error {
	arr := strings.SplitAfter(sqlContent, ";")
	for _, sentence := range arr {
		if strings.TrimSpace(sentence) == "" {
			continue
		}
		if _, err := exec.Exec(sentence); err != nil {
			return fmt.Errorf("migrate failed %s", err.Error())
		}
	}
	return nil
}

// ExecSQLMigrate exec sql mod
func ExecSQLMigrate(db *sqlx.DB, si *SeqInfo, updown string) error {
	sqlContent, err := readSQLMigrateFile(si, updown)
	if err != nil {
		return err
	}
	return execSQLStatements(db, sqlContent)
}

func execSQLMigrateWithTx(db *sqlx.DB, si *SeqInfo, updown string, recordFn func(exec sqlx.Execer) error) error {
	sqlContent, err := readSQLMigrateFile(si, updown)
	if err != nil {
		return err
	}
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	if err := execSQLStatements(tx, sqlContent); err != nil {
		_ = tx.Rollback()
		return err
	}
	if recordFn != nil {
		if err := recordFn(tx); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// ExecGoMigrate exec go migrate
func ExecGoMigrate(db *sqlx.DB, si *SeqInfo, updown string) error {
	if si == nil || si.Instance == nil {
		return errors.New("go migrate instance is nil")
	}
	switch updown {
	case "up":
		return si.Instance.Up(db)
	case "down":
		return si.Instance.Down(db)
	default:
		return fmt.Errorf("unknown migrate direction: %s", updown)
	}
}
