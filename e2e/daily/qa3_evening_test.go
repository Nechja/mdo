package daily_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func processState(t testing.TB, pid int) byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("/proc", itoa(pid), "stat"))
	if err != nil {
		t.Fatal(err)
	}
	return data[strings.LastIndexByte(string(data), ')')+2]
}

func waitState(t testing.TB, pid int, want byte) {
	t.Helper()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(5 * time.Second)
	for processState(t, pid) != want {
		select {
		case <-tick.C:
		case <-deadline:
			t.Fatalf("process %d never reached state %c", pid, want)
		}
	}
}

func TestQA3ADayOfInterruptionsLosesNothingAndTomorrowStartsWhereTodayEnded(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("needs /proc to stop and continue the process")
	}
	dir, home := realVault(t), t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "plan.md"), "# Plan\n\nfirst line\n")
	tm := start(t, harness.Launch{Dir: dir, Home: home, Args: []string{"plan.md", "README.md"}})
	tm.WaitFor("# Project")
	harness.WriteFile(t, filepath.Join(dir, "README.md"), "# Project pulled\n")
	tm.WaitFor("# Project pulled")
	tm.Press("alt+1")
	tm.WaitFor("first line")
	tm.Press("ctrl+end")
	tm.Type("typed before the resize")
	tm.Resize(80, 24)
	tm.Type(" and after it")
	tm.WaitFor("and after it")
	pid := pidOf(t, tm)
	if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	waitState(t, pid, 'T')
	tm.Type(", typed while asleep")
	if err := syscall.Kill(pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	tm.WaitFor("while asleep")
	tm.Resize(120, 36)
	tm.Press("ctrl+s")
	waitFile(t, tm, filepath.Join(dir, "plan.md"), func(got string) bool {
		return got == "# Plan\n\nfirst line\ntyped before the resize and after it, typed while asleep\n"
	})
	tm.Press("up")
	waitStatus(tm, "Ln 3, Col")
	harness.Quit(t, tm)

	tm = start(t, harness.Launch{Dir: dir, Home: home})
	tm.WaitFor("first line")
	s := waitStatus(tm, "Ln 3, Col")
	if line := s.Line(1); !strings.Contains(line, "plan.md") || !strings.Contains(line, "README.md") {
		t.Fatalf("the tabs were not restored: %q", line)
	}
	tm.Press("ctrl+w", "ctrl+w")
	tm.WaitFor("Recent")
	tm.WaitFor("plan.md")
	harness.Quit(t, tm)
}
