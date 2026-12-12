package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"mdoffice/internal/app"
	"mdoffice/internal/core/history"
)

func createNoteTool(env *Env) Tool {
	return writeTool("create_note", "Create note",
		"Create a new note at a path relative to the notes folder, with the given text. Missing parent folders inside the notes folder are created. A path without an extension gets .md. An existing file is never overwritten: with if_missing true (the default) the call is refused when the file exists; with if_missing false it returns the existing note's content_hash unchanged. Returns the new content_hash.",
		`{"type":"object","properties":{"path":{"type":"string","description":"Path relative to the notes folder, with forward slashes."},"text":{"type":"string","description":"The note's text."},"if_missing":{"type":"boolean","default":true,"description":"Refuse when the file already exists (true) or report it unchanged (false)."}},"required":["path","text"],"additionalProperties":false}`,
		false, false,
		func(ctx context.Context, args json.RawMessage) (Result, error) {
			var in struct {
				Path      string `json:"path"`
				Text      string `json:"text"`
				IfMissing *bool  `json:"if_missing"`
			}
			if err := decodeArgs(args, &in); err != nil {
				return Result{}, err
			}
			if err := historyReady(env); err != nil {
				return Result{}, err
			}
			abs, err := newNotePath(env, in.Path)
			if err != nil {
				return Result{}, err
			}
			rel := env.Workspace.Rel(abs)
			if _, err := env.Workspace.FS().Stat(abs); err == nil {
				if in.IfMissing == nil || *in.IfMissing {
					return Result{}, refuse("%s already exists, and create_note never overwrites a file.", rel)
				}
				n, err := loadNote(env, abs)
				if err != nil {
					return Result{}, err
				}
				return written(env, abs, n.hash(), rel+" already exists; nothing was changed.", map[string]any{"created": false}), nil
			}
			hash, err := createNote(env, abs, in.Text)
			if errors.Is(err, errExists) && in.IfMissing != nil && !*in.IfMissing {
				n, err := loadNote(env, abs)
				if err != nil {
					return Result{}, err
				}
				return written(env, abs, n.hash(), rel+" already exists; nothing was changed.", map[string]any{"created": false}), nil
			}
			if err != nil {
				return Result{}, err
			}
			return written(env, abs, hash, "Created "+rel+".", map[string]any{"created": true}), nil
		})
}

func appendToNoteTool(env *Env) Tool {
	return writeTool("append_to_note", "Append to note",
		"Append text to the end of a note, or to the end of the section under a heading when heading is given. The note's line endings, byte order mark and encoding are kept. The current text is kept in Local History first. Pass expected_hash from an earlier read to refuse if the note changed since. Returns the new content_hash.",
		`{"type":"object","properties":{"path":{"type":"string"},"text":{"type":"string"},"heading":{"type":"string","description":"Heading text, with or without the leading #s; the text goes at the end of its section."},"expected_hash":{"type":"string"}},"required":["path","text"],"additionalProperties":false}`,
		false, false,
		func(ctx context.Context, args json.RawMessage) (Result, error) {
			var in struct {
				Path         string `json:"path"`
				Text         string `json:"text"`
				Heading      string `json:"heading"`
				ExpectedHash string `json:"expected_hash"`
			}
			if err := decodeArgs(args, &in); err != nil {
				return Result{}, err
			}
			if in.Text == "" {
				return Result{}, refuse("There is no text to append.")
			}
			abs, err := notePath(env, in.Path)
			if err != nil {
				return Result{}, err
			}
			line := 0
			hash, err := editNote(env, abs, in.ExpectedHash, history.BeforeEditing, func(old []byte) ([]byte, error) {
				n := splitNote(old)
				at, err := n.sectionEnd(in.Heading)
				if err != nil {
					return nil, err
				}
				n.insert(at, inputLines(in.Text))
				line = at + 1
				return n.bytes(), nil
			})
			if err != nil {
				return Result{}, err
			}
			return written(env, abs, hash, fmt.Sprintf("Appended to %s at line %d.", env.Workspace.Rel(abs), line), map[string]any{"line": line}), nil
		})
}

