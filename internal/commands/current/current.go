package current

import (
	"flag"
	"fmt"
	"os"

	"github.com/open-cmi/gobase/essential/cli"
	"github.com/open-cmi/gobase/essential/config"
	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/essential/migrate"
)

type CurrentCommand struct {
}

var configfile string

func (c *CurrentCommand) Synopsis() string {
	return "print current migrations in database"
}

func runCurrentTarget(rm *migrate.RegisteredMigrator) error {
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
	return rm.Migrator.NewCurrentOpt(db).Run()
}

func (c *CurrentCommand) Run() error {
	var migratorName string
	currentCmd := flag.NewFlagSet("current", flag.ExitOnError)
	currentCmd.StringVar(&configfile, "config", configfile, "config file")
	currentCmd.StringVar(&migratorName, "migrator", "all", "migrator name to inspect (default: all)")

	err := currentCmd.Parse(os.Args[2:])
	if err != nil {
		return err
	}

	if configfile == "" {
		configfile, err = config.ResolveConfigFile()
		if err != nil {
			currentCmd.Usage()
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
		if err := runCurrentTarget(rm); err != nil {
			return err
		}
	}
	return nil
}

func init() {
	cli.Register("current", &CurrentCommand{})
}
