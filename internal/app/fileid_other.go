//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package app

import "io/fs"

func fileIdentity(fs.FileInfo) (inode uint64, ctime int64, ok bool) { return 0, 0, false }