func addTaskTool(env *Env) Tool {
	return writeTool("add_task", "Add task",
		"Add an open task (- [ ] text) to a note, at the end or at the end of a heading's section. Without a path the task goes to today's daily note, which is created from the daily template the same way MDO's Open Today's Note does. Returns the note's path, the task's line and the new content_hash.",
		`{"type":"object","properties":{"path":{"type":"string","description":"Note to add to; omit for today's daily note."},"text":{"type":"string","description":"The task text, one line."},"heading":{"type":"string"}},"required":["text"],"additionalProperties":false}`,
		false, false,
		func(ctx context.Context, args json.RawMessage) (Result, error) {
			var in struct {
				Path    string `json:"path"`
				Text    string `json:"text"`
				Heading string `json:"heading"`
			}
			if err := decodeArgs(args, &in); err != nil {
				return Result{}, err
			}
			text := strings.TrimSpace(in.Text)
			if text == "" || strings.ContainsAny(text, "\r\n") {
				return Result{}, refuse("A task needs one line of text.")
			}
			if err := historyReady(env); err != nil {
				return Result{}, err
			}
			var abs string
			var err error
			if strings.TrimSpace(in.Path) == "" {
				abs, err = todayNote(env)
			} else {
				abs, err = notePath(env, in.Path)
			}
			if err != nil {
				return Result{}, err
			}
			line := 0
			hash, err := editNote(env, abs, "", history.BeforeEditing, func(old []byte) ([]byte, error) {
				n := splitNote(old)
				at, err := n.sectionEnd(in.Heading)
				if err != nil {
					return nil, err
				}
				n.insert(at, []string{"- [ ] " + text})
				line = at + 1
				return n.bytes(), nil
			})
			if err != nil {
				return Result{}, err
			}
			return written(env, abs, hash, fmt.Sprintf("Added the task to %s at line %d.", env.Workspace.Rel(abs), line), map[string]any{"line": line}), nil
		})
}

func setTaskTool(env *Env) Tool {
	return writeTool("set_task", "Check or uncheck task",
		"Check or uncheck the task on one line of a note (lines count from 1). One of text or expected_hash is required, and both may be given: text is the task's text as last read, without the checkbox (open_tasks returns it as task); expected_hash is the content_hash from an earlier read. The call is refused if that line is no longer a task, if its text differs from text, or if the note changed since expected_hash. Returns the new content_hash.",
		`{"type":"object","properties":{"path":{"type":"string"},"line":{"type":"integer","minimum":1},"done":{"type":"boolean"},"text":{"type":"string","description":"The task text expected on that line. Required unless expected_hash is given."},"expected_hash":{"type":"string","description":"content_hash from an earlier read. Required unless text is given."}},"required":["path","line","done"],"additionalProperties":false}`,
		false, true,
		func(ctx context.Context, args json.RawMessage) (Result, error) {
			var in struct {
				Path         string `json:"path"`
				Line         int    `json:"line"`
				Done         bool   `json:"done"`
				Text         string `json:"text"`
				ExpectedHash string `json:"expected_hash"`
			}
			if err := decodeArgs(args, &in); err != nil {
				return Result{}, err
			}
			abs, err := notePath(env, in.Path)
			if err != nil {
				return Result{}, err
			}
			want := strings.TrimSpace(in.Text)
			if want == "" && strings.TrimSpace(in.ExpectedHash) == "" {
				return Result{}, refuse("Give the task's text or the note's expected_hash, so a line that moved is not checked by mistake.")
			}
			hash, err := editNote(env, abs, in.ExpectedHash, history.BeforeEditing, func(old []byte) ([]byte, error) {
				n := splitNote(old)
				if in.Line < 1 || in.Line > len(n.lines) {
					return nil, refuse("Line %d is not in this note; it has %d lines.", in.Line, len(n.lines))
				}
				t, ok := parseTask(n.lines[in.Line-1])
				if !ok {
					return nil, refuse("Line %d is not a task; read the note again.", in.Line)
				}
				if want != "" && t.text != want {
					return nil, refuse("Line %d is no longer the task %q; read the note again.", in.Line, want)
				}
				n.lines[in.Line-1] = t.checked(n.lines[in.Line-1], in.Done)
				return n.bytes(), nil
			})
			if err != nil {
				return Result{}, err
			}
			state := "unchecked"
			if in.Done {
				state = "checked"
			}
			return written(env, abs, hash, fmt.Sprintf("Task on line %d of %s is %s.", in.Line, env.Workspace.Rel(abs), state), map[string]any{"line": in.Line, "done": in.Done}), nil
		})
}

