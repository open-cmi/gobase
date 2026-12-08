package up

import (
	"flag"
	"fmt"
	"os"

	"github.com/open-cmi/gobase/essential/cli"
	"github.com/open-cmi/gobase/essential/config"
	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/essential/migrate"
)

type UpCommand struct {
}

var configfile string

func (c *UpCommand) Synopsis() string {
	return "up migration to database"
}

func runUpTarget(rm *migrate.RegisteredMigrator, format, input string, count int) error {
	if rm.OpenDB == nil {
		return nil
	}
	db, cleanup, err := rm.OpenDB()
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return err
	}
	if db == nil {
		return nil
	}
	return rm.Migrator.NewUpOpt(db, format, input, count).Run()
}

func (c *UpCommand) Run() error {
	var format string
	var input string
	var count int
	var migratorName string
	upCmd := flag.NewFlagSet("up", flag.ContinueOnError)
	upCmd.StringVar(&input, "input", input, "if use sql, should specify sql directory")
	upCmd.StringVar(&format, "format", format, "format, go or sql")
	upCmd.StringVar(&configfile, "config", configfile, "config file")
	upCmd.IntVar(&count, "count", count, "migrate up count")
	upCmd.StringVar(&migratorName, "migrator", "all", "migrator name to run (default: all)")

	err := upCmd.Parse(os.Args[2:])
	if err != nil {
		return err
	}

	if configfile == "" {
		configfile, err = config.ResolveConfigFile()
		if err != nil {
			upCmd.Usage()
			return err
		}
	}

	err = config.Init(configfile)
	if err != nil {
		logger.Errorf("init config failed: %s\n", err.Error())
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
		if err := runUpTarget(rm, format, input, count); err != nil {
			return err
		}
	}
	return nil
}

func init() {
	cli.Register("up", &UpCommand{})
}
