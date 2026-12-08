package migrator

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// ListOpt list operation
type ListOpt struct {
	Input    string
	Format   string
	Migrator *Migrator
}

func NewListOpt(format string, input string, m *Migrator) *ListOpt {
	return &ListOpt{
		Input:    input,
		Format:   format,
		Migrator: m,
	}
}

// GetMigrationList get migration list
func (o *ListOpt) GetMigrationList() (migrations []SeqInfo) {
	if resolveFormat(o.Format) == "go" {
		if o.Migrator == nil {
			return nil
		}
		return o.Migrator.List()
	}

	files, err := os.ReadDir(o.Input)
	if err != nil {
		return nil
	}
	for _, finfo := range files {
		if finfo.IsDir() {
			continue
		}
		fname := finfo.Name()
		arr := strings.Split(fname, ".")
		if len(arr) != 3 || arr[1] != "up" {
			continue
		}
		var item SeqInfo
		sd := strings.SplitN(arr[0], "_", 2)
		if len(sd) != 2 {
			continue
		}

		item.Seq = sd[0]
		item.Description = sd[1]
		item.Ext = arr[2]
		migrations = append(migrations, item)
	}
	if len(migrations) != 0 {
		sort.SliceStable(migrations, func(i, j int) bool {
			return strings.Compare(migrations[i].Seq, migrations[j].Seq) == -1
		})
	}
	return migrations
}

// Run list operation run
func (o *ListOpt) Run() error {
	migrations := o.GetMigrationList()
	if len(migrations) == 0 {
		fmt.Printf("no migrations found\n")
		return nil
	}

	for _, m := range migrations {
		fmt.Printf("%s %s %s %s\n", m.Seq, m.Description, m.Ext, m.normalizedKind())
	}
	return nil
}
