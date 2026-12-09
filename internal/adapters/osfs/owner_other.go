//go:build !unix

package osfs

import (
	"io/fs"
	"os"
)

var newFileMode = fs.FileMode(0o644)

func matchOwner(*os.File, fs.FileInfo) error { return nil }

func sharedInode(fs.FileInfo) bool { return false }
