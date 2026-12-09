package app

import (
	"errors"
	"io/fs"
)

var ErrOutsideVault = errors.New("that path leads outside the notes folder")

type pathResolver interface {
	Resolve(path string) (string, error)
}

func (w *Workspace) CheckDerivedWrite(p string) error {
	p = w.absolute(p)
	if !isBelow(p, w.root) {
		return &fs.PathError{Op: "write", Path: p, Err: ErrOutsideVault}
	}
	resolver, ok := w.fs.(pathResolver)
	if !ok {
		return nil
	}
	root, err := resolver.Resolve(w.root)
	if err != nil {
		return &fs.PathError{Op: "write", Path: p, Err: err}
	}
	real, err := resolver.Resolve(p)
	if err != nil {
		return &fs.PathError{Op: "write", Path: p, Err: err}
	}
	if !isBelow(real, root) {
		return &fs.PathError{Op: "write", Path: p, Err: ErrOutsideVault}
	}
	return nil
}
