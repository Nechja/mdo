package app

import (
	"errors"
	"io/fs"
	"path"

	"mdoffice/internal/ports"
)

func (w *Workspace) FS() ports.FS { return w.fs }

func (w *Workspace) RenameLeavingLinks(oldPath, newPath string) error {
	_, err := w.rename(oldPath, newPath, false)
	return err
}

func (w *Workspace) CreateNote(p string, data []byte) error {
	p = w.absolute(p)
	if w.Find(p) != nil {
		return &fs.PathError{Op: "create", Path: p, Err: ErrExists}
	}
	if err := w.CheckDerivedWrite(p); err != nil {
		return err
	}
	if err := w.fs.MkdirAll(path.Dir(p)); err != nil {
		return err
	}
	if err := ports.CreateExclusive(w.fs, p, data); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return &fs.PathError{Op: "create", Path: p, Err: ErrExists}
		}
		return err
	}
	info, _ := w.fs.Stat(p)
	w.indexNote(p, data, info)
	w.listings.added(p)
	return nil
}
