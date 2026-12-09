package code

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/buffer"
)

func TestIgnoreFollowsGitignoreSemantics(t *testing.T) {
	m := NewIgnore()
	m.Add("", "# comment\n*.log\n!keep.log\n/build\nout/\ndocs/**/*.tmp\n\\#hash\nspaced\\ \n")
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
		{"sub/local.txt", false, true, "nested file rule"},
		{"sub/deeper/local.txt", false, true, "nested basename rule floats below its dir"},
		{"local.txt", false, false, "nested rule does not leak upward"},
		{"sub/anchored.txt", false, true, "nested anchored rule"},
		{"sub/x/anchored.txt", false, false, "nested anchored rule stays anchored"},
		{"node_modules", true, true, "default skipped dir"},
		{"pkg/vendor", true, true, "default skipped dir at depth"},
		{"vendor.go", false, false, "default list is for dirs only"},
	}
	for _, c := range cases {
		if got := m.Ignored(c.rel, c.dir); got != c.want {
			t.Errorf("%s: Ignored(%q, dir=%v) = %v, want %v", c.cause, c.rel, c.dir, got, c.want)
		}
	}
}

type fakeInfo struct {
	name string
	dir  bool
}

func (f fakeInfo) Name() string { return f.name }
func (f fakeInfo) Size() int64  { return 0 }
func (f fakeInfo) Mode() fs.FileMode {
	if f.dir {
		return fs.ModeDir
	}
	return 0
}
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.dir }
func (f fakeInfo) Sys() any           { return nil }

type fakeTree struct {
	files map[string]string
	read  []string
}

func (t *fakeTree) readDir(dir string) ([]fs.FileInfo, error) {
	t.read = append(t.read, dir)
	seen := map[string]bool{}
	var out []fs.FileInfo
	for p := range t.files {
		if !strings.HasPrefix(p, dir+"/") {
			continue
		}
		rest := p[len(dir)+1:]
		name, _, nested := strings.Cut(rest, "/")
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, fakeInfo{name: name, dir: nested})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out, nil
}

func (t *fakeTree) readFile(p string) ([]byte, error) {
	if s, ok := t.files[p]; ok {
		return []byte(s), nil
	}
	return nil, errors.New("missing")
}

func TestWalkProjectPrunesIgnoredDirectoriesWithoutReadingThem(t *testing.T) {
	tree := &fakeTree{files: map[string]string{
		"/p/.gitignore":              "gen/\n*.pyc\n",
		"/p/main.go":                 "",
		"/p/a.pyc":                   "",
		"/p/gen/big.go":              "",
		"/p/node_modules/x/index.js": "",
		"/p/.git/HEAD":               "",
		"/p/.github/ci.yml":          "",
		"/p/lib/.gitignore":          "secret.txt\n",
		"/p/lib/secret.txt":          "",
		"/p/lib/lib.go":              "",
	}}
	got := WalkProject("/p", WalkSource{ReadDir: tree.readDir, ReadFile: tree.readFile}, WalkLimits{})
	want := []string{"/p/.github/ci.yml", "/p/.gitignore", "/p/lib/.gitignore", "/p/lib/lib.go", "/p/main.go"}
	if !slices.Equal(got.Files, want) {
		t.Fatalf("files = %v, want %v", got.Files, want)
	}
	for _, dir := range tree.read {
		if strings.Contains(dir, "node_modules") || strings.Contains(dir, "/gen") || strings.Contains(dir, ".git/") || dir == "/p/.git" {
			t.Errorf("walked into ignored directory %s", dir)
		}
	}
}

func TestWalkProjectStopsAtTheFileLimitAndOnCancel(t *testing.T) {
	files := map[string]string{}
	for _, d := range []string{"a", "b", "c"} {
		for i := range 5 {
			files["/r/"+d+"/f"+string(rune('0'+i))] = ""
		}
	}
	tree := &fakeTree{files: files}
	got := WalkProject("/r", WalkSource{ReadDir: tree.readDir}, WalkLimits{Files: 7})
	if !got.Truncated || len(got.Files) != 7 {
		t.Fatalf("limit 7: truncated=%v files=%d", got.Truncated, len(got.Files))
	}
	calls := 0
	stopped := WalkProject("/r", WalkSource{ReadDir: tree.readDir, Stop: func() bool { calls++; return calls > 2 }}, WalkLimits{})
	if !stopped.Stopped || len(stopped.Files) >= 15 {
		t.Fatalf("cancel: stopped=%v files=%d", stopped.Stopped, len(stopped.Files))
	}
}

func TestSearchMatcherOptions(t *testing.T) {
	line := "Foo foo food _foo foo.bar FOO"
	cases := []struct {
		pattern string
		o       SearchOptions
		want    int
	}{
		{"foo", SearchOptions{}, 6},
		{"foo", SearchOptions{CaseSensitive: true}, 4},
		{"foo", SearchOptions{WholeWord: true}, 4},
		{"foo", SearchOptions{WholeWord: true, CaseSensitive: true}, 2},
		{"f.o", SearchOptions{}, 0},
		{"f.o", SearchOptions{Regex: true}, 6},
		{"foo.bar", SearchOptions{}, 1},
	}
	for _, c := range cases {
		m, err := CompileSearch(c.pattern, c.o)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(m.Line(line)); got != c.want {
			t.Errorf("%q %+v: %d hits, want %d", c.pattern, c.o, got, c.want)
		}
	}
	if _, err := CompileSearch("(", SearchOptions{Regex: true}); err == nil {
		t.Error("an unbalanced regex compiled")
	}
}

