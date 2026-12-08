package migrate

import (
	"github.com/jmoiron/sqlx"
	pkgmigrate "github.com/open-cmi/gobase/pkg/migrate"
)

const (
	// KindSchema represents a main table/schema migration recorded in migrations.
	KindSchema = pkgmigrate.KindSchema
	// KindUpgrade represents an incremental upgrade migration tracked only by a single watermark row.
	KindUpgrade = pkgmigrate.KindUpgrade
)

// Type aliases preserve full source and type compatibility with pkg/migrate.
type (
	Script      = pkgmigrate.Script
	SeqInfo     = pkgmigrate.SeqInfo
	Migrator    = pkgmigrate.Migrator
	CurrentOpt  = pkgmigrate.CurrentOpt
	ListOpt     = pkgmigrate.ListOpt
	UpOpt       = pkgmigrate.UpOpt
	DownOpt     = pkgmigrate.DownOpt
	GenerateOpt = pkgmigrate.GenerateOpt
)

var defaultMigrator = pkgmigrate.New()

// Default returns the default global Migrator instance.
func Default() *Migrator {
	return defaultMigrator
}

// Register registers a Go migration on the default global Migrator.
func Register(seq *SeqInfo) {
	defaultMigrator.Register(seq)
}

// RegisterSchema registers a main schema Go migration on the default global Migrator.
func RegisterSchema(seq *SeqInfo) {
	defaultMigrator.RegisterSchema(seq)
}

// RegisterUpgrade registers an upgrade Go migration on the default global Migrator.
func RegisterUpgrade(seq *SeqInfo) {
	defaultMigrator.RegisterUpgrade(seq)
}

// GetInstanceFromSeq returns the Script instance matching seq from the default global Migrator.
func GetInstanceFromSeq(seq string) Script {
	return defaultMigrator.GetInstanceFromSeq(seq)
}

// NewCurrentOpt creates a CurrentOpt bound to the default global Migrator.
func NewCurrentOpt(db *sqlx.DB) *CurrentOpt {
	return defaultMigrator.NewCurrentOpt(db)
}

// NewListOpt creates a ListOpt bound to the default global Migrator.
func NewListOpt(format string, input string) *ListOpt {
	return defaultMigrator.NewListOpt(format, input)
}

// NewUpOpt creates an UpOpt bound to the default global Migrator.
func NewUpOpt(db *sqlx.DB, format string, input string, count int) *UpOpt {
	return defaultMigrator.NewUpOpt(db, format, input, count)
}

// NewDownOpt creates a DownOpt bound to the default global Migrator.
func NewDownOpt(db *sqlx.DB, format string, input string, count int) *DownOpt {
	return defaultMigrator.NewDownOpt(db, format, input, count)
}

// NewGenerateOpt creates a GenerateOpt for schema migrations.
func NewGenerateOpt(name string, format string, output string) *GenerateOpt {
	return pkgmigrate.NewGenerateOpt(name, format, output)
}

// NewGenerateOptWithKind creates a GenerateOpt with the given migration kind.
func NewGenerateOptWithKind(name string, format string, output string, kind string) *GenerateOpt {
	return pkgmigrate.NewGenerateOptWithKind(name, format, output, kind)
}

// ExecGoMigrate executes a Go migration instance.
func ExecGoMigrate(db *sqlx.DB, si *SeqInfo, updown string) error {
	return pkgmigrate.ExecGoMigrate(db, si, updown)
}
