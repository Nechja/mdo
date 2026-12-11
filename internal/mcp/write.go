package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"mdoffice/internal/app"
	"mdoffice/internal/core/history"
)

func WriteTools(env *Env) []Tool {
	return []Tool{
		createNoteTool(env),
		appendToNoteTool(env),
		addTaskTool(env),
		setTaskTool(env),
		replaceInNoteTool(env),
		restoreVersionTool(env),
		renameNoteTool(env),
	}
}

func writeTool(name, title, description, schema string, destructive, idempotent bool, call func(ctx context.Context, args json.RawMessage) (Result, error)) Tool {
	return Tool{
		Name:        name,
		Title:       title,
		Description: description,
		InputSchema: json.RawMessage(schema),
		Annotations: Annotations{Title: title, DestructiveHint: destructive, IdempotentHint: idempotent},
		Call: func(ctx context.Context, args json.RawMessage) (Result, error) {
			result, err := call(ctx, args)
			if err != nil {
				return refusedOr(err)
			}
			return result, nil
		},
	}
}

func written(env *Env, abs, hash, message string, extra map[string]any) Result {
	out := map[string]any{"path": env.Workspace.Rel(abs), "content_hash": hash}
	for k, v := range extra {
		out[k] = v
	}
	r := Text(message + " content_hash: " + hash)
	r.StructuredContent = out
	return r
}

func historyReady(env *Env) error {
	ws := env.Workspace
	if !ws.KeepsVersions() {
		return refuse("Local History is off, so MDO will not change notes. Turn Local History on to allow writes.")
	}
	if err := ws.HistoryError(); err != nil {
		return refuse("Local History is failing (%v), so MDO will not change notes until it works again.", err)
	}
	return nil
}

var (
	errChangedMeanwhile = errors.New("changed meanwhile")
	errExists           = errors.New("exists")
)

func editNote(env *Env, abs, expectedHash string, reason history.Reason, change func(text []byte) ([]byte, error)) (string, error) {
	if err := historyReady(env); err != nil {
		return "", err
	}
	n, err := loadNote(env, abs)
	if err != nil {
		return "", err
	}
	if err := expect(n, expectedHash); err != nil {
		return "", err
	}
	text := []byte(n.text)
	var inner error
	err = env.Workspace.RewriteNote(abs, func(old []byte) []byte {
		if !bytes.Equal(old, text) {
			inner = errChangedMeanwhile
			return nil
		}
		next, err := change(old)
		if err != nil {
			inner = err
			return nil
		}
		if reason != "" && next != nil && !bytes.Equal(next, old) {
			if err := env.Workspace.KeepVersion(abs, old, reason); err != nil {
				inner = errors.Join(app.ErrNotKept, err)
				return nil
			}
		}
		return next
	})
	if inner != nil {
		err = inner
	}
	if err != nil {
		return "", writeRefusal(env, abs, err)
	}
	after, err := loadNote(env, abs)
	if err != nil {
		return "", err
	}
	return after.hash(), nil
}

func createNote(env *Env, abs, text string) (string, error) {
	if err := historyReady(env); err != nil {
		return "", err
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := env.Workspace.CreateNote(abs, []byte(text)); err != nil {
		if errors.Is(err, app.ErrExists) {
			return "", errors.Join(errExists, refuse("%s already exists, and MDO never overwrites a file when creating a note.", env.Workspace.Rel(abs)))
		}
		return "", writeRefusal(env, abs, err)
	}
	return ContentHash([]byte(text)), nil
}

func writeRefusal(env *Env, abs string, err error) error {
	rel := env.Workspace.Rel(abs)
	switch {
	case IsRefusal(err):
		return err
	case errors.Is(err, errChangedMeanwhile), errors.Is(err, app.ErrChangedOnDisk):
		return refuse("%s changed while MDO was writing it, so nothing was written. Read it again and retry.", rel)
	case errors.Is(err, app.ErrNotKept):
		return refuse("%s could not be kept in Local History first, so nothing was written.", rel)
	case errors.Is(err, app.ErrNoteOpen):
		return refuse("%s is open in an MDO tab; change it there instead.", rel)
	case errors.Is(err, app.ErrStillWriting):
		return refuse("MDO is still saving this folder; try again in a moment.")
	case errors.Is(err, app.ErrOutsideVault):
		return refuse("%s leads outside the notes folder.", rel)
	}
	return err
}