func replaceInNoteTool(env *Env) Tool {
	return writeTool("replace_in_note", "Replace text in note",
		"Replace old_text with new_text in a note. old_text must occur exactly once, and expected_hash from an earlier read is required. The current text is kept in Local History first. Returns the line that changed and the new content_hash.",
		`{"type":"object","properties":{"path":{"type":"string"},"old_text":{"type":"string"},"new_text":{"type":"string"},"expected_hash":{"type":"string"}},"required":["path","old_text","new_text","expected_hash"],"additionalProperties":false}`,
		true, false,
		func(ctx context.Context, args json.RawMessage) (Result, error) {
			var in struct {
				Path         string `json:"path"`
				OldText      string `json:"old_text"`
				NewText      string `json:"new_text"`
				ExpectedHash string `json:"expected_hash"`
			}
			if err := decodeArgs(args, &in); err != nil {
				return Result{}, err
			}
			if strings.TrimSpace(in.ExpectedHash) == "" {
				return Result{}, refuse("expected_hash is required; read the note first.")
			}
			if in.OldText == "" {
				return Result{}, refuse("old_text is empty.")
			}
			abs, err := notePath(env, in.Path)
			if err != nil {
				return Result{}, err
			}
			line := 0
			hash, err := editNote(env, abs, in.ExpectedHash, history.BeforeReplacing(in.OldText, in.NewText), func(old []byte) ([]byte, error) {
				next, changedLine, err := replaceOnce(old, env.Workspace.Rel(abs), in.OldText, in.NewText)
				line = changedLine
				return next, err
			})
			if err != nil {
				return Result{}, err
			}
			return written(env, abs, hash, fmt.Sprintf("Replaced the text on line %d of %s.", line, env.Workspace.Rel(abs)), map[string]any{"line": line}), nil
		})
}

func replaceOnce(old []byte, rel, find, with string) ([]byte, int, error) {
	text := string(old)
	if splitNote(old).eol == "\r\n" {
		with = crlf(with)
		if strings.Count(text, find) == 0 {
			find = crlf(find)
		}
	}
	switch count := strings.Count(text, find); count {
	case 0:
		return nil, 0, refuse("old_text does not occur in %s; nothing was changed.", rel)
	case 1:
	default:
		return nil, 0, refuse("old_text occurs %d times in %s; include more of the surrounding text so it occurs once.", count, rel)
	}
	at := strings.Index(text, find)
	line := strings.Count(strings.TrimPrefix(text[:at], byteOrderMark), "\n") + 1
	return []byte(text[:at] + with + text[at+len(find):]), line, nil
}

func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

func restoreVersionTool(env *Env) Tool {
	return writeTool("restore_version", "Restore Local History version",
		"Restore a note to a version from its Local History. The current text is kept in Local History first, so the restore can itself be undone by restoring that version. expected_hash from an earlier read is required. Returns the new content_hash.",
		`{"type":"object","properties":{"path":{"type":"string"},"version_id":{"type":"string"},"expected_hash":{"type":"string"}},"required":["path","version_id","expected_hash"],"additionalProperties":false}`,
		true, false,
		func(ctx context.Context, args json.RawMessage) (Result, error) {
			var in struct {
				Path         string `json:"path"`
				VersionID    string `json:"version_id"`
				ExpectedHash string `json:"expected_hash"`
			}
			if err := decodeArgs(args, &in); err != nil {
				return Result{}, err
			}
			if strings.TrimSpace(in.ExpectedHash) == "" {
				return Result{}, refuse("expected_hash is required; read the note first.")
			}
			abs, err := notePath(env, in.Path)
			if err != nil {
				return Result{}, err
			}
			if err := historyReady(env); err != nil {
				return Result{}, err
			}
			data, err := readHistoryVersion(env, abs, in.VersionID)
			if err != nil {
				return Result{}, err
			}
			if err := Readable(env, abs, data); err != nil {
				return Result{}, err
			}
			hash, err := editNote(env, abs, in.ExpectedHash, history.BeforeRestore, func(old []byte) ([]byte, error) {
				return data, nil
			})
			if err != nil {
				return Result{}, err
			}
			return written(env, abs, hash, fmt.Sprintf("Restored %s to version %s; the text it replaced is in Local History.", env.Workspace.Rel(abs), in.VersionID), nil), nil
		})
}

