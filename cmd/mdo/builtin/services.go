package builtin

import (
	"mdoffice/internal/adapters/opener"
	"mdoffice/internal/adapters/printer"
	"mdoffice/internal/adapters/vaultfile"
	"mdoffice/internal/ports"
)

func Services(getenv ports.Env) ports.Services {
	return ports.Services{Opener: opener.NewPort(getenv), Printer: printer.NewPort(), VaultFiles: vaultfile.NewPort()}
}
