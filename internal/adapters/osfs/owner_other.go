//go:build !unix

package osfs

import (
	"io/fs"
	"os"
)

func matchOwner(*os.File, fs.FileInfo) error { return nil }

func sharedInode(fs.FileInfo) bool { return false }
