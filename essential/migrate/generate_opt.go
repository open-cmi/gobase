package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

var goSchemaTemplate string = `package __PACKAGE__

import (
	"github.com/jmoiron/sqlx"
	"github.com/open-cmi/gobase/essential/migrate"
)

// __INSTANCE__ migrate
type __INSTANCE__ struct {
}

// Up up migrate
func (mi __INSTANCE__) Up(db *sqlx.DB) error {
	sqlClause := ` + "`" + `
		CREATE TABLE IF NOT EXISTS __NAME__ (
			id char(64) NOT NULL PRIMARY KEY,
			name VARCHAR(256) NOT NULL unique DEFAULT ''
		)
	` + "`" + `
	_, err := db.Exec(sqlClause)
	return err
}

// Down down migrate
func (mi __INSTANCE__) Down(db *sqlx.DB) error {
	sqlClause := ` + "`" + `DROP TABLE IF EXISTS __NAME__` + "`" + `
	_, err := db.Exec(sqlClause)
	return err
}

func init() {
	migrate.RegisterSchema(&migrate.SeqInfo{
		Seq:         "__SEQ__",
		Description: "__NAME__",
		Ext:         "go",
		Instance:    __INSTANCE__{},
		Ignore:      false,
	})
}
`

var goUpgradeTemplate string = `package __PACKAGE__

import (
	"github.com/jmoiron/sqlx"
	"github.com/open-cmi/gobase/essential/migrate"
)

// __INSTANCE__ migrate
type __INSTANCE__ struct {
}

// Up up migrate
func (mi __INSTANCE__) Up(db *sqlx.DB) error {
	sqlClause := ` + "`" + `
		-- ALTER TABLE __NAME__ ADD COLUMN ...
	` + "`" + `
	_, err := db.Exec(sqlClause)
	return err
}

// Down down migrate
func (mi __INSTANCE__) Down(db *sqlx.DB) error {
	return nil
}

func init() {
	migrate.RegisterUpgrade(&migrate.SeqInfo{
		Seq:         "__SEQ__",
		Description: "__NAME__",
		Ext:         "go",
		Instance:    __INSTANCE__{},
		Ignore:      false,
	})
}
`

var sqlup string = ``
var sqldown string = ``

// GenerateOpt generate opt
type GenerateOpt struct {
	Output string
	Format string
	Name   string
	Kind   string
}

func NewGenerateOpt(name string, format string, output string) *GenerateOpt {
	return NewGenerateOptWithKind(name, format, output, KindSchema)
}

func NewGenerateOptWithKind(name string, format string, output string, kind string) *GenerateOpt {
	return &GenerateOpt{
		Name:   name,
		Format: format,
		Output: output,
		Kind:   kind,
	}
}

func resolvePackageName(dir string) string {
	base := filepath.Base(filepath.Clean(dir))
	switch base {
	case KindSchema, KindUpgrade:
		return base
	default:
		return "migration"
	}
}

func toInstanceName(name string) string {
	parts := strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	res := b.String()
	if res == "" {
		return "ChangeMeInstance"
	}
	first := []rune(res)[0]
	if !unicode.IsLetter(first) {
		return "ChangeMeInstance"
	}
	return res + "Instance"
}

// Run run
func (g *GenerateOpt) Run() error {
	kind := g.Kind
	if kind == "" {
		kind = KindSchema
	}
	if kind != KindSchema && kind != KindUpgrade {
		return fmt.Errorf("invalid migrate kind %q, expected %q or %q", kind, KindSchema, KindUpgrade)
	}

	if g.Format == "" || g.Format == "go" {
		SetMigrateMode("go")
	} else {
		SetMigrateMode("sql")
	}

	if g.Output == "" {
		return fmt.Errorf("must specify output directory")
	}

	if err := os.MkdirAll(g.Output, 0755); err != nil {
		return err
	}
	SetMigrateDir(g.Output)

	t := time.Now()
	date := fmt.Sprintf("%4d%02d%02d%02d%02d%02d", t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second())
	if MigrateMode == "go" {
		wfile := fmt.Sprintf("%s_%s.go", date, g.Name)
		wfilepath := filepath.Join(MigrateDir, wfile)
		content := goSchemaTemplate
		if kind == KindUpgrade {
			content = goUpgradeTemplate
		}
		replacer := strings.NewReplacer(
			"__PACKAGE__", resolvePackageName(MigrateDir),
			"__INSTANCE__", toInstanceName(g.Name),
			"__SEQ__", date,
			"__NAME__", g.Name,
		)
		newcontent := replacer.Replace(content)
		if err := os.WriteFile(wfilepath, []byte(newcontent), 0644); err != nil {
			fmt.Println("create file failed in migrations, please confirm migrations directory is existing")
			return err
		}
	} else {
		upfile := fmt.Sprintf("%s_%s.up.sql", date, g.Name)
		wfilepath := filepath.Join(MigrateDir, upfile)
		if err := os.WriteFile(wfilepath, []byte(sqlup), 0644); err != nil {
			fmt.Printf("create file failed in migrations\n")
			return err
		}

		downfile := fmt.Sprintf("%s_%s.down.sql", date, g.Name)
		wfilepath = filepath.Join(MigrateDir, downfile)
		if err := os.WriteFile(wfilepath, []byte(sqldown), 0644); err != nil {
			fmt.Printf("create file failed in migrations\n")
			return err
		}
	}
	fmt.Printf("generate file successfully!\n")
	return nil
}
