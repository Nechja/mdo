package rig

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExitCodes(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]int{"ctrl+q": 0, "ctrl+x": 3} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			tm := demo(t, Options{})
			tm.Press(key)
			if got := tm.WaitExit(); got != want {
				t.Fatalf("exit code = %d, want %d", got, want)
			}

			if got := tm.WaitExit(); got != want {
				t.Fatalf("second WaitExit = %d, want %d", got, want)
			}
		})
	}
}

func TestWaitExitTimesOut(t *testing.T) {
	t.Parallel()
	f := runFake(t, func(tb *fakeTB) {
		demo(tb, Options{}).WaitExit(150 * time.Millisecond)
	})
	mustContain(t, f.fatal, "timed out after 150ms waiting for the program to exit", "RIG DEMO")
}

func TestPanicFailsTheTest(t *testing.T) {
	t.Parallel()

	t.Run("recovered by Bubble Tea", func(t *testing.T) {
		t.Parallel()
		var code int
		f := runFake(t, func(tb *fakeTB) {
			tm := demo(tb, Options{})
			tm.Press("ctrl+p")

			code = tm.WaitExit()
		})
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if f.fatal != "" || len(f.errors) != 1 {
			t.Fatalf("want exactly one error from the cleanup, got fatal %q and errors %q", f.fatal, f.errors)
		}
		mustContain(t, f.errors[0], "the program crashed", "Caught panic", "demoapp: update panic", "goroutine ", "main.model.Update")
	})

	t.Run("unrecovered", func(t *testing.T) {
		t.Parallel()
		var code int
		f := runFake(t, func(tb *fakeTB) {
			tm := demo(tb, Options{})
			tm.Press("ctrl+g")
			code = tm.WaitExit()
		})
		if code != 2 {
			t.Errorf("exit code = %d, want 2, the Go runtime's for a panic", code)
		}
		if len(f.errors) != 1 {
			t.Fatalf("want one error from the cleanup, got %q", f.errors)
		}
		mustContain(t, f.errors[0], "the program crashed", "panic: demoapp: goroutine panic", "goroutine ")
	})

	t.Run("while waiting for something else", func(t *testing.T) {
		t.Parallel()
		start := time.Now()
		f := runFake(t, func(tb *fakeTB) {
			tm := demo(tb, Options{Timeout: time.Minute})
			tm.Press("ctrl+p")
			tm.WaitFor("this never appears")
		})

		if took := time.Since(start); took > 30*time.Second {
			t.Errorf("the wait took %v", took)
		}
		mustContain(t, f.fatal, `the program exited waiting for text "this never appears"`,
			"the program has exited with exit code 1", "the program crashed", "demoapp: update panic")
		if len(f.errors) != 0 {
			t.Errorf("the crash was reported again: %q", f.errors)
		}
	})

	t.Run("allowed", func(t *testing.T) {
		t.Parallel()
		var trace string
		f := runFake(t, func(tb *fakeTB) {
			tm := demo(tb, Options{AllowCrash: true})
			tm.Press("ctrl+p")
			tm.WaitExit()
			trace = tm.CrashTrace()
		})
		if f.Failed() {
			t.Errorf("AllowCrash did not keep the test from failing: %s", f.report())
		}
		mustContain(t, trace, "demoapp: update panic")
	})
}

func TestCrashTraceNeedsAStack(t *testing.T) {
	t.Parallel()

	for _, harmless := range []string{
		"",
		"panic: at the disco\r\n",
		"\x1b[1mfatal error: \x1b[mis a phrase\r\n",
		"notes on goroutine 12 [running]: something\r\n",
	} {
		if trace := crashTrace([]byte(harmless)); trace != "" {
			t.Errorf("crashTrace(%q) = %q", harmless, trace)
		}
	}
	race := "screen\r\n==================\r\nWARNING: DATA RACE\r\nWrite at 0x00c000012345 by goroutine 7:\r\n  main.f()\r\n\r\nGoroutine 7 (running) created at:\r\n  main.main()\r\n"
	if trace := crashTrace([]byte(race)); !strings.HasPrefix(trace, "WARNING: DATA RACE") {
		t.Errorf("a data race report was not recognised: %q", trace)
	}
	fatal := "\x1b[?1049lfatal error: all goroutines are asleep - deadlock!\r\n\r\ngoroutine 1 [chan receive]:\r\nmain.main()\r\n"
	if trace := crashTrace([]byte(fatal)); !strings.HasPrefix(trace, "fatal error: all goroutines") {
		t.Errorf("a fatal error was not recognised: %q", trace)
	}
}

