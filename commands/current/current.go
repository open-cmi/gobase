package current

import (
	"flag"
	"os"

	"github.com/open-cmi/gobase/essential/cli"
	"github.com/open-cmi/gobase/essential/config"
	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/essential/migrate"
	"github.com/open-cmi/gobase/essential/sqldb"
)

type CurrentCommand struct {
}

var configfile string

func (c *CurrentCommand) Synopsis() string {
	return "print current migrations in database"
}

func (c *CurrentCommand) Run() error {
	currentCmd := flag.NewFlagSet("current", flag.ExitOnError)
	currentCmd.StringVar(&configfile, "config", configfile, "config file")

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

	opt := migrate.NewCurrentOpt(sqldb.GetDB())

	err = opt.Run()
	return err
}

func init() {
	cli.Register("current", &CurrentCommand{})
}
