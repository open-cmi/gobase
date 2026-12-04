package migrate

import "github.com/jmoiron/sqlx"

// DBMigration is the strongly-typed interface for Go migrations operating on *sqlx.DB.
type DBMigration interface {
	Up(db *sqlx.DB) error
	Down(db *sqlx.DB) error
}

// SeqInfo migrate seq info
type SeqInfo struct {
	Seq           string
	Description   string
	Ext           string
	Instance      DBMigration
	Ignore        bool
	AlterOpertion bool
}
