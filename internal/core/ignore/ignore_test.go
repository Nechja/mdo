package ignore

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMatcherFollowsGitignoreSemantics(t *testing.T) {
	m := New()
	m.Add("", "# comment\n*.log\n!keep.log\n/build\nout/\ndocs/**/*.tmp\n\\#hash\nspaced\\ \n\\*.lit\na\\\\ \n")
	m.Add("sub", "local.txt\n/anchored.txt\n")
	cases := []struct {
		rel   string
		dir   bool
		want  bool
		cause string
	}{
		{"a.log", false, true, "basename glob at root"},
		{"deep/x/a.log", false, true, "basename glob at depth"},
		{"keep.log", false, false, "negation re-includes"},
		{"deep/keep.log", false, false, "negation applies at depth"},
		{"build", true, true, "anchored dir at root"},
		{"src/build", true, false, "anchored pattern does not float"},
		{"out", true, true, "dir-only pattern on a dir"},
		{"out", false, false, "dir-only pattern skips a file of that name"},
		{"docs/a/b/c.tmp", false, true, "double star in the middle"},
		{"docs/c.tmp", false, true, "double star matches zero dirs"},
		{"#hash", false, true, "escaped hash"},
		{"spaced ", false, true, "escaped trailing space"},
		{"*.lit", false, true, "escaped star is literal"},
		{"a\\", false, true, "escaped backslash before a trailing space"},
		{"a", false, false, "the backslash is part of the name"},
		{"a.lit", false, false, "escaped star does not glob"},
		{"sub/local.txt", false, true, "nested file rule"},
		{"sub/deeper/local.txt", false, true, "nested basename rule floats below its dir"},
		{"local.txt", false, false, "nested rule does not leak upward"},
		{"sub/anchored.txt", false, true, "nested anchored rule"},
		{"sub/x/anchored.txt", false, false, "nested anchored rule stays anchored"},
	}
	for _, c := range cases {
		if got := m.Ignored(c.rel, c.dir); got != c.want {
			t.Errorf("%s: Ignored(%q, dir=%v) = %v, want %v", c.cause, c.rel, c.dir, got, c.want)
		}
	}
}

func TestGlobsCoverEverythingBelowAMatchingFolder(t *testing.T) {
	m := Globs([]string{"build", "/top", "a/b", " ", "*.tmp"})
	cases := []struct {
		rel  string
		want bool
	}{
		{"build", true}, {"a/build/x.md", true}, {"top/x.md", true}, {"z/top/x.md", false},
		{"a/b/c.md", true}, {"z/a/b/c.md", false}, {"x.tmp", true}, {"d/x.tmp/y.md", true}, {"notes/x.md", false},
	}
	for _, c := range cases {
		if got := m.Covers(c.rel, false); got != c.want {
			t.Errorf("Covers(%q) = %v, want %v", c.rel, got, c.want)
		}
	}
	if New().Covers("a", false) || (*Matcher)(nil).Covers("a", false) {
		t.Fatal("an empty matcher ignores nothing")
	}
}

func TestTreeReadsNestedGitignoresAndPrunesBelowIgnoredFolders(t *testing.T) {
	files := map[string]string{
		"/r/.gitignore":     "build/\n*.log\n!keep.log\n/top.md\n",
		"/r/sub/.gitignore": "secret.md\n!run.log\n",
	}
	read := func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, errors.New("missing")
	}
	tr := NewTree("/r", "/r", read)
	cases := []struct {
		p    string
		dir  bool
		want bool
	}{
		{"/r", true, false}, {"/elsewhere/x.log", false, false},
		{"/r/top.md", false, true}, {"/r/deep/top.md", false, false},
		{"/r/build", true, true}, {"/r/build/x/y.md", false, true}, {"/r/build", false, false},
		{"/r/a.log", false, true}, {"/r/keep.log", false, false},
		{"/r/sub/secret.md", false, true}, {"/r/other/secret.md", false, false},
		{"/r/sub/run.log", false, false}, {"/r/sub/x/run.log", false, false}, {"/r/other/run.log", false, true},
	}
	for _, c := range cases {
		if got := tr.Ignored(c.p, c.dir); got != c.want {
			t.Errorf("Ignored(%q, dir=%v) = %v, want %v", c.p, c.dir, got, c.want)
		}
	}
	slash := NewTree("/", "/", func(string) ([]byte, error) { return []byte("x\n"), nil })
	if !slash.Ignored("/a/x", false) || slash.Ignored("/", true) || slash.Ignored("/a/y", false) {
		t.Fatal("a tree rooted at / should still match")
	}
}

