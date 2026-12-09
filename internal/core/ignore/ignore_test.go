package ignore

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMatcherFollowsGitignoreSemantics(t *testing.T) {
	m := New()
	m.Add("", "# comment\n*.log\n!keep.log\n/build\nout/\ndocs/**/*.tmp\n\\#hash\nspaced\\ \n\\*.lit\n")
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
	tr := NewTree("/r", read)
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
	slash := NewTree("/", func(string) ([]byte, error) { return []byte("x\n"), nil })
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
		{"**", "", true}, {"a", "", false}, {"**/b/**/d", "a/b/c/d", true}, {"b/**", "a/b", false},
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
