//go:build !unix && !windows

package osfs

import (
	"io/fs"
	"os"
)

var newFileMode = fs.FileMode(0o644)

func matchOwner(*os.File, fs.FileInfo) error { return nil }

func sharedInode(string, fs.FileInfo) bool { return false }
