package app

import (
	"slices"
	"strings"
	"testing"
	"time"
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

func TestIgnorePatternsWithManyDoubleStarsMatchInLinearTime(t *testing.T) {
	pattern := strings.Repeat("**/", 24) + "nomatch"
	rules := parseGitignore(pattern + "\n")
	if len(rules) != 1 || len(rules[0].pattern) != 2 {
		t.Fatalf("repeated double stars should collapse: %+v", rules)
	}
	long := strings.Split(strings.Repeat("a/", 30)+"file.md", "/")
	start := time.Now()
	for range 50 {
		if globMatch(strings.Split(pattern, "/"), long) {
			t.Fatal("nothing should match")
		}
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("50 paths took %v", elapsed)
	}
	if !globMatch(strings.Split("**/b/**/d", "/"), strings.Split("a/b/c/d", "/")) || globMatch(strings.Split("b/**", "/"), strings.Split("a/b", "/")) {
		t.Fatal("double stars should still match across folders and stay anchored")
	}
}