func TestUnexpectedExitFailsTheTest(t *testing.T) {
	t.Parallel()
	f := runFake(t, func(tb *fakeTB) {
		tm := demo(tb, Options{})
		tm.Press("ctrl+x")

		tm.WaitForFunc("the exit", func(s *Screen) bool { return s.Exited })
	})
	if len(f.errors) != 1 {
		t.Fatalf("want one error from the cleanup, got %q", f.errors)
	}
	mustContain(t, f.errors[0], "exited on its own with exit code 3", "WaitExit")
}

func TestInputAfterExitFails(t *testing.T) {
	t.Parallel()
	f := runFake(t, func(tb *fakeTB) {
		tm := demo(tb, Options{})
		tm.Press("ctrl+q")
		tm.WaitExit()
		tm.Type("anyone there?")
	})
	mustContain(t, f.fatal, `Type("anyone there?"): the program has exited`)
}

func TestStartFailures(t *testing.T) {
	t.Parallel()
	f := runFake(t, func(tb *fakeTB) { Start(tb, Options{}) })
	mustContain(t, f.fatal, "Options.Cmd is empty")

	f = runFake(t, func(tb *fakeTB) { Start(tb, Options{Cmd: "/nonexistent/binary"}) })
	mustContain(t, f.fatal, "starting /nonexistent/binary")

	f = runFake(t, func(tb *fakeTB) { Build(tb, "./e2e/internal/nosuchpackage") })
	mustContain(t, f.fatal, `rig.Build("./e2e/internal/nosuchpackage")`, "go build")
}

func TestProgramThatIsNotATUI(t *testing.T) {
	t.Parallel()
	tm := Start(t, Options{Cmd: "/bin/sh", Args: []string{"-c", "printf 'plain \\033[1mbold\\033[m\\n'; exit 7"}})
	if code := tm.WaitExit(); code != 7 {
		t.Fatalf("exit code = %d, want 7", code)
	}
	scr := tm.ExpectStyleAt("bold", func(c Cell) bool { return c.Bold })
	if scr.Line(0) != "plain bold" || scr.AltScreen {
		t.Errorf("screen: %q alt=%t", scr.Line(0), scr.AltScreen)
	}

	f := runFake(t, func(tb *fakeTB) {
		tm := Start(tb, Options{Cmd: "/bin/sleep", Args: []string{"30"}, Timeout: 200 * time.Millisecond})
		tm.Type("x")
	})
	mustContain(t, f.fatal, "has not put the terminal into raw mode")
}

func TestWaitTimeoutDumpsTheScreen(t *testing.T) {
	t.Parallel()
	var start time.Time
	f := runFake(t, func(tb *fakeTB) {
		tm := demo(tb, Options{Cols: 50, Rows: 16})
		tm.Type("typed before the failure")
		tm.WaitFor("input: typed before the failure")
		start = time.Now()
		tm.WaitFor("text that never comes", 200*time.Millisecond)
	})
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("a 200ms timeout took %v", took)
	}
	t.Logf("the failure as the log shows it:\n%s", f.fatal)
	mustContain(t, f.fatal,
		`rig: timed out after 200ms waiting for text "text that never comes"`,
		`screen 50x16  cursor=(31,7) bar  alt=true  mouse=cell-motion  paste=true  title="demoapp keys=24"`,
		"     0         1         2         3         4         \n",
		"     01234567890123456789012345678901234567890123456789\n",
		"    ┌──────────────────────────────────────────────────┐\n",
		"  0 │RIG DEMO                                          │\n",
		"  7 │input: typed before the failure                   │\n",
		" 11 │env: TERM=xterm-256color COLORTERM=truecolor NO_CO│\n",
		"    └──────────────────────────────────────────────────┘",
	)

	dir := filepath.Join(os.Getenv(envArtifacts), sanitizePath(f.Name()))
	for _, name := range []string{"failure.txt", "failure.html", "session.cast"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Size() == 0 {
			t.Errorf("failure artifact %s: %v", name, err)
		}
	}
	txt, _ := os.ReadFile(filepath.Join(dir, "failure.txt"))
	mustContain(t, string(txt), "  7 │input: typed before the failure")
	mustContain(t, strings.Join(f.logs, "\n"), "failure artifacts", dir)
}

