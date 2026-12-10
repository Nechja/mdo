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
	return untrusted(command) + "trust_all = true\n"
}

func untrusted(command string) string {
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
	t.Run("full sync", func(t *testing.T) { languageServerSession(t, "") })
	t.Run("incremental sync", func(t *testing.T) { languageServerSession(t, " -incremental") })
}

func languageServerSession(t *testing.T, flags string) {
	fake := rig.Build(t, fakeLSP)
	log := filepath.Join(t.TempDir(), "methods.log")
	dir := project(t, goProject)
	tm := open(t, dir, "cmd/shop/main.go", harness.Launch{Config: withServer(fake + flags + " -log " + log)})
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
	if flags != "" && !logHas(log, "range-change") {
		t.Fatal("an incremental server was sent whole documents")
	}
	if flags == "" && logHas(log, "range-change") {
		t.Fatal("a full-sync server was sent ranges")
	}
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
	expectStatus(t, tm, "Ln 13, Col 6")
	tm.Press("shift+f12")
	tm.WaitFor("(text search)")
}

func TestMissingLanguageServerCommandIsReportedAndTextSearchStillWorks(t *testing.T) {
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{Config: withServer("/nonexistent/gopls-nope")})
	tm.WaitFor("did not start")
	goTo(tm, 12, 19)
	tm.Press("f12")
	expectStatus(t, tm, "Ln 15, Col 6")
}

func TestRealGoplsWhenOptedIn(t *testing.T) {
	if os.Getenv("MDO_E2E_LSP") != "1" {
		t.Skip("set MDO_E2E_LSP=1 to run against gopls on PATH")
	}
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls is not on PATH")
	}
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{Config: "[plugins.code]\nlanguage_servers = true\ntrust_all = true\n"})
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

func TestStoppingAServerThatIsStillStartingReleasesWaitingRequests(t *testing.T) {
	fake := rig.Build(t, fakeLSP)
	log := filepath.Join(t.TempDir(), "hang.log")
	tm := open(t, project(t, goProject), "cmd/shop/main.go", harness.Launch{Config: withServer(fake + " -mode hang-init -log " + log)})
	waitForLog(t, log, "initialize")
	expectStatus(t, tm, "fakelsp starting")
	goTo(tm, 10, 17)
	tm.Press("f12")
	tm.WaitFor("Finding the definition of Open")
	tm.Press("f1")
	tm.WaitFor("Command Palette")
	tm.Type("stop language servers")
	tm.WaitFor("Stop Language Servers")
	tm.Press("enter")
	tm.WaitFor("func Open(path string) (*Store, error)")
	expectStatus(t, tm, "Ln 13, Col 6")
	tm.WaitGone("Finding the definition of Open")
	waitForNoProcess(t, log)
}

func logHas(path, method string) bool {
	data, _ := os.ReadFile(path)
	for _, line := range strings.Split(string(data), "\n") {
		if line == method {
			return true
		}
	}
	return false
}

func TestLanguageServersWaitForProjectTrustWhichPersistsAndCanBeRevoked(t *testing.T) {
	fake := rig.Build(t, fakeLSP)
	log := filepath.Join(t.TempDir(), "trust.log")
	home := t.TempDir()
	dir := project(t, goProject)
	config := untrusted(fake + " -log " + log)
	tm := open(t, dir, "cmd/shop/main.go", harness.Launch{Home: home, Config: config})
	tm.WaitFor("Language servers can run code")
	expectStatus(t, tm, "fakelsp untrusted")
	goTo(tm, 10, 17)
	tm.Press("f12")
	tm.WaitFor("func Open(path string) (*Store, error)")
	expectStatus(t, tm, "Ln 13, Col 6")
	if _, err := os.Stat(log); err == nil {
		t.Fatalf("the server started before the project was trusted:\n%s", harness.ReadFile(t, log))
	}
	tm.Press("alt+left")
	expectStatus(t, tm, "Ln 10, Col 17")
	tm.Press("f1")
	tm.WaitFor("Command Palette")
	tm.Type("trust this project")
	tm.WaitFor("Code: Trust This Project")
	tm.Press("enter")
	waitForLog(t, log, "initialize")
	waitForLog(t, log, "textDocument/didOpen")
	tm.WaitForFunc("the status shows the running server", func(s *rig.Screen) bool {
		line := statusLine(s)
		return strings.Contains(line, "fakelsp") && !strings.Contains(line, "untrusted") && !strings.Contains(line, "starting")
	})
	harness.Quit(t, tm)
	waitForNoProcess(t, log)
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}

	tm = open(t, dir, "cmd/shop/main.go", harness.Launch{Home: home, Config: config})
	waitForLog(t, log, "initialize")
	tm.ExpectNoText("Language servers can run code")
	tm.Press("f1")
	tm.WaitFor("Command Palette")
	tm.Type("revoke project trust")
	tm.WaitFor("Code: Revoke Project Trust")
	tm.Press("enter")
	expectStatus(t, tm, "fakelsp untrusted")
	waitForLog(t, log, "shutdown")
	waitForNoProcess(t, log)
	harness.Quit(t, tm)
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}

	tm = open(t, dir, "cmd/shop/main.go", harness.Launch{Home: home, Config: config})
	tm.WaitFor("Language servers can run code")
	expectStatus(t, tm, "fakelsp untrusted")
	tm.Press("alt+shift+a")
	time.Sleep(300 * time.Millisecond)
	if logHas(log, "initialize") {
		t.Fatal("the action key granted trust")
	}
	found := tm.Screen().FindAll("Trust")
	action := found[len(found)-1]
	tm.Click(action.X, action.Y)
	waitForLog(t, log, "initialize")
	if logHas(log, "shutdown") {
		t.Fatal("the trusted server was shut down right after starting")
	}
}

func TestRevokingInsideAFolderTrustedThroughItsParentOffersToRevokeTheParent(t *testing.T) {
	fake := rig.Build(t, fakeLSP)
	log := filepath.Join(t.TempDir(), "parent.log")
	home := t.TempDir()
	dir := project(t, goProject)
	parent := filepath.Dir(dir)
	list := filepath.Join(home, ".config", "mdo", "code-trusted-projects")
	harness.WriteFile(t, list, parent+"\n/some/sibling\n")
	tm := open(t, dir, "cmd/shop/main.go", harness.Launch{Home: home, Config: untrusted(fake + " -log " + log)})
	waitForLog(t, log, "initialize")
	tm.Press("f1")
	tm.WaitFor("Command Palette")
	tm.Type("revoke project trust")
	tm.WaitFor("Code: Revoke Project Trust")
	tm.Press("enter")
	tm.WaitFor("Trusted through")
	if got := harness.ReadFile(t, list); !strings.Contains(got, parent+"\n") || !strings.Contains(got, "/some/sibling") {
		t.Fatalf("revoking a subfolder changed the list:\n%s", got)
	}
	if logHas(log, "shutdown") {
		t.Fatal("the server stopped although the project is still trusted through its parent")
	}
	tm.Press("alt+shift+a")
	expectStatus(t, tm, "fakelsp untrusted")
	waitForLog(t, log, "shutdown")
	if got := harness.ReadFile(t, list); strings.Contains(got, parent+"\n") || !strings.Contains(got, "/some/sibling") {
		t.Fatalf("revoking the parent should remove exactly that entry:\n%s", got)
	}
}
