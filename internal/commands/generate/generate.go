package generate

import (
	"errors"
	"flag"
	"os"

	"github.com/open-cmi/gobase/essential/cli"
	"github.com/open-cmi/gobase/essential/migrate"
)

type GenerateCommand struct {
}

func (c *GenerateCommand) Synopsis() string {
	return "generate migration file"
}

func (c *GenerateCommand) Run() error {
	var name string
	var format string = "go"
	var output string
	var kind string

	generateCmd := flag.NewFlagSet("generate", flag.ExitOnError)
	generateCmd.StringVar(&output, "output", output, "output directory")
	generateCmd.StringVar(&format, "format", format, "format, go or sql")
	generateCmd.StringVar(&name, "name", name, "script name")
	generateCmd.StringVar(&kind, "kind", migrate.KindSchema, "migration kind, schema or upgrade")

	generateCmd.Parse(os.Args[2:])

	if name == "" {
		generateCmd.Usage()
		return errors.New("name cant't be empty")
	}
	gen := migrate.NewGenerateOptWithKind(name, format, output, kind)
	err := gen.Run()
	return err
}

func init() {
	cli.Register("generate", &GenerateCommand{})
}
