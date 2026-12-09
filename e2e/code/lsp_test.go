package code_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func withServer(command string) string {
	return "[plugins.code]\nserver_go = \"" + command + "\"\n"
}

func waitForLog(t testing.TB, path, method string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(path)
		for _, line := range strings.Split(string(data), "\n") {
			if line == method {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	data, _ := os.ReadFile(path)
	t.Fatalf("the language server never received %s; it saw:\n%s", method, data)
}

func TestLanguageServerAnswersDefinitionHoverAndDiagnostics(t *testing.T) {
	fake := rig.Build(t, fakeLSP)
	log := filepath.Join(t.TempDir(), "methods.log")
	dir := project(t, goProject)
	tm := open(t, dir, "cmd/shop/main.go", harness.Launch{Config: withServer(fake + " -log " + log)})
	expectStatus(t, tm, "fakelsp")
	waitForLog(t, log, "textDocument/didOpen")
	goTo(tm, 10, 17)
	tm.Press("f12")
	tm.WaitFor("func Open(path string) (*Store, error)")
	waitForLog(t, log, "textDocument/definition")
	tm.Press("alt+left")
	expectStatus(t, tm, "Ln 10, Col 17")
	goTo(tm, 12, 19)
	tm.Press("alt+k")
	tm.WaitFor("hover for total")
	tm.Press("esc")
	goTo(tm, 13, 2)
	tm.Press("end", "enter")
	tm.Type("// FIXME later")
	tm.WaitFor("▲")
	tm.Press("alt+p")
	tm.WaitFor("fake: FIXME found")
	tm.WaitFor("Code 1")
	tm.Press("esc", "ctrl+l", "backspace")
	tm.WaitGone("fake: FIXME found")
	goTo(tm, 11, 4)
	tm.Press("shift+f12")
	tm.WaitFor("References to Add")
	tm.WaitFor("(language server)")
	harness.Quit(t, tm)
	waitForLog(t, log, "shutdown")
	waitForLog(t, log, "exit")
	waitForNoProcess(t, log)
}

func waitForNoProcess(t testing.TB, marker string) {
	t.Helper()
	if _, err := exec.LookPath("pgrep"); err != nil {
		t.Skip("pgrep is not available")
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err := exec.Command("pgrep", "-f", marker).Run(); err != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the language server (%s) outlived mdo", marker)
}

func TestCrashingLanguageServerFallsBackToTextSearch(t *testing.T) {
	fake := rig.Build(t, fakeLSP)
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{Config: withServer(fake + " -mode crash")})
	expectStatus(t, tm, "fakelsp stopped")
	goTo(tm, 10, 17)
	tm.Press("f12")
	tm.WaitFor("func Open(path string) (*Store, error)")
	expectStatus(t, tm, "Ln 13, Col 10")
	tm.Press("shift+f12")
	tm.WaitFor("(text search)")
}

func TestMissingLanguageServerCommandIsReportedAndTextSearchStillWorks(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{Config: withServer("/nonexistent/gopls-nope")})
	tm.WaitFor("did not start")
	goTo(tm, 12, 19)
	tm.Press("f12")
	expectStatus(t, tm, "Ln 15, Col 11")
}

func TestRealGoplsWhenOptedIn(t *testing.T) {
	if os.Getenv("MDO_E2E_LSP") != "1" {
		t.Skip("set MDO_E2E_LSP=1 to run against gopls on PATH")
	}
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls is not on PATH")
	}
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{Config: "[plugins.code]\nlanguage_servers = true\n"})
	tm.WaitForFunc("gopls ready", func(s *rig.Screen) bool {
		line := statusLine(s)
		return strings.Contains(line, "gopls") && !strings.Contains(line, "starting")
	}, 60*time.Second)
	goTo(tm, 10, 17)
	tm.Press("f12")
	tm.WaitFor("func Open(path string) (*Store, error)", 30*time.Second)
	goTo(tm, 11, 4)
	tm.Press("alt+left")
	goTo(tm, 11, 4)
	tm.Press("shift+f12")
	tm.WaitFor("(language server)", 30*time.Second)
	tm.WaitFor("2 references in 2 files")
}
