package lsp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/code"
)

var fakeBinary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fakelsp")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fakeBinary = filepath.Join(dir, "fakelsp")
	if runtime.GOOS == "windows" {
		fakeBinary += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", fakeBinary, "./testdata/fakelsp").CombinedOutput(); err != nil {
		fmt.Fprintln(os.Stderr, string(out), err)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const mainSource = "package main\n\nfunc main() {\n\tx := \"héllo😀\"; Target()\n\t_ = x\n}\n\nfunc Target() {}\n\ntype Box struct{}\n\nfunc (b Box) Open() {}\n\n// FIXME later\n"

type project struct {
	root string
	main string
}

func newProject(t *testing.T) project {
	t.Helper()
	root := filepath.ToSlash(t.TempDir())
	p := project{root: root, main: root + "/main.go"}
	if err := os.WriteFile(p.main, []byte(mainSource), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

type recorder struct {
	diags  chan []code.Diagnostic
	exited chan error
}

func newRecorder() *recorder {
	return &recorder{diags: make(chan []code.Diagnostic, 8), exited: make(chan error, 4)}
}

func (r *recorder) events(path string) code.ServerEvents {
	return code.ServerEvents{
		Diagnostics: func(p string, d []code.Diagnostic) {
			if p == path {
				r.diags <- d
			}
		},
		Exited: func(err error) { r.exited <- err },
	}
}

func startFake(t *testing.T, p project, rec *recorder, args ...string) code.LanguageServer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	spec := code.ServerSpec{Language: "Go", Name: "fakelsp", Command: fakeBinary, Args: args}
	s, err := New(Options{}).Start(ctx, spec, p.root, rec.events(p.main))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.Shutdown(ctx)
	})
	return s
}

