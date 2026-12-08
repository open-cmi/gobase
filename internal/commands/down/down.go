package down

import (
	"flag"
	"fmt"
	"os"

	"github.com/open-cmi/gobase/essential/cli"
	"github.com/open-cmi/gobase/essential/config"
	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/essential/migrate"
)

type DownCommand struct {
}

var configfile string

func (c *DownCommand) Synopsis() string {
	return "down database migration"
}

func (c *DownCommand) Run() error {
	var format string
	var input string
	var count int
	var migratorName string
	downCmd := flag.NewFlagSet("down", flag.ExitOnError)
	downCmd.StringVar(&configfile, "config", configfile, "config file")
	downCmd.StringVar(&format, "format", format, "format, go or sql")
	downCmd.StringVar(&input, "input", input, "if use sql, should specify sql directory")
	downCmd.IntVar(&count, "count", count, "migrate count")
	downCmd.StringVar(&migratorName, "migrator", migrate.DefaultMigratorName, "migrator name to roll back")

	err := downCmd.Parse(os.Args[2:])
	if err != nil {
		return err
	}

	if configfile == "" {
		configfile, err = config.ResolveConfigFile()
		if err != nil {
			downCmd.Usage()
			return err
		}
	}

	err = config.Init(configfile)
	if err != nil {
		logger.Errorf("init config failed: %s\n", err.Error())
		return err
	}

	rm, ok := migrate.GetMigrator(migratorName)
	if !ok {
		return fmt.Errorf("unknown migrator %q", migratorName)
	}
	if rm.OpenDB == nil {
		return fmt.Errorf("migrator %q has no DB provider", migratorName)
	}
	db, cleanup, err := rm.OpenDB()
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return err
	}
	if db == nil {
		return fmt.Errorf("migrator %q returned nil DB", migratorName)
	}

	return rm.Migrator.NewDownOpt(db, format, input, count).Run()
}

func init() {
	cli.Register("down", &DownCommand{})
}
