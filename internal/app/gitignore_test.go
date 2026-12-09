package app

import (
	"slices"
	"testing"
)

func TestFilesSkipWhatGitignoreFilesExclude(t *testing.T) {
	f := newFixture(t, map[string]string{
		"/vault/.gitignore":           "build/\n*.log\n!keep.log\n/top-only.md\n# comment\n",
		"/vault/note.md":              "",
		"/vault/top-only.md":          "",
		"/vault/deep/top-only.md":     "",
		"/vault/build/out.md":         "",
		"/vault/build/nested/more.md": "",
		"/vault/run.log":              "",
		"/vault/keep.log":             "",
		"/vault/sub/.gitignore":       "secret.md\n",
		"/vault/sub/secret.md":        "",
		"/vault/sub/open.md":          "",
		"/vault/other/secret.md":      "",
		"/vault/node/build/inside.md": "",
	})
	got := f.w.Files()
	want := []string{
		"/vault/deep/top-only.md", "/vault/keep.log", "/vault/note.md", "/vault/other/secret.md", "/vault/sub/open.md",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("files = %v\nwant    %v", got, want)
	}
}

func TestDirectoriesListThroughReadDir(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/b.md": "", "/vault/a/x.md": "", "/vault/.hidden/y.md": ""})
	entries, err := f.w.List("/vault")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	if !slices.Equal(names, []string{"a", "b.md"}) {
		t.Fatalf("entries = %v", names)
	}
}

func TestFilesHonourIgnoreFilesAboveTheVaultInsideItsRepo(t *testing.T) {
	f := newFixture(t, map[string]string{
		"/.git/HEAD":           "ref: refs/heads/main\n",
		"/.git/info/exclude":   "*.secret\n",
		"/.gitignore":          "*.gen\n/vault/build/**\n!/vault/build/keep.md\n",
		"/vault/a.md":          "",
		"/vault/b.gen":         "",
		"/vault/c.secret":      "",
		"/vault/d/.ignore":     "x.md\n",
		"/vault/d/x.md":        "",
		"/vault/d/y.md":        "",
		"/vault/build/keep.md": "",
		"/vault/build/drop.md": "",
	})
	got := f.w.Files()
	want := []string{"/vault/a.md", "/vault/build/keep.md", "/vault/d/y.md"}
	if !slices.Equal(got, want) {
		t.Fatalf("files = %v\nwant    %v", got, want)
	}
}
