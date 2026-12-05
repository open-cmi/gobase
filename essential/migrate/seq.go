package migrate

import "github.com/jmoiron/sqlx"

const (
	// KindSchema represents a main table/schema migration recorded in migrations.
	KindSchema = "schema"
	// KindUpgrade represents an incremental upgrade migration tracked only by a single watermark row.
	KindUpgrade = "upgrade"
)

// DBMigration is the strongly-typed interface for Go migrations operating on *sqlx.DB.
type DBMigration interface {
	Up(db *sqlx.DB) error
	Down(db *sqlx.DB) error
}

// SeqInfo migrate seq info
type SeqInfo struct {
	Seq         string
	Description string
	Ext         string
	Kind        string // KindSchema (default) or KindUpgrade
	Instance    DBMigration
	Ignore      bool // Ignore this migration, do not run it
}

func (s SeqInfo) normalizedKind() string {
	if s.Kind == KindUpgrade {
		return KindUpgrade
	}
	return KindSchema
}
