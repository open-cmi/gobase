package list

import (
	"flag"
	"fmt"
	"os"

	"github.com/open-cmi/gobase/essential/cli"
	"github.com/open-cmi/gobase/essential/migrate"
)

type ListCommand struct {
}

func (c *ListCommand) Synopsis() string {
	return "list migrations in program"
}

func (c *ListCommand) Run() error {
	var format string
	var input string
	var migratorName string
	listCmd := flag.NewFlagSet("list", flag.ExitOnError)
	listCmd.StringVar(&input, "input", input, "if use sql, should specify sql directory")
	listCmd.StringVar(&format, "format", format, "format, go or sql")
	listCmd.StringVar(&migratorName, "migrator", "all", "migrator name to list (default: all)")

	err := listCmd.Parse(os.Args[2:])
	if err != nil {
		return err
	}

	targets, err := migrate.ResolveMigrators(migratorName)
	if err != nil {
		return err
	}
	for _, rm := range targets {
		if len(targets) > 1 {
			fmt.Printf("=== migrator: %s ===\n", rm.Name)
		}
		if err := rm.Migrator.NewListOpt(format, input).Run(); err != nil {
			return err
		}
	}
	return nil
}

func init() {
	cli.Register("list", &ListCommand{})
}
