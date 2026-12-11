//go:build !unix

package launch

import "os"

func relaunch(args []string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 1, err
	}
	return spawn(exe, args)
}
