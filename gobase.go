package gobase

import (
	"github.com/open-cmi/gobase/essential/cli"

	_ "github.com/open-cmi/gobase/internal/commands"
)

func Run() error {
	return cli.Run()
}
