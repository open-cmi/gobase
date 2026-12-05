package migrate

import (
	"fmt"
	"sort"
	"strings"
)

// Register registers a Go migration and panics on invalid or duplicate sequence numbers.
// If seq.Kind is empty, it defaults to KindSchema.
func Register(seq *SeqInfo) {
	if seq == nil || seq.Seq == "" {
		panic("migrate: cannot register nil or empty seq")
	}
	if seq.Kind == "" {
		seq.Kind = KindSchema
	} else if seq.Kind != KindSchema && seq.Kind != KindUpgrade {
		panic(fmt.Sprintf("migrate: invalid migration kind %q for seq %s", seq.Kind, seq.Seq))
	}
	for _, existing := range GoMigrationList {
		if existing.Seq == seq.Seq {
			panic(fmt.Sprintf("migrate: duplicate migration seq %s (%s and %s)", seq.Seq, existing.Description, seq.Description))
		}
	}
	GoMigrationList = append(GoMigrationList, *seq)
	sort.SliceStable(GoMigrationList, func(i, j int) bool {
		cmp := strings.Compare(GoMigrationList[i].Seq, GoMigrationList[j].Seq)
		return cmp == -1
	})
}

// RegisterSchema registers a main schema Go migration.
func RegisterSchema(seq *SeqInfo) {
	if seq == nil {
		panic("migrate: cannot register nil or empty seq")
	}
	seq.Kind = KindSchema
	Register(seq)
}

// RegisterUpgrade registers an upgrade Go migration (skipped on fresh install, tracked by watermark).
func RegisterUpgrade(seq *SeqInfo) {
	if seq == nil {
		panic("migrate: cannot register nil or empty seq")
	}
	seq.Kind = KindUpgrade
	Register(seq)
}
