package migrate

import (
	"fmt"
	"strings"
	"sync"

	"github.com/jmoiron/sqlx"
	"github.com/open-cmi/gobase/pkg/migrator"
)

const (
	// DefaultMigratorName is the name of the default sqldb migrator.
	DefaultMigratorName = "sqldb"
	// KindSchema represents a main table/schema migration recorded in migrations.
	KindSchema = migrator.KindSchema
	// KindUpgrade represents an incremental upgrade migration tracked only by a single watermark row.
	KindUpgrade = migrator.KindUpgrade
)

// DBProvider opens or returns a *sqlx.DB for migration execution, along with
// an optional cleanup callback (may be nil) invoked when done.
type DBProvider func() (*sqlx.DB, func(), error)

// RegisteredMigrator binds a named Migrator to its DBProvider.
type RegisteredMigrator struct {
	Name     string
	Migrator *Migrator
	OpenDB   DBProvider
}

var (
	regMu    sync.RWMutex
	regOrder []string
	regMap   = make(map[string]*RegisteredMigrator)
)

// RegisterMigrator registers a named Migrator and its DBProvider.
// Panics if name is empty or m is nil. Preserves insertion order; re-registering
// the same name updates it in place.
func RegisterMigrator(name string, m *Migrator, openDB DBProvider) {
	if name == "" {
		panic("migrate: cannot register migrator with empty name")
	}
	if m == nil {
		panic("migrate: cannot register nil migrator")
	}
	regMu.Lock()
	defer regMu.Unlock()
	if _, exists := regMap[name]; !exists {
		regOrder = append(regOrder, name)
	}
	regMap[name] = &RegisteredMigrator{
		Name:     name,
		Migrator: m,
		OpenDB:   openDB,
	}
}

// GetMigrator returns a registered migrator by name.
func GetMigrator(name string) (*RegisteredMigrator, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	rm, ok := regMap[name]
	return rm, ok
}

// Migrators returns all registered migrators in registration order.
func Migrators() []*RegisteredMigrator {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]*RegisteredMigrator, 0, len(regOrder))
	for _, name := range regOrder {
		if rm, ok := regMap[name]; ok {
			out = append(out, rm)
		}
	}
	return out
}

// ResolveMigrators resolves name ("", "all", or a specific migrator name)
// into an ordered slice of RegisteredMigrator.
func ResolveMigrators(name string) ([]*RegisteredMigrator, error) {
	if name == "" || name == "all" {
		return Migrators(), nil
	}
	rm, ok := GetMigrator(name)
	if !ok {
		regMu.RLock()
		avail := make([]string, len(regOrder))
		copy(avail, regOrder)
		regMu.RUnlock()
		return nil, fmt.Errorf("unknown migrator %q (available: %s)", name, strings.Join(avail, ", "))
	}
	return []*RegisteredMigrator{rm}, nil
}

// Type aliases preserve compatibility with pkg/migrator.
type (
	Script      = migrator.Script
	SeqInfo     = migrator.SeqInfo
	Migrator    = migrator.Migrator
	CurrentOpt  = migrator.CurrentOpt
	ListOpt     = migrator.ListOpt
	UpOpt       = migrator.UpOpt
	DownOpt     = migrator.DownOpt
	GenerateOpt = migrator.GenerateOpt
)

// NewGenerateOpt creates a GenerateOpt for schema migrations.
func NewGenerateOpt(name string, format string, output string) *GenerateOpt {
	return migrator.NewGenerateOpt(name, format, output)
}

// NewGenerateOptWithKind creates a GenerateOpt with the given migration kind.
func NewGenerateOptWithKind(name string, format string, output string, kind string) *GenerateOpt {
	return migrator.NewGenerateOptWithKind(name, format, output, kind)
}

// ExecGoMigrate executes a Go migration instance.
func ExecGoMigrate(db *sqlx.DB, si *SeqInfo, updown string) error {
	return migrator.ExecGoMigrate(db, si, updown)
}
