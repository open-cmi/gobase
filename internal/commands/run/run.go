package run

import (
	"flag"
	"os"
	"os/signal"
	"syscall"

	"github.com/open-cmi/gobase/essential/cli"
	"github.com/open-cmi/gobase/essential/config"
	"github.com/open-cmi/gobase/essential/logger"
	"github.com/open-cmi/gobase/essential/migrate"
	"github.com/open-cmi/gobase/essential/webserver"
	"github.com/open-cmi/gobase/initial"
)

var configFile string

type RunCommand struct {
}

func Wait() error {
	// 初始化后，等待信号或异常错误
	sigs := make(chan os.Signal, 1)

	// 注册要接收的信号，syscall.SIGINT:接收ctrl+c ,syscall.SIGTERM:程序退出
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)

	errChan := webserver.WaitError()

	select {
	case sig := <-sigs:
		logger.Infof("received signal %s, exiting...\n", sig.String())
		return nil
	case err := <-errChan:
		if err != nil {
			logger.Errorf("service encountered runtime error: %s\n", err.Error())
			return err
		}
		return nil
	}
}

func (c *RunCommand) Synopsis() string {
	return "run main program"
}

func (c *RunCommand) Run() error {

	runCmd := flag.NewFlagSet("run", flag.ExitOnError)
	runCmd.StringVar(&configFile, "config", "", "config file")
	runCmd.StringVar(&configFile, "c", "", "config file (shorthand)")

	err := runCmd.Parse(os.Args[2:])
	if err != nil {
		return err
	}

	if configFile == "" {
		configFile, err = config.ResolveConfigFile()
		if err != nil {
			runCmd.Usage()
			return err
		}
	}

	err = config.Init(configFile)
	if err != nil {
		logger.Errorf("config init failed: %s\n", err.Error())
		return err
	}

	for _, rm := range migrate.Migrators() {
		if rm.OpenDB == nil {
			continue
		}
		if err := runMigratorUp(rm); err != nil {
			logger.Errorf("migrate up (%s) failed: %s\n", rm.Name, err.Error())
			return err
		}
	}

	defer initial.Fini()
	err = initial.Init()
	if err != nil {
		logger.Errorf("%s\n", err.Error())
		return err
	}

	logger.Infof("server started successfully, press Ctrl+C to stop\n")
	return Wait()
}

func runMigratorUp(rm *migrate.RegisteredMigrator) error {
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
	return rm.Migrator.NewUpOpt(db, "go", "", 0).Run()
}

func init() {
	cli.Register("run", &RunCommand{})
	cli.SetDefault(&RunCommand{})
}
