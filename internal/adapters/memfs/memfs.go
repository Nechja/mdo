package memfs

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"mdoffice/internal/ports"
)

var (
	errIsDir    = errors.New("is a directory")
	errNotDir   = errors.New("not a directory")
	errNotEmpty = errors.New("directory not empty")
)

type node struct {
	data []byte
	dir  bool
	mode fs.FileMode
	mod  time.Time
}

type FS struct {
	mu    sync.RWMutex
	nodes map[string]*node
}

func New() *FS {
	return &FS{nodes: map[string]*node{}}
}

func FromMap(files map[string]string) *FS {
	f := New()
	for p, content := range files {
		f.MkdirAll(path.Dir(key(p)))
		if err := f.WriteFile(p, []byte(content)); err != nil {
			panic(err)
		}
	}
	return f
}

func key(p string) string {
	return path.Clean("/" + strings.ReplaceAll(p, "\\", "/"))[1:]
}

func pathErr(op, p string, err error) error {
	return &fs.PathError{Op: op, Path: p, Err: err}
}

func (f *FS) lookup(k string) *node {
	if k == "" {
		return &node{dir: true, mode: 0o755}
	}
	return f.nodes[k]
}

func (f *FS) parentOK(op, p, k string) error {
	parent := f.lookup(key(path.Dir("/" + k)))
	if parent == nil {
		return pathErr(op, p, fs.ErrNotExist)
	}
	if !parent.dir {
		return pathErr(op, p, errNotDir)
	}
	return nil
}

func (f *FS) ReadFile(p string) ([]byte, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	n := f.lookup(key(p))
	if n == nil {
		return nil, pathErr("open", p, fs.ErrNotExist)
	}
	if n.dir {
		return nil, pathErr("read", p, errIsDir)
	}
	return slices.Clone(n.data), nil
}

func (f *FS) WriteFile(p string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := key(p)
	if k == "" {
		return pathErr("write", p, errIsDir)
	}
	if err := f.parentOK("write", p, k); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if n := f.nodes[k]; n != nil {
		if n.dir {
			return pathErr("write", p, errIsDir)
		}
		mode = n.mode
	}
	f.nodes[k] = &node{data: slices.Clone(data), mode: mode, mod: time.Now()}
	return nil
}

func (f *FS) CreateExclusive(p string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := key(p)
	if k == "" || f.nodes[k] != nil {
		return pathErr("create", p, fs.ErrExist)
	}
	if err := f.parentOK("create", p, k); err != nil {
		return err
	}
	f.nodes[k] = &node{data: slices.Clone(data), mode: 0o644, mod: time.Now()}
	return nil
}

func (f *FS) WriteFileIf(p string, data []byte, unchanged func(current []byte) bool) error {
	current, err := f.ReadFile(p)
	if err != nil {
		return err
	}
	if !unchanged(current) {
		return pathErr("write", p, ports.ErrChangedMeanwhile)
	}
	return f.WriteFile(p, data)
}

func (f *FS) Stat(p string) (fs.FileInfo, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	k := key(p)
	n := f.lookup(k)
	if n == nil {
		return nil, pathErr("stat", p, fs.ErrNotExist)
	}
	return newInfo(k, n), nil
}

func (f *FS) MkdirAll(p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := key(p)
	if k == "" {
		return nil
	}
	for i := 0; i <= len(k); i++ {
		if i < len(k) && k[i] != '/' {
			continue
		}
		prefix := k[:i]
		n := f.nodes[prefix]
		if n == nil {
			f.nodes[prefix] = &node{dir: true, mode: 0o755, mod: time.Now()}
		} else if !n.dir {
			return pathErr("mkdir", p, errNotDir)
		}
	}
	return nil
}

func (f *FS) Rename(oldPath, newPath string) error {
	return f.rename(oldPath, newPath, false)
}

func (f *FS) RenameNoReplace(oldPath, newPath string) error {
	return f.rename(oldPath, newPath, true)
}

