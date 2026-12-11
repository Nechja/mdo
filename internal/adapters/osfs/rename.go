package osfs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var errNoSafeRename = errors.New("this file system cannot rename without risking a file already there; nothing was moved")

var (
	renameNoReplace    = sysRenameNoReplace
	oneEntryUnderCases = oneEntryUnderTwoCases
)

func (f *FS) RenameNoReplace(oldPath, newPath string) error {
	from, to := f.abs(oldPath), f.abs(newPath)
	if from == to {
		return nil
	}
	err := moveNoReplace(from, to)
	if errors.Is(err, fs.ErrExist) && oneEntryUnderCases(from, to) {
		return os.Rename(from, to)
	}
	return err
}

func oneEntryUnderTwoCases(from, to string) bool {
	if !strings.EqualFold(from, to) {
		return false
	}
	fi, err := os.Lstat(from)
	if err != nil {
		return false
	}
	ti, err := os.Lstat(to)
	if err != nil || !os.SameFile(fi, ti) {
		return false
	}
	entries, err := os.ReadDir(filepath.Dir(to))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Name() == filepath.Base(to) {
			return false
		}
	}
	return true
}

func moveNoReplace(from, to string) error {
	err := renameNoReplace(from, to)
	if err == nil {
		return nil
	}
	if !renameUnsupported(err) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return linkThenRemove(from, to)
}

func renameUnsupported(err error) bool {
	return errors.Is(err, errors.ErrUnsupported) || errors.Is(err, syscall.ENOSYS) || errors.Is(err, syscall.EINVAL)
}

func linkThenRemove(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: errNoSafeRename}
	}
	if err := os.Link(from, to); err != nil {
		return err
	}
	if err := os.Remove(from); err != nil {
		os.Remove(to)
		return err
	}
	return nil
}
