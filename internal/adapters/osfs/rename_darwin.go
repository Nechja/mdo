package osfs

import "golang.org/x/sys/unix"

func sysRenameNoReplace(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}
