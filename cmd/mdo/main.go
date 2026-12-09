package main

import (
	"os"

	"mdoffice/cmd/mdo/builtin"
	"mdoffice/cmd/mdo/launch"
)

func main() {
	os.Exit(launch.Main(os.Args[1:], builtin.Plugins()))
}