func readHistoryVersion(env *Env, abs, versionID string) ([]byte, error) {
	for _, v := range env.Workspace.Versions(abs) {
		if v.ID == versionID {
			return env.Workspace.ReadVersion(abs, v)
		}
	}
	return nil, refuse("%s has no Local History version %q.", env.Workspace.Rel(abs), versionID)
}

func renameNoteTool(env *Env) Tool {
	return writeTool("rename_note", "Rename note",
		"Rename or move a note inside the notes folder. With update_links true (the default) links to it in other notes are updated the way MDO's own rename does; each changed note is kept in Local History first and written only if unchanged meanwhile. Refused if new_path exists.",
		`{"type":"object","properties":{"path":{"type":"string"},"new_path":{"type":"string"},"update_links":{"type":"boolean","default":true}},"required":["path","new_path"],"additionalProperties":false}`,
		true, false,
		func(ctx context.Context, args json.RawMessage) (Result, error) {
			var in struct {
				Path        string `json:"path"`
				NewPath     string `json:"new_path"`
				UpdateLinks *bool  `json:"update_links"`
			}
			if err := decodeArgs(args, &in); err != nil {
				return Result{}, err
			}
			if err := historyReady(env); err != nil {
				return Result{}, err
			}
			from, err := notePath(env, in.Path)
			if err != nil {
				return Result{}, err
			}
			to, err := notePath(env, in.NewPath)
			if err != nil {
				return Result{}, err
			}
			if _, err := newNotePath(env, env.Workspace.Rel(to)); err != nil {
				return Result{}, err
			}
			n, err := loadNote(env, from)
			if err != nil {
				return Result{}, err
			}
			if _, err := env.Workspace.FS().Stat(to); err == nil {
				return Result{}, refuse("%s already exists; rename_note never overwrites a file.", env.Workspace.Rel(to))
			}
			if err := env.Workspace.KeepVersion(from, []byte(n.text), history.BeforeBulk); err != nil {
				return Result{}, refuse("%s could not be kept in Local History first, so it was not renamed.", env.Workspace.Rel(from))
			}
			if in.UpdateLinks != nil && !*in.UpdateLinks {
				if err := env.Workspace.RenameLeavingLinks(from, to); err != nil {
					return Result{}, renameRefusal(env, to, err)
				}
				return renamed(env, from, to, nil, 0)
			}
			if err := env.Workspace.ScanVault(ctx); err != nil {
				return Result{}, err
			}
			result, err := env.Workspace.Rename(from, to)
			var partly *app.LinksNotUpdatedError
			if errors.As(err, &partly) {
				r, _ := renamed(env, from, to, result.UpdatedFiles, result.UpdatedLinks)
				r.IsError = true
				r.Content[0].Text += " Links in " + strings.Join(partly.Files, ", ") + " were not updated because they could not be written safely: " + writeRefusal(env, to, partly.Err).Error()
				return r, nil
			}
			if err != nil {
				return Result{}, renameRefusal(env, to, err)
			}
			return renamed(env, from, to, result.UpdatedFiles, result.UpdatedLinks)
		})
}

func renameRefusal(env *Env, to string, err error) error {
	switch {
	case errors.Is(err, app.ErrExists):
		return refuse("%s already exists; rename_note never overwrites a file.", env.Workspace.Rel(to))
	case errors.Is(err, fs.ErrNotExist):
		return refuse("The note to rename does not exist.")
	}
	return writeRefusal(env, to, err)
}

func renamed(env *Env, from, to string, files []string, links int) (Result, error) {
	raw, _, _, err := env.Workspace.ReadNoteFile(to)
	if err != nil {
		return Result{}, err
	}
	updated := make([]string, len(files))
	for i, f := range files {
		updated[i] = env.Workspace.Rel(f)
	}
	hash := ContentHash(raw)
	message := fmt.Sprintf("Renamed %s to %s; updated %d links in %d notes.", env.Workspace.Rel(from), env.Workspace.Rel(to), links, len(files))
	var notMoved *app.HistoryNotMovedError
	if errors.As(env.Workspace.HistoryMoveError(), &notMoved) {
		message += " Its earlier versions could not move with it (" + notMoved.Err.Error() + "); they are still kept and still listed for the new name."
	}
	return written(env, to, hash, message, map[string]any{"old_path": env.Workspace.Rel(from), "updated_files": updated, "updated_links": links}), nil
}
