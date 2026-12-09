package proofing

import (
	"strings"
	"testing"
)

func TestQA6AMissingModelInABackgroundCheckOffersTheListFromTheStatusBar(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel, "gemma3:4b")
	tm := model(t, f, session{}, "check_on_save = true\n")
	f.answer(replyMissingModel)
	tm.Press("ctrl+end")
	tm.Type(" More.")
	tm.Press("ctrl+s")
	tm.WaitFor("Choose another in the status bar.")
	tm.ExpectNoText(setupTitle)
	waitStatus(tm, "Grammar: choose a model")
	tm.ClickText("Grammar: choose a model")
	s := tm.WaitFor(testModel + " is not on " + f.host() + " · pick one")
	find(t, s, "gemma3:4b")
	tm.SnapshotPNG("missing-model-from-status")
}

func TestQA6NextProblemWithASingleProblemDoesNotClaimToWrap(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"One.md": "# One\n\nA wrod here.\n"}, open: "One.md"}.start(t)
	tm.WaitFor("# One")
	waitStatus(tm, "Spelling: 1")
	tm.Press("f7")
	waitStatus(tm, "Problem 1 of 1")
	tm.Press("f7")
	tm.WaitStable(settle)
	if line := statusLine(tm.Screen()); !strings.Contains(line, "Problem 1 of 1") || strings.Contains(line, "wrapped") {
		t.Fatalf("status after the second F7: %q", line)
	}
}

func TestQA6SetupStopsCallingServersLocalOnceAnotherComputerIsListed(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := session{
		files: map[string]string{"Model.md": modelNote}, open: "Model.md", env: qa5Proxied(f),
		config: modelConfig(qa5Remote, testModel) + detectConfig(map[string]string{"Ollama": "http://" + closedPort(t) + "/v1"}),
	}.start(t)
	tm.WaitFor("# Model")
	openSetup(tm)
	s := tm.WaitFor("1 server found")
	find(t, s, "Model servers")
	if s.Contains("local server") || s.Contains("on this computer") {
		t.Fatalf("a server on another computer is described as local:\n%s", s.Text())
	}
}

func TestQA6SetupWithOnlyThisComputersServersSaysSo(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"Model.md": modelNote}, open: "Model.md",
		config: detectConfig(map[string]string{"Ollama": "http://" + closedPort(t) + "/v1"})}.start(t)
	tm.WaitFor("# Model")
	openSetup(tm)
	s := tm.WaitFor("0 local servers found")
	find(t, s, "Model servers on this computer")
}
