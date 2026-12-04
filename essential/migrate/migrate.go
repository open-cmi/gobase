package migrate

import (
	"fmt"
	"sort"
	"strings"
)

// Register registers a Go migration and panics on invalid or duplicate sequence numbers.
func Register(seq *SeqInfo) {
	if seq == nil || seq.Seq == "" {
		panic("migrate: cannot register nil or empty seq")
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
