package osfs

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type FS struct {
	root string
}

func New(root string) *FS {
	if root == "" {
		root = "."
	}
	return &FS{root: filepath.Clean(root)}
}

func (f *FS) Root() string { return f.root }

func (f *FS) abs(p string) string {
	n := filepath.FromSlash(p)
	if filepath.IsAbs(n) {
		return filepath.Clean(n)
	}
	return filepath.Join(f.root, n)
}

func (f *FS) ReadFile(p string) ([]byte, error) { return os.ReadFile(f.abs(p)) }

func (f *FS) Stat(p string) (fs.FileInfo, error) { return os.Stat(f.abs(p)) }

func (f *FS) MkdirAll(p string) error { return os.MkdirAll(f.abs(p), 0o755) }

func (f *FS) Rename(oldPath, newPath string) error {
	return os.Rename(f.abs(oldPath), f.abs(newPath))
}

func (f *FS) Remove(p string) error { return os.Remove(f.abs(p)) }

func (f *FS) RemoveAll(p string) error { return os.RemoveAll(f.abs(p)) }

func (f *FS) WriteFile(p string, data []byte) error {
	target := f.abs(p)
	mode := fs.FileMode(0o644)
	exists := false
	if li, lerr := os.Lstat(target); lerr == nil {
		if li.Mode()&fs.ModeSymlink != 0 {
			if real, rerr := filepath.EvalSymlinks(target); rerr == nil {
				target = real
			}
		}
		if si, serr := os.Stat(target); serr == nil {
			if si.IsDir() {
				return &fs.PathError{Op: "write", Path: filepath.ToSlash(target), Err: errors.New("is a directory")}
			}
			mode, exists = si.Mode().Perm(), true
		}
	}
	if exists {
		probe, err := os.OpenFile(target, os.O_WRONLY, 0)
		if err != nil {
			return writeError(target, err)
		}
		probe.Close()
	}
	err := writeAtomically(target, data, mode)
	if err != nil && exists && errors.Is(err, fs.ErrPermission) {
		err = writeInPlace(target, data)
	}
	return writeError(target, err)
}

func writeError(target string, err error) error {
	if err == nil {
		return nil
	}
	cause := err
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	switch {
	case errors.As(err, &pathErr):
		cause = pathErr.Err
	case errors.As(err, &linkErr):
		cause = linkErr.Err
	}
	return &fs.PathError{Op: "write", Path: filepath.ToSlash(target), Err: cause}
}

func writeAtomically(target string, data []byte, mode fs.FileMode) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, target)
}

func writeInPlace(target string, data []byte) error {
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	if _, err = file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func (f *FS) ReadDir(dir string) ([]fs.FileInfo, error) {
	start := f.abs(dir)
	entries, err := os.ReadDir(start)
	if err != nil {
		return nil, err
	}
	out := make([]fs.FileInfo, 0, len(entries))
	for _, e := range entries {
		var info fs.FileInfo
		if e.Type()&fs.ModeSymlink != 0 {
			info, err = os.Stat(filepath.Join(start, e.Name()))
		} else {
			info, err = e.Info()
		}
		if err == nil && (info.IsDir() || info.Mode().IsRegular()) {
			out = append(out, info)
		}
	}
	return out, nil
}

func (f *FS) Walk(root string, fn func(path string, info fs.FileInfo) error) error {
	start := f.abs(root)
	info, err := os.Stat(start)
	if err != nil {
		return err
	}
	name := path.Clean(filepath.ToSlash(root))
	if name == "." {
		name = ""
	}
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return nil
		}
		err = fn(name, info)
	} else {
		top, rerr := filepath.EvalSymlinks(start)
		if rerr != nil {
			return rerr
		}
		err = walkDir(top, start, name, map[string]struct{}{}, fn)
	}
	if err == fs.SkipAll || err == fs.SkipDir {
		return nil
	}
	return err
}

func walkDir(top, dir, name string, seen map[string]struct{}, fn func(string, fs.FileInfo) error) error {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || !within(real, top) {
		return nil
	}
	if _, dup := seen[real]; dup {
		return nil
	}
	seen[real] = struct{}{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		nm := e.Name()
		full := filepath.Join(dir, nm)
		var info fs.FileInfo
		if e.Type()&fs.ModeSymlink != 0 {
			info, err = os.Stat(full)
		} else {
			info, err = e.Info()
		}
		if err != nil {
			continue
		}
		child := nm
		if name != "" {
			child = path.Join(name, nm)
		}
		switch {
		case info.IsDir():
			if strings.HasPrefix(nm, ".") {
				continue
			}
			if err := walkDir(top, full, child, seen, fn); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			if err := fn(child, info); err != nil {
				if err == fs.SkipDir {
					return nil
				}
				return err
			}
		}
	}
	return nil
}

func within(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

var errLinkLoop = errors.New("too many levels of symbolic links")

func (f *FS) Resolve(p string) (string, error) { return f.resolve(p, 0) }

func (f *FS) resolve(p string, depth int) (string, error) {
	if depth > 40 {
		return "", errLinkLoop
	}
	target := f.abs(p)
	rest := []string{}
	for {
		li, err := os.Lstat(target)
		if err == nil {
			if li.Mode()&fs.ModeSymlink != 0 {
				link, lerr := os.Readlink(target)
				if lerr != nil {
					return "", lerr
				}
				if !filepath.IsAbs(link) {
					link = filepath.Join(filepath.Dir(target), link)
				}
				resolved, rerr := f.resolve(filepath.ToSlash(link), depth+1)
				if rerr != nil {
					return "", rerr
				}
				return filepath.ToSlash(filepath.Join(append([]string{resolved}, rest...)...)), nil
			}
			real, rerr := filepath.EvalSymlinks(target)
			if rerr != nil {
				return "", rerr
			}
			return filepath.ToSlash(filepath.Join(append([]string{real}, rest...)...)), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(target)
		if parent == target {
			return filepath.ToSlash(filepath.Join(append([]string{target}, rest...)...)), nil
		}
		rest = append([]string{filepath.Base(target)}, rest...)
		target = parent
	}
}
