package app

import (
	"bytes"
	"io/fs"

	"mdoffice/internal/core/settings"
)

func (w *Workspace) ReadNoteFile(p string) (raw, text []byte, info fs.FileInfo, err error) {
	p = w.absolute(p)
	raw, info, err = w.readRaw(p)
	if err != nil {
		return nil, nil, nil, err
	}
	text, _, ok := decodeText(raw)
	if !ok || bytes.IndexByte(text, 0) >= 0 {
		return nil, nil, nil, &fs.PathError{Op: "open", Path: p, Err: ErrBinaryFile}
	}
	return raw, text, info, nil
}

func (w *Workspace) Settings() settings.Settings { return w.settings() }
