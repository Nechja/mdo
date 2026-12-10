package app

import (
	"bytes"
	"errors"
	"io/fs"

	"mdoffice/internal/core/history"
)

var ErrNoteOpen = errors.New("the note is open in a tab")

func (w *Workspace) RewriteNote(p string, change func(old []byte) []byte) error {
	p = w.absolute(p)
	if w.Find(p) != nil {
		return &fs.PathError{Op: "write", Path: p, Err: ErrNoteOpen}
	}
	if err := w.CheckDerivedWrite(p); err != nil {
		return err
	}
	if !w.WaitAutosaves() {
		return ErrStillWriting
	}
	old, info, err := w.readDocumentFile(p)
	if err != nil {
		return err
	}
	next := change(old)
	if next == nil || bytes.Equal(next, old) {
		return nil
	}
	if err := w.keepVersion(p, old, history.BeforeBulk); err != nil {
		return &fs.PathError{Op: "write", Path: p, Err: errors.Join(ErrNotKept, err)}
	}
	if w.changedSince(p, snapshotOf(old, info)) {
		return &fs.PathError{Op: "write", Path: p, Err: ErrChangedOnDisk}
	}
	if err := w.fs.WriteFile(p, next); err != nil {
		return err
	}
	info, _ = w.fs.Stat(p)
	w.indexNote(p, next, info)
	return nil
}
