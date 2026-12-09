//go:build linux

package osfs

import (
	"bytes"
	"syscall"
)

func copyXattrs(from, to string) {
	size, err := syscall.Listxattr(from, nil)
	if err != nil || size <= 0 {
		return
	}
	names := make([]byte, size)
	size, err = syscall.Listxattr(from, names)
	if err != nil {
		return
	}
	for _, name := range bytes.Split(names[:size], []byte{0}) {
		if len(name) == 0 {
			continue
		}
		n, err := syscall.Getxattr(from, string(name), nil)
		if err != nil || n < 0 {
			continue
		}
		value := make([]byte, n)
		if n, err = syscall.Getxattr(from, string(name), value); err == nil {
			syscall.Setxattr(to, string(name), value[:n], 0)
		}
	}
}