func TestWaitForFuncAndCursor(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	tm.Type("abc")
	scr := tm.WaitCursor(10, 7)
	if scr.Line(7) != "input: abc" {
		t.Errorf("the screen returned by WaitCursor is not the one with the cursor there: %q", scr.Line(7))
	}
	scr = tm.WaitForFunc("three keys", func(s *Screen) bool { return strings.Contains(s.Line(2), "n=3") })
	if !scr.Contains(`key: c text="c" n=3`) {
		t.Errorf("WaitForFunc returned a screen that does not satisfy the predicate:\n%s", scr.Dump())
	}
	tm.Press("enter")
	tm.WaitGone("input: abc")

	f := runFake(t, func(tb *fakeTB) {
		demo(tb, Options{}).WaitForFunc("the impossible", func(*Screen) bool { return false }, 100*time.Millisecond)
	})
	mustContain(t, f.fatal, "timed out after 100ms waiting for the impossible")
}

func TestWaitStable(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	tm.Type("settle")
	start := time.Now()
	scr := tm.WaitStable(150 * time.Millisecond)
	if took := time.Since(start); took < 150*time.Millisecond {
		t.Errorf("WaitStable(150ms) returned after %v", took)
	}

	if scr.Line(7) != "input: settle" {
		t.Errorf("screen after WaitStable: %q", scr.Line(7))
	}

	tm.WaitStable(400 * time.Millisecond)
	tm.Type("d")
	if scr = tm.WaitStable(150 * time.Millisecond); scr.Line(7) != "input: settled" {
		t.Errorf("WaitStable after a long quiet spell must still wait for the answer to new input: %q", scr.Line(7))
	}

	f := runFake(t, func(tb *fakeTB) {
		tm := Start(tb, Options{Cmd: "/bin/sh", Args: []string{"-c", "while :; do echo tick; sleep 0.02; done"}})
		tm.WaitStable(300*time.Millisecond, time.Second)
	})
	mustContain(t, f.fatal, "timed out after 1s waiting for the output to be quiet for 300ms", "tick")
}

func TestTimeoutFromEnvironment(t *testing.T) {
	t.Setenv(envTimeout, "250ms")
	f := runFake(t, func(tb *fakeTB) {
		demo(tb, Options{}).WaitFor("never")
	})
	mustContain(t, f.fatal, "timed out after 250ms")

	t.Setenv(envTimeout, "soon")
	f = runFake(t, func(tb *fakeTB) { Start(tb, Options{Cmd: "/bin/true"}) })
	mustContain(t, f.fatal, `MDO_E2E_TIMEOUT="soon" is not a positive duration`)
}

func TestKeyboardFromEnvironment(t *testing.T) {
	t.Setenv(envKeyboard, "kitty")
	tm := demo(t, Options{Args: []string{"-noactions"}})
	tm.WaitForFunc("the Kitty keyboard protocol", func(s *Screen) bool { return s.KittyKeyboard == 1 })
	tm.Press("ctrl+shift+p")
	tm.WaitFor("key: ctrl+shift+p")

	tm = demo(t, Options{Args: []string{"-noactions"}, Keyboard: KeyboardLegacy})
	tm.Press("ctrl+backspace")
	tm.WaitFor("key: ctrl+h")
}

func TestWithReportsToTheSubtest(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	t.Run("type", func(t *testing.T) {
		tm := tm.With(t)
		tm.Type("one")
		tm.ExpectLine(7, "input: one")
	})
	t.Run("continue", func(t *testing.T) {
		tm := tm.With(t)
		tm.Type(" two")
		tm.ExpectLine(7, "input: one two")
	})

	parent := &fakeTB{TB: t}
	sub := runFake(t, func(tb *fakeTB) {
		tm.With(parent).With(tb).WaitFor("never", 50*time.Millisecond)
	})
	if sub.fatal == "" || parent.Failed() {
		t.Errorf("the failure went to the wrong test: sub %q, parent failed %t", sub.fatal, parent.Failed())
	}
}