func TestSearchTextGivesContextAndSkipsBinary(t *testing.T) {
	m, _ := CompileSearch("needle", SearchOptions{})
	hits := SearchText(m, []byte("a\r\nb needle\r\nc\r\nd\r\nneedle e\n"), 1, 0)
	if len(hits) != 2 || hits[0].Line != 1 || hits[0].Before[0] != "a" || hits[0].After[0] != "c" || len(hits[1].After) != 0 {
		t.Fatalf("hits = %+v", hits)
	}
	if !LooksBinary([]byte("PK\x03\x04\x00\x00")) || LooksBinary([]byte("héllo wörld 😀")) {
		t.Error("binary sniffing is wrong")
	}
}

func TestIdentifierAt(t *testing.T) {
	line := `x := "héllo"; pkg.Ŧarget_2(9)`
	start := strings.Index(line, "Ŧ")
	for _, col := range []int{start, start + 3, start + len("Ŧarget_2")} {
		s, e, ok := IdentifierAt(line, col)
		if !ok || line[s:e] != "Ŧarget_2" {
			t.Errorf("col %d: %q %v", col, line[s:e], ok)
		}
	}
	if _, _, ok := IdentifierAt(line, strings.Index(line, "9")); ok {
		t.Error("a number is not an identifier")
	}
	if q := QualifierBefore(line, start); q != "pkg" {
		t.Errorf("qualifier = %q", q)
	}
}

func TestHistoryBackAndForward(t *testing.T) {
	var h History
	at := func(p string, l int) Place { return Place{Path: p, Pos: buffer.Pos{Line: l}} }
	h.Push(at("a", 1))
	h.Push(at("a", 1))
	h.Push(at("b", 5))
	got, _ := h.Back(at("c", 9))
	if got != at("b", 5) {
		t.Fatalf("back = %v", got)
	}
	got, _ = h.Back(at("b", 5))
	if got != at("a", 1) || h.CanBack() {
		t.Fatalf("second back = %v, canBack=%v (duplicate push must collapse)", got, h.CanBack())
	}
	got, _ = h.Forward(at("a", 1))
	if got != at("b", 5) {
		t.Fatalf("forward = %v", got)
	}
	h.Push(at("z", 0))
	if h.CanForward() {
		t.Fatal("a new jump must clear forward history")
	}
}

func TestRankDefinitionsPrefersLocalityAndQualifier(t *testing.T) {
	c := func(p string, score int) Candidate { return Candidate{Path: p, Score: score} }
	got := RankDefinitions(DefinitionQuery{Name: "Open", Origin: "/r/cmd/main.go", Qualifier: "store"},
		[]Candidate{c("/r/web/open.go", 50), c("/r/store/store.go", 50), c("/r/store/store_test.go", 50), c("/r/x.py", 0)})
	if len(got) != 3 || got[0].Path != "/r/store/store.go" || got[2].Path != "/r/web/open.go" {
		t.Fatalf("ranked = %v", paths(got))
	}
	got = RankDefinitions(DefinitionQuery{Name: "helper", Origin: "/r/a/a.go"},
		[]Candidate{c("/r/b/b.go", 50), c("/r/a/other.go", 50), c("/r/a/a.go", 40)})
	if got[0].Path != "/r/a/a.go" || got[1].Path != "/r/a/other.go" {
		t.Fatalf("ranked = %v", paths(got))
	}
}

func paths(cs []Candidate) []string {
	var out []string
	for _, c := range cs {
		out = append(out, path.Base(path.Dir(c.Path))+"/"+path.Base(c.Path))
	}
	return out
}

func TestManyDoubleStarsMatchInLinearTime(t *testing.T) {
	pattern := strings.Split(strings.Repeat("**/", 24)+"nomatch", "/")
	segments := strings.Split("a/b/c/d/e/f/g/h/i", "/")
	began := time.Now()
	if globSegments(pattern, segments) {
		t.Fatal("nomatch matched")
	}
	if took := time.Since(began); took > time.Millisecond {
		t.Fatalf("24 double stars against 9 segments took %v", took)
	}
	ig := NewIgnore()
	ig.Add("", strings.Repeat("**/", 24)+"nomatch\n")
	began = time.Now()
	if ig.Ignored("a/b/c/d/e/f/g/h/i", false) {
		t.Fatal("ignored a path the pattern does not name")
	}
	if took := time.Since(began); took > time.Millisecond {
		t.Fatalf("a crafted .gitignore took %v to check one path", took)
	}
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"**/x", "x", true}, {"**/x", "a/b/x", true}, {"a/**/x", "a/x", true}, {"a/**/x", "a/b/c/x", true},
		{"a/**", "a/b/c", true}, {"a/**/x", "b/x", false}, {"**/**/x", "x", true}, {"a/*/x", "a/b/c/x", false},
		{"**", "", true}, {"a", "", false},
	}
	for _, c := range cases {
		var segs []string
		if c.path != "" {
			segs = strings.Split(c.path, "/")
		}
		if got := globSegments(strings.Split(c.pattern, "/"), segs); got != c.want {
			t.Errorf("globSegments(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}
