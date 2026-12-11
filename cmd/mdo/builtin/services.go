package builtin

import (
	"os"
	"path/filepath"

	"mdoffice/internal/adapters/opener"
	"mdoffice/internal/adapters/printer"
	"mdoffice/internal/adapters/updates"
	"mdoffice/internal/adapters/vaultfile"
	"mdoffice/internal/ports"
)

func Services(getenv ports.Env, version string) ports.Services {
	return ports.Services{Opener: opener.NewPort(getenv), Printer: printer.NewPort(), VaultFiles: vaultfile.NewPort(), Updates: updates.NewPort(getenv, version), Executable: executable()}
}

func executable() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return exe
}
