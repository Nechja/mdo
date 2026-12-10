//go:build unix

package osfs

import "syscall"

const writeAccess = 0x2

func (f *FS) CanWrite(p string) bool { return syscall.Access(f.abs(p), writeAccess) == nil }
