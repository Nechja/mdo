package app

import (
	"bytes"
	"errors"
	"io/fs"

	"mdoffice/internal/core/history"
	"mdoffice/internal/ports"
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
	old, info, enc, err := w.readText(p)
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
	if err := w.replaceIfUnchanged(p, encodeText(next, enc), old, info); err != nil {
		return err
	}
	info, _ = w.fs.Stat(p)
	w.indexNote(p, next, info)
	return nil
}

func (w *Workspace) replaceIfUnchanged(p string, data, old []byte, info fs.FileInfo) error {
	checked, ok := w.fs.(ports.CheckedWriter)
	if !ok {
		if w.changedSince(p, snapshotOf(old, info)) {
			return &fs.PathError{Op: "write", Path: p, Err: ErrChangedOnDisk}
		}
		return w.fs.WriteFile(p, data)
	}
	err := checked.WriteFileIf(p, data, func(current []byte) bool {
		text, _, ok := decodeText(current)
		return ok && bytes.Equal(text, old)
	})
	if errors.Is(err, ports.ErrChangedMeanwhile) {
		return &fs.PathError{Op: "write", Path: p, Err: ErrChangedOnDisk}
	}
	return err
}