func TestSessionsAreIndependent(t *testing.T) {
	t.Parallel()
	const n = 6
	terms := make([]*Term, n)
	for i := range terms {
		terms[i] = demo(t, Options{Cols: 60 + i, Rows: 20 + i})
	}
	for i, tm := range terms {
		tm.Type(strings.Repeat(string(rune('a'+i)), 5+i))
		tm.Click(i, i)
	}
	for i, tm := range terms {
		tm.ExpectLine(7, "input: "+strings.Repeat(string(rune('a'+i)), 5+i))
		tm.WaitFor("size: " + itoa(60+i) + "x" + itoa(20+i))
		tm.WaitFor("x=" + itoa(i) + " y=" + itoa(i) + " mod=none n=2")
		if tm.Home() == terms[(i+1)%n].Home() || tm.Dir() == terms[(i+1)%n].Dir() {
			t.Errorf("sessions %d and %d share a directory", i, (i+1)%n)
		}
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestCloseIsIdempotentAndLeavesNothingBehind(t *testing.T) {

	tm := demo(t, Options{})
	pid := tm.s.cmd.Process.Pid
	tm.Type("x")
	tm.ExpectLine(7, "input: x")
	tm.Close()
	tm.Close()

	if leaked := leakedGoroutines(2 * time.Second); leaked != "" {
		t.Errorf("goroutines left after Close:\n%s", leaked)
	}
	if err := tm.s.cmd.Process.Signal(os.Signal(nil)); err == nil {
		t.Errorf("process %d still accepts signals after Close", pid)
	}
	if _, err := tm.s.ptmx.Write([]byte("x")); err == nil {
		t.Error("the PTY is still open after Close")
	}

	if got := tm.Screen().Line(0); got != "RIG DEMO" {
		t.Errorf("screen after Close: %q", got)
	}
}

func TestCloseKillsTheWholeProcessGroup(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	tm := Start(t, Options{Cmd: "/bin/sh", Args: []string{"-c", "sleep 300 & echo $! > " + pidFile + "; echo started; wait"}})
	tm.WaitFor("started")
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	child := strings.TrimSpace(string(data))
	tm.Close()

	deadline := time.Now().Add(5 * time.Second)
	for {
		stat, err := os.ReadFile("/proc/" + child + "/stat")
		if err != nil || strings.Contains(string(stat), ") Z ") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the program's child process %s survived Close", child)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRecording(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{Cols: 90, Rows: 20})
	tm.Type("récord 日本")
	tm.ExpectLine(7, "input: récord 日本")
	tm.Resize(70, 18)
	tm.ExpectLine(1, "size: 70x18")
	tm.Click(3, 3)
	tm.WaitFor("mouse: release left x=3 y=3")

	tm.s.mu.Lock()
	cast := tm.s.rec.cast(t.Name())
	tm.s.mu.Unlock()

	sc := bufio.NewScanner(bytes.NewReader(cast))
	sc.Buffer(nil, 1<<24)
	if !sc.Scan() {
		t.Fatal("empty recording")
	}
	var header struct {
		Version, Width, Height int
		Timestamp              int64
	}
	if err := json.Unmarshal(sc.Bytes(), &header); err != nil {
		t.Fatalf("header: %v", err)
	}
	if header.Version != 2 || header.Width != 90 || header.Height != 20 || header.Timestamp == 0 {
		t.Errorf("header = %+v", header)
	}

	var output, input strings.Builder
	var resizes []string
	last := -1.0
	for sc.Scan() {
		var event []any
		if err := json.Unmarshal(sc.Bytes(), &event); err != nil || len(event) != 3 {
			t.Fatalf("event %q: %v", sc.Text(), err)
		}
		at, kind, data := event[0].(float64), event[1].(string), event[2].(string)
		if at < last {
			t.Errorf("event at %v after one at %v", at, last)
		}
		last = at
		switch kind {
		case "o":
			output.WriteString(data)
		case "i":
			input.WriteString(data)
		case "r":
			resizes = append(resizes, data)
		default:
			t.Errorf("unknown event kind %q", kind)
		}
	}

	if output.String() != tm.Output() {
		t.Errorf("recorded output differs from the program's output:\n%q\n%q", output.String(), tm.Output())
	}
	if want := "récord 日本\x1b[<0;4;4M\x1b[<0;4;4m"; input.String() != want {
		t.Errorf("recorded input = %q, want %q", input.String(), want)
	}
	if len(resizes) != 1 || resizes[0] != "70x18" {
		t.Errorf("recorded resizes = %v", resizes)
	}
}

func TestRecorderKeepsSplitCharactersWhole(t *testing.T) {
	t.Parallel()
	var r recorder
	r.init(80, 24)
	text := "a日b😀c"
	for i := 0; i < len(text); i++ {
		r.output([]byte{text[i]})
	}
	var got strings.Builder
	for _, e := range r.events {
		if strings.ContainsRune(e.data, '�') {
			t.Errorf("event %q holds a broken character", e.data)
		}
		got.WriteString(e.data)
	}
	if got.String() != text {
		t.Errorf("recorded %q, want %q", got.String(), text)
	}
}
