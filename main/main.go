package main

import (
	"fmt"
	"os"

	"github.com/open-cmi/gobase"
	_ "github.com/open-cmi/gobase/essential/webserver"
)

func main() {
	err := gobase.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
