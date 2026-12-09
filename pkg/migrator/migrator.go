package migrator

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/jmoiron/sqlx"
)

// Migrator holds an isolated set of registered Go migrations and its own execution lock.
// Each database can use its own *Migrator instance without sharing global state.
type Migrator struct {
	regMu          sync.RWMutex
	migrations     []SeqInfo
	runMu          sync.Mutex
	advisoryLockID int64
}

// New creates a new, isolated Migrator instance.
func New() *Migrator {
	return &Migrator{
		advisoryLockID: defaultPGAdvisoryLockID,
	}
}

// Register registers a Go migration and panics on invalid or duplicate sequence numbers.
// If seq.Kind is empty, it defaults to KindSchema.
func (m *Migrator) Register(seq *SeqInfo) {
	if seq == nil || seq.Seq == "" {
		panic("migrate: cannot register nil or empty seq")
	}
	if seq.Kind == "" {
		seq.Kind = KindSchema
	} else if seq.Kind != KindSchema && seq.Kind != KindUpgrade {
		panic(fmt.Sprintf("migrate: invalid migration kind %q for seq %s", seq.Kind, seq.Seq))
	}

	m.regMu.Lock()
	defer m.regMu.Unlock()

	for _, existing := range m.migrations {
		if existing.Seq == seq.Seq {
			panic(fmt.Sprintf("migrate: duplicate migration seq %s (%s and %s)", seq.Seq, existing.Description, seq.Description))
		}
	}
	cp := *seq
	if len(seq.PruneSeqs) > 0 {
		cp.PruneSeqs = append([]string(nil), seq.PruneSeqs...)
	}
	m.migrations = append(m.migrations, cp)
	sort.SliceStable(m.migrations, func(i, j int) bool {
		return strings.Compare(m.migrations[i].Seq, m.migrations[j].Seq) == -1
	})
}

// RegisterSchema registers a main schema Go migration.
func (m *Migrator) RegisterSchema(seq *SeqInfo) {
	if seq == nil {
		panic("migrate: cannot register nil or empty seq")
	}
	seq.Kind = KindSchema
	m.Register(seq)
}

// RegisterUpgrade registers an upgrade Go migration (skipped on fresh install, tracked by watermark).
func (m *Migrator) RegisterUpgrade(seq *SeqInfo) {
	if seq == nil {
		panic("migrate: cannot register nil or empty seq")
	}
	seq.Kind = KindUpgrade
	m.Register(seq)
}

// List returns a defensive copy of registered Go migrations sorted by Seq.
func (m *Migrator) List() []SeqInfo {
	m.regMu.RLock()
	defer m.regMu.RUnlock()

	out := make([]SeqInfo, len(m.migrations))
	copy(out, m.migrations)
	for i := range out {
		if len(out[i].PruneSeqs) > 0 {
			out[i].PruneSeqs = append([]string(nil), out[i].PruneSeqs...)
		}
	}
	return out
}

// GetInstanceFromSeq returns the Script instance matching seq, or nil if not found.
func (m *Migrator) GetInstanceFromSeq(seq string) Script {
	m.regMu.RLock()
	defer m.regMu.RUnlock()

	for _, ins := range m.migrations {
		if ins.Seq == seq {
			return ins.Instance
		}
	}
	return nil
}

// NewCurrentOpt creates a CurrentOpt bound to this Migrator.
func (m *Migrator) NewCurrentOpt(db *sqlx.DB) *CurrentOpt {
	return NewCurrentOpt(db, m)
}

// NewListOpt creates a ListOpt bound to this Migrator.
func (m *Migrator) NewListOpt(format string, input string) *ListOpt {
	return NewListOpt(format, input, m)
}

// NewUpOpt creates an UpOpt bound to this Migrator.
func (m *Migrator) NewUpOpt(db *sqlx.DB, format string, input string, count int) *UpOpt {
	return NewUpOpt(db, format, input, count, m)
}

// NewDownOpt creates a DownOpt bound to this Migrator.
func (m *Migrator) NewDownOpt(db *sqlx.DB, format string, input string, count int) *DownOpt {
	return NewDownOpt(db, format, input, count, m)
}

// Up runs migrations up on db using this Migrator.
func (m *Migrator) Up(db *sqlx.DB, format string, input string, count int) error {
	return m.NewUpOpt(db, format, input, count).Run()
}

// Down rolls back KindSchema migrations on db for full database cleanup in development environments only.
// Upgrades are forward-only (use Up only); do NOT use Down in production.
func (m *Migrator) Down(db *sqlx.DB, format string, input string, count int) error {
	return m.NewDownOpt(db, format, input, count).Run()
}

// Current prints current migrations recorded in db using this Migrator.
func (m *Migrator) Current(db *sqlx.DB) error {
	return m.NewCurrentOpt(db).Run()
}
