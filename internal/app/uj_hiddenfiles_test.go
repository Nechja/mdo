package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func hiddenWorkspace(t *testing.T, files map[string]string) (*Workspace, string) {
	t.Helper()
	w, root := diskWorkspace(t, false, nil)
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return w, root
}

func listedNames(t *testing.T, w *Workspace, dir string) []string {
	t.Helper()
	entries, err := w.List(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	return names
}

func TestUJHiddenFoldersShowOnRequestButNeverGitOrIgnoredOnes(t *testing.T) {
	layouts := []map[string]string{
		{
			".git/config":              "[core]\n",
			".github/workflows/ci.yml": "on: push\n",
			".vscode/settings.json":    "{}\n",
			".venv/lib/site.py":        "x = 1\n",
			".gitignore":               ".venv/\n",
			"main.go":                  "package main\n",
		},
		{
			".git/HEAD":           "ref: refs/heads/main\n",
			".cargo/config.toml":  "[build]\n",
			".cache/blob.bin":     "zz\n",
			".gitignore":          "/.cache\n",
			"src/lib.rs":          "fn x() {}\n",
			"src/.local/notes.rs": "fn y() {}\n",
		},
	}
	shown := [][]string{{".github", ".vscode", ".gitignore"}, {".cargo", ".gitignore"}}
	never := [][]string{{".git", ".venv"}, {".git", ".cache"}}
	for i, files := range layouts {
		w, root := hiddenWorkspace(t, files)
		for _, name := range append(slices.Clone(shown[i]), never[i]...) {
			if slices.Contains(listedNames(t, w, root), name) {
				t.Fatalf("layout %d: %s listed while hidden files are hidden", i, name)
			}
		}
		if !w.SetShowHidden(true) {
			t.Fatal("showing hidden files changed nothing")
		}
		names := listedNames(t, w, root)
		for _, name := range shown[i] {
			if !slices.Contains(names, name) {
				t.Errorf("layout %d: %s not listed when hidden files are shown: %q", i, name, names)
			}
		}
		for _, name := range never[i] {
			if slices.Contains(names, name) {
				t.Errorf("layout %d: %s listed: %q", i, name, names)
			}
		}
		for _, file := range w.Files() {
			rel := w.Rel(file)
			if slices.ContainsFunc(never[i], func(n string) bool { return rel == n || len(rel) > len(n) && rel[:len(n)+1] == n+"/" }) {
				t.Errorf("layout %d: %s is in the file list", i, rel)
			}
		}
		w.SetShowHidden(false)
		if names := listedNames(t, w, root); slices.ContainsFunc(names, func(n string) bool { return n[0] == '.' }) {
			t.Errorf("layout %d: hidden entries stay after hiding them again: %q", i, names)
		}
	}
}
