package mcp

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/filename"
	"mdoffice/internal/core/secrets"
	"mdoffice/internal/core/settings"
)

type Refusal struct{ Reason string }

func (r *Refusal) Error() string { return r.Reason }

func refuse(format string, args ...any) error {
	return &Refusal{Reason: fmt.Sprintf(format, args...)}
}

func IsRefusal(err error) bool {
	var r *Refusal
	return errors.As(err, &r)
}

func VaultPath(env *Env, p string) (string, error) {
	raw := strings.TrimSpace(p)
	if strings.ContainsRune(raw, 0) {
		return "", refuse("That path is not allowed.")
	}
	slashed := strings.ReplaceAll(raw, "\\", "/")
	if path.IsAbs(slashed) || filepath.IsAbs(raw) || filepath.VolumeName(raw) != "" || strings.HasPrefix(slashed, "~") {
		return "", refuse("%s is an absolute path; give a path relative to the notes folder.", raw)
	}
	for _, seg := range strings.Split(slashed, "/") {
		if seg == ".." {
			return "", refuse("%s climbs out of the notes folder with ..; give a path inside it.", raw)
		}
	}
	rel := path.Clean(slashed)
	if rel == "." || rel == "" {
		return env.Workspace.Root(), nil
	}
	for _, seg := range strings.Split(rel, "/") {
		switch {
		case seg == ".git":
			return "", refuse("%s is inside .git, which MDO never touches.", rel)
		case seg == settings.FolderFile:
			return "", refuse("%s is MDO's own folder settings, not a note.", rel)
		case strings.HasPrefix(seg, ".") && !env.Workspace.ShowsHidden():
			return "", refuse("%s is a hidden file, and this folder does not show hidden files.", rel)
		}
	}
	if secrets.Name(rel) {
		return "", refuse("%s looks like a key or credentials file, so it is refused.", rel)
	}
	abs := path.Join(env.Workspace.Root(), rel)
	if err := env.Workspace.CheckDerivedWrite(abs); err != nil {
		return "", refuse("%s leads outside the notes folder.", rel)
	}
	return abs, nil
}

func notePath(env *Env, p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", refuse("A path is required.")
	}
	abs, err := VaultPath(env, p)
	if err != nil {
		return "", err
	}
	if abs == env.Workspace.Root() {
		return "", refuse("%s is the notes folder itself, not a note.", p)
	}
	return abs, nil
}

func newNotePath(env *Env, p string) (string, error) {
	abs, err := notePath(env, p)
	if err != nil {
		return "", err
	}
	if path.Ext(abs) == "" {
		abs += ".md"
	}
	rel := env.Workspace.Rel(abs)
	if problem := filename.Unportable(rel, "note"); problem != "" {
		return "", refuse("%s cannot be used: %s.", rel, problem)
	}
	return VaultPath(env, rel)
}

func Readable(env *Env, abs string, data []byte) error {
	if secrets.Content(data) {
		return refuse("%s holds what looks like a private key, so it is refused.", env.Workspace.Rel(abs))
	}
	return nil
}

type indexed struct {
	env  *Env
	seen map[string]bool
}

func newIndexed(env *Env) *indexed { return &indexed{env: env, seen: map[string]bool{}} }

func (v *indexed) allowed(abs string) bool {
	ok, known := v.seen[abs]
	if !known {
		rel := v.env.Workspace.Rel(abs)
		_, err := VaultPath(v.env, rel)
		ok = rel != abs && err == nil
		v.seen[abs] = ok
	}
	return ok
}

func (v *indexed) shows(abs, text string) bool {
	return v.allowed(abs) && !secrets.Content([]byte(text))
}
