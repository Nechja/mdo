package history

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	"mdoffice/internal/ports"
)

const (
	suffix     = ".md"
	originFile = "origin"
)

type privateFS interface {
	MkdirPrivate(path string) error
	WritePrivate(path string, data []byte) error
}

type Store struct {
	fs  ports.FS
	dir string
}

func New(fsys ports.FS, stateDir string) *Store {
	return &Store{fs: fsys, dir: path.Join(stateDir, "history")}
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) folder(key string) string { return path.Join(s.dir, key) }

func (s *Store) file(key, name string) string { return path.Join(s.folder(key), name+suffix) }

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
		if name, ok := strings.CutSuffix(info.Name(), suffix); ok && !info.IsDir() {
			out = append(out, ports.StoredVersion{Name: name, Size: info.Size()})
		}
	}
	return out, nil
}

func (s *Store) Read(key, name string) ([]byte, error) { return s.fs.ReadFile(s.file(key, name)) }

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

func (s *Store) Drop(key string) error {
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
	err := s.fs.Remove(s.file(key, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Store) Move(from, to string) error {
	if _, err := s.fs.Stat(s.folder(from)); err != nil {
		return nil
	}
	if _, err := s.fs.Stat(s.folder(to)); err == nil {
		return s.merge(from, to)
	}
	if err := s.mkdir(s.dir); err != nil {
		return err
	}
	return s.fs.Rename(s.folder(from), s.folder(to))
}

func (s *Store) merge(from, to string) error {
	versions, err := s.List(from)
	if err != nil {
		return err
	}
	for _, v := range versions {
		if err := s.fs.Rename(s.file(from, v.Name), s.file(to, v.Name)); err != nil {
			return err
		}
	}
	return s.Drop(from)
}
