package sqldb

import (
	"github.com/open-cmi/gobase/pkg/migrator"
)

// Migration defines the up/down interface for sqldb schema migrations.
type Migration = migrator.Script

// SeqInfo describes a versioned sqldb migration.
type SeqInfo = migrator.SeqInfo

var defaultMigrator = migrator.New()

// Migrator returns the isolated migrator instance used by sqldb.
func Migrator() *migrator.Migrator {
	return defaultMigrator
}

func normalizeSeq(seq *SeqInfo) *SeqInfo {
	cp := *seq
	if cp.Ext == "" {
		cp.Ext = "go"
	}
	return &cp
}

// RegisterMigration registers a Go migration with sqldb.
func RegisterMigration(seq *SeqInfo) {
	if seq == nil || seq.Instance == nil {
		return
	}
	defaultMigrator.Register(normalizeSeq(seq))
}

// RegisterSchema registers a main schema Go migration with sqldb.
func RegisterSchema(seq *SeqInfo) {
	if seq == nil || seq.Instance == nil {
		return
	}
	defaultMigrator.RegisterSchema(normalizeSeq(seq))
}

// RegisterUpgrade registers an upgrade Go migration with sqldb.
func RegisterUpgrade(seq *SeqInfo) {
	if seq == nil || seq.Instance == nil {
		return
	}
	defaultMigrator.RegisterUpgrade(normalizeSeq(seq))
}
