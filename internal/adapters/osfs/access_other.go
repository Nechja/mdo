//go:build !unix

package osfs

import "os"

func (f *FS) CanWrite(p string) bool {
	info, err := os.Stat(f.abs(p))
	return err == nil && info.Mode().Perm()&0o222 != 0
}