func TestManyDoubleStarsMatchInLinearTime(t *testing.T) {
	pattern := strings.Split(strings.Repeat("**/", 24)+"nomatch", "/")
	segments := strings.Split("a/b/c/d/e/f/g/h/i", "/")
	began := time.Now()
	if Match(pattern, segments) {
		t.Fatal("nomatch matched")
	}
	if took := time.Since(began); took > time.Millisecond {
		t.Fatalf("24 double stars against 9 segments took %v", took)
	}
	m := New()
	m.Add("", strings.Repeat("**/", 24)+"nomatch\n")
	began = time.Now()
	if m.Ignored("a/b/c/d/e/f/g/h/i", false) {
		t.Fatal("ignored a path the pattern does not name")
	}
	if took := time.Since(began); took > time.Millisecond {
		t.Fatalf("a crafted .gitignore took %v to check one path", took)
	}
	long := strings.Split(strings.Repeat("a/", 30)+"file.md", "/")
	began = time.Now()
	for range 50 {
		if Match(pattern, long) {
			t.Fatal("nothing should match")
		}
	}
	if took := time.Since(began); took > 50*time.Millisecond {
		t.Fatalf("50 deep paths took %v", took)
	}
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"**/x", "x", true}, {"**/x", "a/b/x", true}, {"a/**/x", "a/x", true}, {"a/**/x", "a/b/c/x", true},
		{"a/**", "a/b/c", true}, {"a/**/x", "b/x", false}, {"**/**/x", "x", true}, {"a/*/x", "a/b/c/x", false},
		{"**", "", false}, {"**", "a", true}, {"a", "", false}, {"a/**", "a", false}, {"**/a/**", "x/a/b", true}, {"**/a/**", "x/a", false}, {"**/b/**/d", "a/b/c/d", true}, {"b/**", "a/b", false},
	}
	for _, c := range cases {
		var segs []string
		if c.path != "" {
			segs = strings.Split(c.path, "/")
		}
		if got := Match(strings.Split(c.pattern, "/"), segs); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}

func oracle(files map[string]string) Reader {
	return func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, errors.New("missing")
	}
}

func TestTrailingDoubleStarNeedsAChildLikeGit(t *testing.T) {
	m := New()
	m.Add("", "/build/**\n!/build/keep.txt\nabc/**/\n")
	if m.Covers("build/keep.txt", false) {
		t.Error("git re-includes build/keep.txt")
	}
	if !m.Covers("build/x.txt", false) || !m.Covers("build/sub/y.txt", false) {
		t.Error("build/** ignores what is inside build")
	}
	if m.Covers("abc/x", false) {
		t.Error("abc/**/ matches dirs below abc only")
	}
	if !m.Covers("abc/d/g", false) {
		t.Error("abc/**/ ignores a folder below abc")
	}
	tr := NewTree("/r", "/r", oracle(map[string]string{"/r/.gitignore": "/build/**\n!/build/keep.txt\nabc/**/\n"}))
	cases := map[string]bool{"/r/build/keep.txt": false, "/r/build/x.txt": true, "/r/build/sub/y.txt": true, "/r/abc/f": false, "/r/abc/d/g": true}
	for p, want := range cases {
		if got := tr.Ignored(p, false); got != want {
			t.Errorf("tree Ignored(%q) = %v, want %v", p, got, want)
		}
	}
	if tr.Ignored("/r/build", true) || tr.Ignored("/r/abc", true) {
		t.Error("the folders themselves stay visible")
	}
}

func TestTreeHonoursIgnoreFilesFromTheRepoTopDown(t *testing.T) {
	read := oracle(map[string]string{
		"/top/.git/HEAD":                 "ref: refs/heads/main\n",
		"/top/.git/info/exclude":         "*.go\nex.md\n",
		"/top/.gitignore":                "*.gen\n/sub/proj/anchored.txt\n!keep.go\n",
		"/top/sub/.gitignore":            "proj/local.txt\n",
		"/top/sub/proj/inner/.ignore":    "z.tmp\n",
		"/top/sub/proj/inner/.gitignore": "!back.gen\n",
		"/home/me/.gitignore":            "*\n",
		"/home/me/.git/HEAD":             "",
	})
	top := RepoTop("/top/sub/proj", read, Ceilings("/home/me", ""))
	if top != "/top" {
		t.Fatalf("repo top = %q", top)
	}
	tr := NewTree("/top/sub/proj", top, read)
	cases := map[string]bool{
		"/top/sub/proj/m.gen": true, "/top/sub/proj/ok.go": true, "/top/sub/proj/keep.go": false,
		"/top/sub/proj/ex.md": true, "/top/sub/proj/anchored.txt": true, "/top/sub/proj/x/anchored.txt": false,
		"/top/sub/proj/local.txt": true, "/top/sub/proj/inner/z.tmp": true, "/top/sub/proj/inner/back.gen": false,
		"/top/sub/proj/readme.md": false,
	}
	for p, want := range cases {
		if got := tr.Ignored(p, false); got != want {
			t.Errorf("Ignored(%q) = %v, want %v", p, got, want)
		}
	}
	if got := RepoTop("/home/me/notes", read, Ceilings("/home/me", "")); got != "/home/me/notes" {
		t.Errorf("a repo at home must not claim the folders below it: %q", got)
	}
	if got := RepoTop("/top/sub/proj", read, Ceilings("/home/me", "/top")); got != "/top/sub/proj" {
		t.Errorf("GIT_CEILING_DIRECTORIES stops the search: %q", got)
	}
	if got := RepoTop("/home/me", read, Ceilings("/home/me", "")); got != "/home/me" {
		t.Errorf("home itself may be a repo: %q", got)
	}
	worktree := oracle(map[string]string{"/w/.git": "gitdir: /x\n"})
	if got := RepoTop("/w/a", worktree, nil); got != "/w" {
		t.Errorf("a .git file marks a worktree: %q", got)
	}
}
