package main

import (
	"os"

	"mdoffice/cmd/mdo/builtin"
	"mdoffice/cmd/mdo/launch"
	"mdoffice/e2e/testplugin"
)

func main() {
	os.Exit(launch.Main(os.Args[1:], append(builtin.Plugins(), testplugin.All()...)))
}
