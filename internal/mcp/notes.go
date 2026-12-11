package mcp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"

	"mdoffice/internal/app"
)

func ContentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func decodeArgs(args json.RawMessage, into any) error {
	args = bytes.TrimSpace(args)
	if len(args) == 0 || string(args) == "null" {
		return nil
	}
	if err := json.Unmarshal(args, into); err != nil {
		return refuse("The arguments could not be read: %v.", err)
	}
	return nil
}

func refusedOr(err error) (Result, error) {
	if IsRefusal(err) {
		return Fail(err.Error()), nil
	}
	return Result{}, err
}

func structured(v any) (Result, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return Result{}, err
	}
	return Result{Content: []Content{{Type: "text", Text: string(data)}}, StructuredContent: v}, nil
}

type noteFile struct {
	abs, rel string
	raw      []byte
	text     string
	info     fs.FileInfo
}

func (n noteFile) hash() string { return ContentHash(n.raw) }

func loadNote(env *Env, abs string) (noteFile, error) {
	rel := env.Workspace.Rel(abs)
	raw, text, info, err := env.Workspace.ReadNoteFile(abs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return noteFile{}, refuse("There is no note at %s.", rel)
	case errors.Is(err, app.ErrIsDirectory):
		return noteFile{}, refuse("%s is a folder; use list_notes to see what is in it.", rel)
	case errors.Is(err, app.ErrBinaryFile):
		return noteFile{}, refuse("%s does not look like text.", rel)
	case errors.Is(err, app.ErrFileTooBig), errors.Is(err, app.ErrNotRegular):
		return noteFile{}, refuse("%s cannot be used: %v.", rel, errors.Unwrap(err))
	case errors.Is(err, fs.ErrPermission):
		return noteFile{}, refuse("%s cannot be read: permission denied.", rel)
	case err != nil:
		return noteFile{}, err
	}
	if err := Readable(env, abs, raw); err != nil {
		return noteFile{}, err
	}
	if err := Readable(env, abs, text); err != nil {
		return noteFile{}, err
	}
	return noteFile{abs: abs, rel: rel, raw: raw, text: string(text), info: info}, nil
}

func openNote(env *Env, p string) (noteFile, error) {
	abs, err := VaultPath(env, p)
	if err != nil {
		return noteFile{}, err
	}
	return loadNote(env, abs)
}

func expect(n noteFile, expectedHash string) error {
	want := strings.TrimSpace(expectedHash)
	if want != "" && n.hash() != want {
		return refuse("%s changed since it was read (its content_hash is now %s). Read it again before changing it.", n.rel, n.hash())
	}
	return nil
}
