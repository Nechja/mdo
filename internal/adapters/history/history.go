package history

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	"mdoffice/internal/ports"
)

const suffix = ".md"

type Store struct {
	fs  ports.FS
	dir string
}

func New(fsys ports.FS, stateDir string) *Store {
	return &Store{fs: fsys, dir: path.Join(stateDir, "history")}
}

func (s *Store) folder(key string) string { return path.Join(s.dir, key) }

func (s *Store) file(key, name string) string { return path.Join(s.folder(key), name+suffix) }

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
	if err := s.fs.MkdirAll(s.folder(key)); err != nil {
		return err
	}
	return s.fs.WriteFile(s.file(key, name), data)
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
		return nil
	}
	if err := s.fs.MkdirAll(s.dir); err != nil {
		return err
	}
	return s.fs.Rename(s.folder(from), s.folder(to))
}
