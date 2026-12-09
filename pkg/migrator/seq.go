package migrator

import "github.com/jmoiron/sqlx"

const (
	// KindSchema represents a main table/schema migration recorded in migrations.
	KindSchema = "schema"
	// KindUpgrade represents an incremental upgrade migration tracked only by a single watermark row.
	KindUpgrade = "upgrade"
)

// Script is the strongly-typed interface for Go migrations operating on *sqlx.DB.
type Script interface {
	Up(db *sqlx.DB) error
	Down(db *sqlx.DB) error
}

// SeqInfo migrate seq info
type SeqInfo struct {
	Seq         string
	Description string
	Ext         string
	Kind        string // KindSchema (default) or KindUpgrade
	Instance    Script
	Ignore      bool     // Ignore this migration, do not run it
	PruneSeqs   []string // Schema migration seqs to remove from migrations table after this migration runs
}

func (s SeqInfo) normalizedKind() string {
	if s.Kind == KindUpgrade {
		return KindUpgrade
	}
	return KindSchema
}