func (f *FS) rename(oldPath, newPath string, noReplace bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	ok, nk := key(oldPath), key(newPath)
	n := f.nodes[ok]
	if n == nil {
		if ok == "" {
			return pathErr("rename", oldPath, fs.ErrInvalid)
		}
		return pathErr("rename", oldPath, fs.ErrNotExist)
	}
	if nk == "" {
		return pathErr("rename", newPath, fs.ErrExist)
	}
	if err := f.parentOK("rename", newPath, nk); err != nil {
		return err
	}
	if ok == nk {
		return nil
	}
	if dst := f.nodes[nk]; dst != nil && (noReplace || dst.dir || n.dir) {
		return pathErr("rename", newPath, fs.ErrExist)
	}
	if n.dir {
		if strings.HasPrefix(nk, ok+"/") {
			return pathErr("rename", newPath, fs.ErrInvalid)
		}
		for k, child := range f.nodes {
			if strings.HasPrefix(k, ok+"/") {
				delete(f.nodes, k)
				f.nodes[nk+k[len(ok):]] = child
			}
		}
	}
	delete(f.nodes, ok)
	f.nodes[nk] = n
	return nil
}

func (f *FS) Remove(p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := key(p)
	n := f.nodes[k]
	if n == nil {
		if k == "" {
			return pathErr("remove", p, fs.ErrInvalid)
		}
		return pathErr("remove", p, fs.ErrNotExist)
	}
	if n.dir {
		for other := range f.nodes {
			if strings.HasPrefix(other, k+"/") {
				return pathErr("remove", p, errNotEmpty)
			}
		}
	}
	delete(f.nodes, k)
	return nil
}

type walkEntry struct {
	segs []string
	name string
	info fs.FileInfo
}

func (f *FS) Walk(root string, fn func(path string, info fs.FileInfo) error) error {
	name := path.Clean(root)
	if name == "." {
		name = ""
	}
	k := key(root)

	f.mu.RLock()
	rn := f.lookup(k)
	if rn == nil {
		f.mu.RUnlock()
		return pathErr("walk", root, fs.ErrNotExist)
	}
	if !rn.dir {
		info := newInfo(k, rn)
		f.mu.RUnlock()
		if err := fn(name, info); err != nil && err != fs.SkipAll && err != fs.SkipDir {
			return err
		}
		return nil
	}
	prefix := k
	if prefix != "" {
		prefix += "/"
	}
	var entries []walkEntry
	for p, n := range f.nodes {
		if n.dir || !strings.HasPrefix(p, prefix) {
			continue
		}
		segs := strings.Split(p[len(prefix):], "/")
		hidden := false
		for _, s := range segs[:len(segs)-1] {
			if strings.HasPrefix(s, ".") {
				hidden = true
				break
			}
		}
		if hidden {
			continue
		}
		entries = append(entries, walkEntry{segs: segs, name: path.Join(name, p[len(prefix):]), info: newInfo(p, n)})
	}
	f.mu.RUnlock()

	slices.SortFunc(entries, func(a, b walkEntry) int { return slices.Compare(a.segs, b.segs) })

	for i := 0; i < len(entries); i++ {
		err := fn(entries[i].name, entries[i].info)
		switch err {
		case nil:
		case fs.SkipAll:
			return nil
		case fs.SkipDir:
			dir := entries[i].segs[:len(entries[i].segs)-1]
			for i+1 < len(entries) && len(entries[i+1].segs) > len(dir) && slices.Equal(entries[i+1].segs[:len(dir)], dir) {
				i++
			}
		default:
			return err
		}
	}
	return nil
}

type info struct {
	name string
	size int64
	mode fs.FileMode
	mod  time.Time
	dir  bool
}

func newInfo(k string, n *node) info {
	name := path.Base(k)
	if k == "" {
		name = "/"
	}
	mode := n.mode
	if n.dir {
		mode |= fs.ModeDir
	}
	return info{name: name, size: int64(len(n.data)), mode: mode, mod: n.mod, dir: n.dir}
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return i.size }
func (i info) Mode() fs.FileMode  { return i.mode }
func (i info) ModTime() time.Time { return i.mod }
func (i info) IsDir() bool        { return i.dir }
func (i info) Sys() any           { return nil }

func (f *FS) ReadDir(dir string) ([]fs.FileInfo, error) {
	k := key(dir)
	f.mu.RLock()
	defer f.mu.RUnlock()
	n := f.lookup(k)
	if n == nil {
		return nil, pathErr("readdir", dir, fs.ErrNotExist)
	}
	if !n.dir {
		return nil, pathErr("readdir", dir, errNotDir)
	}
	prefix := k
	if prefix != "" {
		prefix += "/"
	}
	var out []fs.FileInfo
	for p, child := range f.nodes {
		if rest, ok := strings.CutPrefix(p, prefix); ok && rest != "" && !strings.Contains(rest, "/") {
			out = append(out, newInfo(p, child))
		}
	}
	slices.SortFunc(out, func(a, b fs.FileInfo) int { return strings.Compare(a.Name(), b.Name()) })
	return out, nil
}
