package vaultfile

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrOutside    = errors.New("outside the vault")
	ErrSymlink    = errors.New("a symbolic link")
	ErrNotPicture = errors.New("not a picture")
	ErrTooLarge   = errors.New("too large")
	ErrNotFile    = errors.New("not a regular file")
)

func Root(vault, document string) string {
	if vault != "" {
		if _, ok := Within(vault, document); ok {
			return vault
		}
	}
	return filepath.Dir(document)
}

func Within(root, path string) (string, bool) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	return real, inside(realRoot, real)
}

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

var mimes = map[string]string{"png": "image/png", "jpeg": "image/jpeg", "gif": "image/gif"}

func Picture(root, path string, limit int64) ([]byte, string, error) {
	real, ok := Within(root, path)
	if !ok {
		return nil, "", ErrOutside
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, "", ErrNotPicture
	}
	if info.Size() > limit {
		return nil, "", ErrTooLarge
	}
	data, err := os.ReadFile(real)
	if err != nil {
		return nil, "", err
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	mime, known := mimes[format]
	if err != nil || !known {
		return nil, "", ErrNotPicture
	}
	return data, mime, nil
}

func Target(root, path string) error {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ErrOutside
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ErrOutside
	}
	if info, err := os.Lstat(abs); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return ErrSymlink
	} else if err == nil && !info.Mode().IsRegular() {
		return ErrNotFile
	}
	dir := filepath.Dir(abs)
	for {
		if _, err := os.Lstat(dir); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ErrOutside
		}
		dir = parent
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || !inside(realRoot, real) {
		return ErrOutside
	}
	return nil
}

func Lexical(root, path string) bool {
	if root == "" {
		return false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	base, err := filepath.Abs(root)
	return err == nil && inside(base, abs)
}

func Check(check func(string) error, vault, path string) error {
	if Lexical(vault, path) {
		return check(path)
	}
	return Target(filepath.Dir(path), path)
}

func IsLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

func Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
