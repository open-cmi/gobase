//go:build cgo_sqlite3

package sqlitedb

import (
	"fmt"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func openSQLite(dbfile string, conf *Config) (*sqlx.DB, error) {
	params := "mode=rwc&_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=5000"
	// if conf.User != "" && conf.Password != "" {
	// 	params = fmt.Sprintf("%s&_auth&_auth_user=%s&_auth_pass=%s",
	// 		params, url.QueryEscape(conf.User), url.QueryEscape(conf.Password))
	// }
	dsn := fmt.Sprintf("file:%s?%s", dbfile, params)
	return sqlx.Open("sqlite3", dsn)
}
