package settings

import (
	"path"
	"path/filepath"
	"strings"
	"testing"
)

type tree map[string][]string

func (t tree) names(dir string) []string { return t[filepath.ToSlash(dir)] }

func (t tree) files(root string) []string {
	var out []string
	for dir, names := range t {
		if dir == root || strings.HasPrefix(dir, root+"/") {
			for _, name := range names {
				out = append(out, path.Join(dir, name))
			}
		}
	}
	return out
}

func TestUJOneRuleSaysWhetherAFolderIsACodeProject(t *testing.T) {
	env := func(key string) string {
		if key == "HOME" {
			return "/home/ann"
		}
		return ""
	}
	cases := []struct {
		name string
		root string
		tree tree
		kind string
		want bool
	}{
		{"thesis with a pandoc Makefile", "/home/ann/thesis", tree{"/home/ann/thesis": {"Makefile", "chapter1.md", "chapter2.md", "refs.bib", "plot.py", "requirements.txt"}}, "", false},
		{"notes inside a work repository", "/home/ann/work/notes", tree{"/home/ann/work": {".git", "notes"}, "/home/ann/work/notes": {"monday.md", "ideas.md"}}, "", false},
		{"go repository", "/home/ann/shop", tree{"/home/ann/shop": {".git", "go.mod", "main.go", "README.md"}}, "", true},
		{"javascript repository", "/home/ann/site", tree{"/home/ann/site": {"package.json", "README.md", "CHANGELOG.md", "CONTRIBUTING.md"}}, "", true},
		{"docs folder inside a go repository", "/home/ann/shop/docs", tree{"/home/ann/shop": {"go.mod", "docs"}, "/home/ann/shop/docs": {"guide.md", "api.md"}}, "", true},
		{"dotnet project", "/home/ann/app", tree{"/home/ann/app": {"App.csproj", "README.md"}}, "", true},
		{"scripts without a manifest", "/home/ann/tools", tree{"/home/ann/tools": {"a.py", "b.py", "c.py", "d.sh", "README.md"}}, "", true},
		{"one script among notes", "/home/ann/notes", tree{"/home/ann/notes": {"tidy.sh", "a.md", "b.md"}}, "", false},
		{"Makefile alone", "/home/ann/make", tree{"/home/ann/make": {"Makefile", ".git"}}, "", false},
		{"marked as notes", "/home/ann/shop", tree{"/home/ann/shop": {"go.mod", "main.go"}}, FolderKindNotes, false},
		{"marked as code", "/home/ann/thesis", tree{"/home/ann/thesis": {"Makefile", "a.md"}}, FolderKindCode, true},
		{"manifest above the home folder does not count", "/home/ann/notes", tree{"/home": {"package.json"}, "/home/ann/notes": {"a.md"}}, "", false},
		{"no folder", "", tree{}, "", false},
	}
	for _, c := range cases {
		got := CodeProject(Project{Root: c.root, Kind: c.kind, Getenv: env, Names: c.tree.names, Files: c.tree.files(c.root)})
		if got != c.want {
			t.Errorf("%s: CodeProject = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestUJFolderKindIsKeptInTheFolderFile(t *testing.T) {
	folder, notes := ParseFolder(map[string]any{"folder": map[string]any{"kind": "notes"}})
	if len(notes) > 0 || folder[FolderKind] != FolderKindNotes {
		t.Fatalf("kind = notes: %v, %v", folder, notes)
	}
	s := folder.Apply(Settings{})
	if s.Notes.FolderKind != FolderKindNotes {
		t.Fatalf("applied kind: %q", s.Notes.FolderKind)
	}
	if text := folder.TOML(); !strings.Contains(text, "[folder]\nkind = \"notes\"") {
		t.Fatalf("TOML:\n%s", text)
	}
	if _, notes := ParseFolder(map[string]any{"folder": map[string]any{"kind": "spreadsheet"}}); len(notes) == 0 {
		t.Fatal("an unknown kind was accepted")
	}
	if _, ok := FolderOf(Settings{})[FolderKind]; ok {
		t.Fatal("an unset kind is written to new folder files")
	}
}
