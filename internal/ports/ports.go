package ports

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"time"
)

type FS interface {
	ReadFile(path string) ([]byte, error)

	WriteFile(path string, data []byte) error
	Stat(path string) (fs.FileInfo, error)

	Walk(root string, fn func(path string, info fs.FileInfo) error) error
	ReadDir(dir string) ([]fs.FileInfo, error)
	MkdirAll(path string) error
	Rename(oldPath, newPath string) error
	Remove(path string) error
}

var ErrChangedMeanwhile = errors.New("the file changed while it was being written")

type CheckedWriter interface {
	WriteFileIf(path string, data []byte, unchanged func(current []byte) bool) error
}

func WriteFileIf(fsys FS, file string, data []byte, unchanged func(current []byte) bool) error {
	c, ok := fsys.(CheckedWriter)
	if !ok {
		return &fs.PathError{Op: "write", Path: file, Err: fmt.Errorf("no checked writes on this file system: %w", errors.ErrUnsupported)}
	}
	return c.WriteFileIf(file, data, unchanged)
}

type Clipboard interface {
	Read() (string, error)
	Write(text string) error
}

type GrammarIssue struct {
	Start, End  int
	Message     string
	Replacement string
}

type GrammarChecker interface {
	Check(ctx context.Context, text string) ([]GrammarIssue, error)

	Name() string
}

type Clock interface {
	Now() time.Time
}

type Opener interface {
	Open(target string) error
}

type Printer interface {
	Browser(configured string) string
	PDF(browser, page string, remote bool) ([]byte, error)
}

type VaultFiles interface {
	Root(vault, document string) string
	Picture(root, path string, limit int64) (data []byte, mime string, err error)
	CheckTarget(check func(string) error, vault, path string) error
	Lexical(root, path string) bool
	IsLink(path string) bool
	Exists(path string) bool
}

type Env func(key string) string

type Services struct {
	Opener     Opener
	Printer    Printer
	VaultFiles VaultFiles
	Updates    Updates
	Executable string
}

type PrivateWriter interface {
	MkdirPrivate(path string) error
	WritePrivate(path string, data []byte) error
}

func WritePrivately(fsys FS, file string, data []byte) error {
	f, ok := fsys.(PrivateWriter)
	if !ok {
		return errors.New("no private file writes on this file system: " + file)
	}
	if err := f.MkdirPrivate(path.Dir(file)); err != nil {
		return err
	}
	return f.WritePrivate(file, data)
}

type WriteChecker interface {
	CanWrite(path string) bool
}

func CanWrite(fsys FS, path string) bool {
	if c, ok := fsys.(WriteChecker); ok {
		return c.CanWrite(path)
	}
	info, err := fsys.Stat(path)
	return err == nil && info.Mode().Perm()&0o222 != 0
}

type ExclusiveCreator interface {
	CreateExclusive(path string, data []byte) error
}

func CreateExclusive(fsys FS, file string, data []byte) error {
	c, ok := fsys.(ExclusiveCreator)
	if !ok {
		return errors.New("no exclusive file creation on this file system: " + file)
	}
	return c.CreateExclusive(file, data)
}

type NoReplaceRenamer interface {
	RenameNoReplace(oldPath, newPath string) error
}

func RenameNoReplace(fsys FS, oldPath, newPath string) error {
	r, ok := fsys.(NoReplaceRenamer)
	if !ok {
		return &fs.PathError{Op: "rename", Path: newPath, Err: fmt.Errorf("no safe rename on this file system: %w", errors.ErrUnsupported)}
	}
	return r.RenameNoReplace(oldPath, newPath)
}
