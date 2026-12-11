package history

import (
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"sync"

	"mdoffice/internal/ports"
)

const (
	suffix           = ".md"
	originFile       = "origin"
	straysFile       = "strays"
	longestExtension = 16
)

type privateFS interface {
	MkdirPrivate(path string) error
	WritePrivate(path string, data []byte) error
}

type Store struct {
	fs  ports.FS
	dir string

	mu   sync.Mutex
	exts map[string]string
}

func New(fsys ports.FS, stateDir string) *Store {
	return &Store{fs: fsys, dir: path.Join(stateDir, "history")}
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) folder(key string) string { return path.Join(s.dir, key) }

func (s *Store) file(key, name string) string {
	return path.Join(s.folder(key), name+s.extension(key))
}

func (s *Store) extension(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ext, ok := s.exts[key]; ok {
		return ext
	}
	origin, err := s.fs.ReadFile(path.Join(s.folder(key), originFile))
	if err != nil {
		return suffix
	}
	return s.remember(key, string(origin))
}

func (s *Store) remember(key, origin string) string {
	ext := extensionOf(origin)
	if s.exts == nil {
		s.exts = map[string]string{}
	}
	s.exts[key] = ext
	return ext
}

func extensionOf(origin string) string {
	ext := path.Ext(origin)
	if ext == "" || len(ext) > longestExtension {
		return suffix
	}
	for _, r := range ext[1:] {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '+') {
			return suffix
		}
	}
	return ext
}

func versionName(file string) (string, bool) {
	dot, dash := strings.LastIndexByte(file, '.'), strings.LastIndexByte(file, '-')
	if dot < 0 || dot < dash {
		return "", false
	}
	return file[:dot], true
}

func (s *Store) stored(key, name string) string {
	want := s.file(key, name)
	if _, err := s.fs.Stat(want); err == nil {
		return want
	}
	infos, err := s.fs.ReadDir(s.folder(key))
	if err != nil {
		return want
	}
	for _, info := range infos {
		if found, ok := versionName(info.Name()); ok && found == name && !info.IsDir() {
			return path.Join(s.folder(key), info.Name())
		}
	}
	return want
}

func (s *Store) mkdir(p string) error {
	if f, ok := s.fs.(privateFS); ok {
		return f.MkdirPrivate(p)
	}
	return s.fs.MkdirAll(p)
}

func (s *Store) ensure(key string) error {
	if err := s.mkdir(s.dir); err != nil {
		return err
	}
	return s.mkdir(s.folder(key))
}

func (s *Store) write(p string, data []byte) error {
	if f, ok := s.fs.(privateFS); ok {
		return f.WritePrivate(p, data)
	}
	return s.fs.WriteFile(p, data)
}

func (s *Store) List(key string) ([]ports.StoredVersion, error) {
	infos, err := s.fs.ReadDir(s.folder(key))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []ports.StoredVersion
	for _, info := range infos {
		if name, ok := versionName(info.Name()); ok && !info.IsDir() {
			out = append(out, ports.StoredVersion{Name: name, Size: info.Size()})
		}
	}
	return out, nil
}

func (s *Store) Read(key, name string) ([]byte, error) { return s.fs.ReadFile(s.stored(key, name)) }

func (s *Store) Write(key, name string, data []byte) error {
	if err := s.ensure(key); err != nil {
		return err
	}
	return s.write(s.file(key, name), data)
}

func (s *Store) Label(key, origin string) error {
	if err := s.ensure(key); err != nil {
		return err
	}
	s.mu.Lock()
	s.remember(key, origin)
	s.mu.Unlock()
	return s.write(path.Join(s.folder(key), originFile), []byte(origin))
}

func (s *Store) Origins() map[string]string {
	infos, err := s.fs.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, info := range infos {
		if !info.IsDir() {
			continue
		}
		data, _ := s.fs.ReadFile(path.Join(s.folder(info.Name()), originFile))
		out[info.Name()] = string(data)
	}
	return out
}

func (s *Store) Strays(key string) []string {
	data, err := s.fs.ReadFile(path.Join(s.folder(key), straysFile))
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func (s *Store) SetStrays(key string, origins []string) error {
	file := path.Join(s.folder(key), straysFile)
	if len(origins) == 0 {
		err := s.fs.Remove(file)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err == nil {
			s.dropIfEmpty(key)
		}
		return err
	}
	if err := s.ensure(key); err != nil {
		return err
	}
	return s.write(file, []byte(strings.Join(origins, "\n")+"\n"))
}

func (s *Store) dropIfEmpty(key string) {
	if infos, err := s.fs.ReadDir(s.folder(key)); err == nil && len(infos) == 0 {
		s.fs.Remove(s.folder(key))
	}
}

func (s *Store) forget(keys ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range keys {
		delete(s.exts, key)
	}
}

func (s *Store) Drop(key string) error {
	defer s.forget(key)
	infos, err := s.fs.ReadDir(s.folder(key))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, info := range infos {
		if !info.IsDir() {
			if err := s.fs.Remove(path.Join(s.folder(key), info.Name())); err != nil {
				return err
			}
		}
	}
	return s.fs.Remove(s.folder(key))
}

func (s *Store) Remove(key, name string) error {
	err := s.fs.Remove(s.stored(key, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Store) Move(from, to string) error {
	defer s.forget(from, to)
	if _, err := s.fs.Stat(s.folder(from)); err != nil {
		return nil
	}
	if _, err := s.fs.Stat(s.folder(to)); err == nil {
		return s.merge(from, to)
	}
	if err := s.mkdir(s.dir); err != nil {
		return err
	}
	err := ports.RenameNoReplace(s.fs, s.folder(from), s.folder(to))
	if errors.Is(err, fs.ErrExist) {
		return s.merge(from, to)
	}
	return err
}

func (s *Store) merge(from, to string) error {
	versions, err := s.List(from)
	if err != nil {
		return err
	}
	for _, v := range versions {
		if err := s.moveVersion(from, to, v.Name); err != nil {
			return err
		}
	}
	return s.Drop(from)
}

const mostRenames = 1000

func (s *Store) moveVersion(from, to, name string) error {
	source := s.stored(from, name)
	ext := path.Base(source)[len(name):]
	for n := 0; n < mostRenames; n++ {
		candidate, ok := laterName(name, n)
		if !ok {
			break
		}
		err := ports.RenameNoReplace(s.fs, source, path.Join(s.folder(to), candidate+ext))
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return &fs.PathError{Op: "move", Path: source, Err: fs.ErrExist}
}

func laterName(name string, n int) (string, bool) {
	if n == 0 {
		return name, true
	}
	digits := 0
	for digits < len(name) && name[digits] >= '0' && name[digits] <= '9' {
		digits++
	}
	stamp, err := strconv.ParseInt(name[:digits], 10, 64)
	if err != nil {
		return "", false
	}
	return strconv.FormatInt(stamp+int64(n), 10) + name[digits:], true
}
