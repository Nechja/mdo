//go:build unix

package osfs

import (
	"io/fs"
	"os"
	"syscall"
)

func matchOwner(tmp *os.File, original fs.FileInfo) error {
	st, ok := original.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	if int(st.Uid) == os.Geteuid() && int(st.Gid) == os.Getegid() {
		return nil
	}
	if err := tmp.Chown(int(st.Uid), int(st.Gid)); err != nil {
		if int(st.Uid) == os.Geteuid() {
			if tmp.Chown(-1, int(st.Gid)) == nil {
				return nil
			}
		}
		return errOwnership
	}
	return nil
}

func sharedInode(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink > 1
}