func quick(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func lineOf(src string, n int) string { return strings.Split(src, "\n")[n] }

func callSite() buffer.Pos {
	line := lineOf(mainSource, 3)
	return buffer.Pos{Line: 3, Col: strings.Index(line, "Target") + 2}
}

func TestDefinitionConvertsUTF16ColumnsBothWays(t *testing.T) {
	for _, links := range []bool{false, true} {
		t.Run(fmt.Sprintf("links=%v", links), func(t *testing.T) {
			p := newProject(t)
			var args []string
			if links {
				args = []string{"-links"}
			}
			s := startFake(t, p, newRecorder(), args...)
			got, err := s.Definition(quick(t), p.main, callSite())
			if err != nil {
				t.Fatal(err)
			}
			want := code.Location{Path: p.main, Range: buffer.Range{Start: buffer.Pos{Line: 7, Col: 5}, End: buffer.Pos{Line: 7, Col: 11}}}
			if len(got) != 1 || got[0] != want {
				t.Fatalf("definition = %+v, want %+v", got, want)
			}
		})
	}
}

func TestReferencesReturnByteColumnsAfterWideRunes(t *testing.T) {
	p := newProject(t)
	s := startFake(t, p, newRecorder())
	got, err := s.References(quick(t), p.main, buffer.Pos{Line: 7, Col: 6})
	if err != nil {
		t.Fatal(err)
	}
	call := strings.Index(lineOf(mainSource, 3), "Target")
	want := []code.Location{
		{Path: p.main, Range: buffer.Range{Start: buffer.Pos{Line: 3, Col: call}, End: buffer.Pos{Line: 3, Col: call + 6}}},
		{Path: p.main, Range: buffer.Range{Start: buffer.Pos{Line: 7, Col: 5}, End: buffer.Pos{Line: 7, Col: 11}}},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("references = %+v, want %+v", got, want)
	}
}

func TestOpenDocumentTextWinsOverDisk(t *testing.T) {
	p := newProject(t)
	s := startFake(t, p, newRecorder())
	edited := strings.Replace(mainSource, "func main() {", "func main() {\n\tTarget()", 1)
	s.Open(p.main, "Go", splitLines(edited), 1)
	got, err := s.Definition(quick(t), p.main, buffer.Pos{Line: 3, Col: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Range.Start != (buffer.Pos{Line: 8, Col: 5}) {
		t.Fatalf("definition against the open text = %+v", got)
	}
}

func TestHoverStripsMarkdownFences(t *testing.T) {
	p := newProject(t)
	s := startFake(t, p, newRecorder())
	got, err := s.Hover(quick(t), p.main, callSite())
	if err != nil {
		t.Fatal(err)
	}
	if got != "fake Target\nhover for Target" {
		t.Fatalf("hover = %q", got)
	}
	none, err := s.Hover(quick(t), p.main, buffer.Pos{Line: 1, Col: 0})
	if err != nil || none != "" {
		t.Fatalf("hover on a blank line = %q, %v", none, err)
	}
}

func TestHierarchicalSymbolsFlattenWithDepthAndContainer(t *testing.T) {
	p := newProject(t)
	s := startFake(t, p, newRecorder())
	got, err := s.DocumentSymbols(quick(t), p.main)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, sym := range got {
		rows = append(rows, fmt.Sprintf("%s/%d/%s/%d:%d", sym.Name, sym.Depth, sym.Container, sym.Select.Start.Line, sym.Select.Start.Col))
	}
	want := "main/0//2:5 Target/0//7:5 Box/0//9:5 Open/1/Box/11:13"
	if strings.Join(rows, " ") != want {
		t.Fatalf("symbols = %s, want %s", strings.Join(rows, " "), want)
	}
	if got[2].Kind != code.SymbolStruct || got[3].Kind != code.SymbolMethod || got[0].Kind != code.SymbolFunction {
		t.Fatalf("kinds = %v %v %v", got[0].Kind, got[2].Kind, got[3].Kind)
	}
}

func TestWorkspaceSymbolsCarryPaths(t *testing.T) {
	p := newProject(t)
	s := startFake(t, p, newRecorder())
	got, err := s.WorkspaceSymbols(quick(t), "box")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Box" || got[0].Path != p.main || got[0].Select.Start != (buffer.Pos{Line: 9, Col: 5}) {
		t.Fatalf("workspace symbols = %+v", got)
	}
}

func TestDiagnosticsArriveForOpenedDocuments(t *testing.T) {
	p := newProject(t)
	rec := newRecorder()
	s := startFake(t, p, rec)
	s.Open(p.main, "Go", splitLines("package main\n\nvar s = \"😀\" // FIXME\n"), 1)
	select {
	case got := <-rec.diags:
		want := code.Diagnostic{
			Range:    buffer.Range{Start: buffer.Pos{Line: 2, Col: 18}, End: buffer.Pos{Line: 2, Col: 23}},
			Severity: code.SeverityWarning, Message: "fake: FIXME found", Source: "fake",
		}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("diagnostics = %+v, want %+v", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no diagnostics published")
	}
	s.Change(p.main, code.LineEdit{Whole: true, Lines: []string{"package main", ""}}, 2)
	select {
	case got := <-rec.diags:
		if len(got) != 0 {
			t.Fatalf("diagnostics after the fix = %+v", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no diagnostics after the change")
	}
}

func TestCrashReportsExitAndFailsRequestsFast(t *testing.T) {
	p := newProject(t)
	rec := newRecorder()
	s := startFake(t, p, rec, "-mode", "crash")
	select {
	case err := <-rec.exited:
		if err == nil || !strings.Contains(err.Error(), "fakelsp") {
			t.Fatalf("exit error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("crash was not reported")
	}
	began := time.Now()
	if _, err := s.Definition(quick(t), p.main, callSite()); !errors.Is(err, ErrExited) {
		t.Fatalf("definition after a crash = %v", err)
	}
	if time.Since(began) > time.Second {
		t.Fatalf("request against a dead server took %v", time.Since(began))
	}
	s.Open(p.main, "Go", splitLines(mainSource), 1)
	select {
	case err := <-rec.exited:
		t.Fatalf("exit reported twice: %v", err)
	default:
	}
}

func TestSlowServerHonoursDeadlinesAndStillShutsDown(t *testing.T) {
	p := newProject(t)
	log := filepath.Join(t.TempDir(), "log")
	rec := newRecorder()
	s := startFake(t, p, rec, "-mode", "slow", "-log", log)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	began := time.Now()
	if _, err := s.Hover(ctx, p.main, callSite()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("hover on a slow server = %v", err)
	}
	if time.Since(began) > 3*time.Second {
		t.Fatalf("deadline ignored: %v", time.Since(began))
	}
	stop, cancelStop := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelStop()
	if err := s.Shutdown(stop); err != nil {
		t.Fatalf("shutdown = %v", err)
	}
	methods := readLog(t, log)
	for _, want := range []string{"$/cancelRequest", "shutdown", "exit"} {
		if !strings.Contains(methods, want+"\n") {
			t.Fatalf("log lacks %s:\n%s", want, methods)
		}
	}
	if err := <-rec.exited; err != nil {
		t.Fatalf("clean shutdown reported %v", err)
	}
	if err := s.Shutdown(stop); err != nil {
		t.Fatalf("second shutdown = %v", err)
	}
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestShutdownSendsShutdownThenExit(t *testing.T) {
	p := newProject(t)
	log := filepath.Join(t.TempDir(), "log")
	s := startFake(t, p, newRecorder(), "-log", log)
	s.Open(p.main, "Go", splitLines(mainSource), 1)
	s.Close(p.main)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	want := "initialize\ninitialized\ntextDocument/didOpen\ntextDocument/didClose\nshutdown\nexit\n"
	if got := readLog(t, log); got != want {
		t.Fatalf("methods:\n%s\nwant:\n%s", got, want)
	}
}

func TestHungInitializeGivesUpAtTheDeadline(t *testing.T) {
	p := newProject(t)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	rec := newRecorder()
	began := time.Now()
	_, err := New(Options{}).Start(ctx, code.ServerSpec{Name: "fakelsp", Command: fakeBinary, Args: []string{"-mode", "hang-init"}}, p.root, rec.events(p.main))
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("start = %v", err)
	}
	if time.Since(began) > 3*time.Second {
		t.Fatalf("start took %v", time.Since(began))
	}
	select {
	case err := <-rec.exited:
		t.Fatalf("a failed start reported an exit: %v", err)
	default:
	}
}

func TestMissingCommandFailsToStart(t *testing.T) {
	p := newProject(t)
	_, err := New(Options{}).Start(quick(t), code.ServerSpec{Name: "nope", Command: filepath.Join(p.root, "nope")}, p.root, code.ServerEvents{})
	if err == nil {
		t.Fatal("started a missing binary")
	}
}

func TestFindPrefersOverridesAndRespectsOff(t *testing.T) {
	onPath := map[string]bool{"gopls": true, "pylsp": true, "my-gopls": true}
	look := func(name string) (string, error) {
		if onPath[name] {
			return "/bin/" + name, nil
		}
		return "", exec.ErrNotFound
	}
	servers := New(Options{LookPath: look, Commands: map[string]string{"rust": "off", "Go": "my-gopls -rpc.trace"}})
	cases := []struct {
		lang    string
		command string
		args    string
		ok      bool
	}{
		{"Go", "/bin/my-gopls", "-rpc.trace", true},
		{"Python", "/bin/pylsp", "", true},
		{"Rust", "", "", false},
		{"C++", "", "", false},
		{"Markdown", "", "", false},
	}
	for _, c := range cases {
		spec, ok := servers.Find(c.lang)
		if ok != c.ok || spec.Command != c.command || strings.Join(spec.Args, " ") != c.args {
			t.Errorf("Find(%q) = %+v, %v", c.lang, spec, ok)
		}
	}
	plain := New(Options{LookPath: look})
	if spec, ok := plain.Find("Go"); !ok || spec.Command != "/bin/gopls" || spec.Name != "gopls" || spec.Language != "Go" {
		t.Errorf("default Go server = %+v, %v", spec, ok)
	}
}

func TestPositionConversionClampsAndSnaps(t *testing.T) {
	line := "aé😀b"
	cases := []struct{ byteCol, units int }{{0, 0}, {1, 1}, {3, 2}, {7, 4}, {8, 5}, {99, 5}, {-3, 0}}
	for _, c := range cases {
		if got := utf16Units(line, c.byteCol); got != c.units {
			t.Errorf("utf16Units(%d) = %d, want %d", c.byteCol, got, c.units)
		}
	}
	src := lineSource(func(string) []string { return []string{line} })
	for _, c := range []struct{ units, byteCol int }{{0, 0}, {2, 3}, {3, 3}, {4, 7}, {5, 8}, {50, 8}} {
		if got := src.fromLSP("x", position{Line: 0, Character: c.units}); got.Col != c.byteCol {
			t.Errorf("fromLSP(%d) = %d, want %d", c.units, got.Col, c.byteCol)
		}
	}
	if got := src.fromLSP("x", position{Line: 4, Character: 3}); got != (buffer.Pos{Line: 4}) {
		t.Errorf("position past the end = %+v", got)
	}
}

func TestURIsRoundTripEscapedPaths(t *testing.T) {
	for _, p := range []string{"/tmp/a b/c#d.go", "/home/x/naïve/π.go"} {
		if got := uriToPath(pathToURI(p)); got != p {
			t.Errorf("round trip %q = %q (uri %s)", p, got, pathToURI(p))
		}
	}
	if uriToPath("untitled:Untitled-1") != "" {
		t.Error("non-file URI produced a path")
	}
}

func TestABrokenMessageStreamKillsTheServerAndReportsIt(t *testing.T) {
	p := newProject(t)
	rec := newRecorder()
	s := startFake(t, p, rec, "-mode", "garbage")
	select {
	case err := <-rec.exited:
		if err == nil || !strings.Contains(err.Error(), "stopped answering") {
			t.Fatalf("exit error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a server that sent a corrupt frame was left running and looked healthy")
	}
	if _, err := s.Definition(quick(t), p.main, callSite()); !errors.Is(err, ErrExited) {
		t.Fatalf("definition after a broken stream = %v", err)
	}
}

func TestShutdownOfAServerThatIgnoresItEndsAtTheDeadline(t *testing.T) {
	p := newProject(t)
	rec := newRecorder()
	s := startFake(t, p, rec, "-mode", "deaf")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	began := time.Now()
	s.Shutdown(ctx)
	if took := time.Since(began); took > 3*time.Second {
		t.Fatalf("shutdown of a deaf server took %v", took)
	}
	if _, err := s.Definition(quick(t), p.main, callSite()); !errors.Is(err, ErrExited) {
		t.Fatalf("the deaf server is still answering after shutdown: %v", err)
	}
}

func TestAFailedStartReturnsANilServer(t *testing.T) {
	p := newProject(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	spec := code.ServerSpec{Language: "Go", Name: "fakelsp", Command: fakeBinary, Args: []string{"-mode", "hang-init"}}
	s, err := New(Options{}).Start(ctx, spec, p.root, newRecorder().events(p.main))
	if err == nil || s != nil {
		t.Fatalf("a start that timed out must return a nil server and an error, got %v, %v", s, err)
	}
}

func fixmeLines(t *testing.T, rec *recorder) []int {
	t.Helper()
	select {
	case got := <-rec.diags:
		var lines []int
		for _, d := range got {
			lines = append(lines, d.Range.Start.Line)
		}
		return lines
	case <-time.After(10 * time.Second):
		t.Fatal("no diagnostics published")
		return nil
	}
}

func TestIncrementalServersReceiveLineSplicesThatKeepTheirCopyInStep(t *testing.T) {
	for _, incremental := range []bool{true, false} {
		p := newProject(t)
		rec := newRecorder()
		var args []string
		if incremental {
			args = []string{"-incremental"}
		}
		s := startFake(t, p, rec, args...)
		s.Open(p.main, "Go", []string{"package main", "", "var a = 1", "var b = 2 // FIXME"}, 1)
		if got := fixmeLines(t, rec); !slices.Equal(got, []int{3}) {
			t.Fatalf("incremental=%v: FIXME lines after open = %v", incremental, got)
		}
		s.Change(p.main, code.LineEdit{First: 2, OldLast: 2, Lines: []string{"var a = 1 // FIXME", "var c = 3"}}, 2)
		if got := fixmeLines(t, rec); !slices.Equal(got, []int{2, 4}) {
			t.Fatalf("incremental=%v: FIXME lines after a middle splice = %v", incremental, got)
		}
		s.Change(p.main, code.LineEdit{First: 4, OldLast: 4}, 3)
		if got := fixmeLines(t, rec); !slices.Equal(got, []int{2}) {
			t.Fatalf("incremental=%v: FIXME lines after deleting the last line = %v", incremental, got)
		}
		s.Change(p.main, code.LineEdit{First: 0, OldLast: 0, Lines: []string{"// FIXME first", "package main"}}, 4)
		if got := fixmeLines(t, rec); !slices.Equal(got, []int{0, 3}) {
			t.Fatalf("incremental=%v: FIXME lines after an insert at the top = %v", incremental, got)
		}
	}
}
