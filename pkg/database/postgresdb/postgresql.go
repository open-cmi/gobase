package postgresdb

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"

	"github.com/lib/pq"

	"github.com/jmoiron/sqlx"
)

var maxConnections int = 50

type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
}

// PostgresqlInit init
func PostgresqlInit(conf *Config) (db *sqlx.DB, err error) {
	host := conf.Host
	port := conf.Port
	user := conf.User
	password := conf.Password
	database := conf.Database

	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     fmt.Sprintf("%s:%d", host, port),
		Path:     "/postgres",
		RawQuery: "sslmode=disable",
	}
	adminDB, err := sqlx.Open("postgres", u.String())
	if err != nil {
		return nil, err
	}

	var dat string
	err = adminDB.QueryRow("SELECT datname FROM pg_database WHERE datname = $1", database).Scan(&dat)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			_ = adminDB.Close()
			return nil, err
		}
		// database is not existing, create
		createdb := fmt.Sprintf("CREATE DATABASE %s", pq.QuoteIdentifier(database))
		if _, err = adminDB.Exec(createdb); err != nil {
			_ = adminDB.Close()
			return nil, err
		}
	}
	_ = adminDB.Close()

	u.Path = "/" + database
	db, err = sqlx.Open("postgres", u.String())
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(maxConnections)
	return db, nil
}
