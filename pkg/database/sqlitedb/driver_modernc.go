//go:build !cgo_sqlite3

package sqlitedb

import (
	"fmt"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

func openSQLite(dbfile string, _ *Config) (*sqlx.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)", dbfile)
	return sqlx.Open("sqlite", dsn)
}
