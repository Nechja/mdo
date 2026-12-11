//go:build unix

package launch

import (
	"os"
	"syscall"
)

func relaunch(args []string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 1, err
	}
	argv := append([]string{os.Args[0]}, args...)
	if syscall.Exec(exe, argv, os.Environ()) != nil {
		return spawn(exe, args)
	}
	return 0, nil
}
