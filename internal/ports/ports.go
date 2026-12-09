package ports

import (
	"context"
	"io/fs"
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
