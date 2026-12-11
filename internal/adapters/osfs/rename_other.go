//go:build !linux && !darwin && !windows

package osfs

import "errors"

func sysRenameNoReplace(from, to string) error {
	return errors.ErrUnsupported
}
