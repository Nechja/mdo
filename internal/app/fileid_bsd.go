//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package app

import (
	"io/fs"
	"syscall"
)

func fileIdentity(info fs.FileInfo) (inode uint64, ctime int64, ok bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	return uint64(st.Ino), st.Ctimespec.Nano(), true
}
