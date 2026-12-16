package cli

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
)

type Command interface {
	Run() error
	Synopsis() string
}

var cmdmapping map[string]Command = make(map[string]Command)
var defaultCommand Command

func SetDefault(cmd Command) {
	defaultCommand = cmd
}

func Register(key string, cmd Command) error {
	_, found := cmdmapping[key]
	if found {
		return errors.New("command has been registered")
	}

	cmdmapping[key] = cmd

	return nil
}

// Override registers or replaces an existing command by key.
func Override(key string, cmd Command) {
	cmdmapping[key] = cmd
}

func Run() error {
	prog := path.Base(os.Args[0])
	if len(os.Args) < 2 {
		if defaultCommand != nil {
			os.Args = append(os.Args, "default")
			return defaultCommand.Run()
		}
		return fmt.Errorf("see '%s help'", prog)
	}

	var err error
	args1 := os.Args[1]
	if args1 == "-h" || args1 == "-help" || args1 == "--help" {
		args1 = "help"
	}

	cmd, ok := cmdmapping[args1]
	if ok {
		err = cmd.Run()
	} else if strings.HasPrefix(args1, "-") && defaultCommand != nil {
		os.Args = append([]string{os.Args[0], "default"}, os.Args[1:]...)
		err = defaultCommand.Run()
	} else {
		cmd = &HelpCommand{}
		cmd.Run()
	}

	return err
}
