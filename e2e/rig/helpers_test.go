package rig

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const demoPkg = "./e2e/internal/demoapp"

func TestMain(m *testing.M) {

	artifacts, err := os.MkdirTemp("", "rig-selftest-artifacts-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if os.Getenv(envArtifacts) == "" {
		if err := os.Setenv(envArtifacts, artifacts); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	code := m.Run()
	if err := os.RemoveAll(artifacts); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if code == 0 {
		if leaked := leakedGoroutines(5 * time.Second); leaked != "" {
			fmt.Fprintf(os.Stderr, "rig goroutines still running after every test has ended:\n%s\n", leaked)
			code = 1
		}
	}
	os.Exit(code)
}

func leakedGoroutines(patience time.Duration) string {
	deadline := time.Now().Add(patience)
	for {
		buf := make([]byte, 1<<20)
		buf = buf[:runtime.Stack(buf, true)]
		var leaked []string
		for _, g := range strings.Split(string(buf), "\n\n") {
			if strings.Contains(g, "mdoffice/e2e/rig.(*session)") || strings.Contains(g, "mdoffice/e2e/rig.(*inputQueue)") {
				leaked = append(leaked, g)
			}
		}
		if len(leaked) == 0 {
			return ""
		}
		if time.Now().After(deadline) {
			return strings.Join(leaked, "\n\n")
		}
		runtime.Gosched()
		time.Sleep(10 * time.Millisecond)
	}
}

func demo(t testing.TB, opts Options) *Term {
	t.Helper()
	opts.Cmd = Build(t, demoPkg)
	tm := Start(t, opts)
	cols, rows := tm.Screen().Size()
	tm.WaitFor(fmt.Sprintf("size: %dx%d", cols, rows))
	return tm
}

type fakeTB struct {
	testing.TB

	mu       sync.Mutex
	failed   bool
	fatal    string
	errors   []string
	logs     []string
	cleanups []func()
}

func (f *fakeTB) Helper() {}

func (f *fakeTB) Name() string { return f.TB.Name() + "/fake" }

func (f *fakeTB) Failed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.failed
}

func (f *fakeTB) Fatalf(format string, args ...any) {
	f.mu.Lock()
	f.failed = true
	f.fatal = fmt.Sprintf(format, args...)
	f.mu.Unlock()
	runtime.Goexit()
}

func (f *fakeTB) Errorf(format string, args ...any) {
	f.mu.Lock()
	f.failed = true
	f.errors = append(f.errors, fmt.Sprintf(format, args...))
	f.mu.Unlock()
}

func (f *fakeTB) Logf(format string, args ...any) {
	f.mu.Lock()
	f.logs = append(f.logs, fmt.Sprintf(format, args...))
	f.mu.Unlock()
}

func (f *fakeTB) Cleanup(fn func()) {
	f.mu.Lock()
	f.cleanups = append(f.cleanups, fn)
	f.mu.Unlock()
}

func runFake(t *testing.T, body func(tb *fakeTB)) *fakeTB {
	t.Helper()
	f := &fakeTB{TB: t}
	inGoroutine := func(fn func()) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			fn()
		}()
		<-done
	}
	inGoroutine(func() { body(f) })
	for {
		f.mu.Lock()
		n := len(f.cleanups)
		var fn func()
		if n > 0 {
			fn = f.cleanups[n-1]
			f.cleanups = f.cleanups[:n-1]
		}
		f.mu.Unlock()
		if fn == nil {
			break
		}
		inGoroutine(fn)
	}
	return f
}

func (f *fakeTB) report() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(append([]string{f.fatal}, f.errors...), "\n")
}

func mustContain(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
