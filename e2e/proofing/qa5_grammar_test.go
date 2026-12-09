package proofing

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

const qa5Remote = "http://grammar-box.lan:11434/v1"

func qa5Proxied(f *fakeModelServer) []string {
	return []string{"HTTP_PROXY=" + f.srv.URL, "http_proxy=" + f.srv.URL, "NO_PROXY=", "no_proxy="}
}

func TestQA5TestingARemoteServerAsksBeforeSendingTheSample(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := setupSession(t, f, session{env: qa5Proxied(f)})
	openSetup(tm)
	tm.WaitFor("1 local server found")
	tm.ClickText("Custom server…")
	tm.WaitFor("Custom model server")
	tm.Press("ctrl+a")
	tm.Type(qa5Remote)
	tm.Press("enter")
	tm.WaitFor("Model on grammar-box.lan:11434")
	tm.WaitFor(testModel)
	tm.Press("enter")
	s := tm.WaitFor("Send Text to Another Computer?")
	for _, want := range []string{"She dont like apples.", "grammar-box.lan:11434", "Send", "Cancel"} {
		find(t, s, want)
	}
	if f.chatCount() != 0 {
		t.Fatalf("the sample was sent before the user agreed")
	}
	tm.Press("esc")
	tm.WaitFor("Not tested: nothing was sent to grammar-box.lan:11434.")
	if f.chatCount() != 0 {
		t.Fatalf("the sample was sent after the user declined")
	}
	tm.ClickText("Test Connection")
	tm.WaitFor("Send Text to Another Computer?")
	tm.Press("enter")
	tm.WaitFor("Connected. The model checked a sample sentence and")
	if !strings.Contains(f.sent(), "She dont like apples.") {
		t.Fatalf("the test did not reach the server: %q", f.sent())
	}
	tm.ClickText("Test Connection")
	tm.ClickText("Save")
	tm.WaitGone("Test and save")
	tm.ExpectNoText("Send Text to Another Computer?")
	waitFile(t, tm, configFile(tm), "grammar-box.lan:11434")
}

func TestQA5TheModelPickerPreselectsAnEverydayModelNotTheFirstAlphabetically(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, "deepseek-r1:8b", "gemma4:26b", "gemma4:e4b", "gpt-oss:20b", "nomic-embed-text:latest")
	tm := setupSession(t, f, session{})
	openSetup(tm)
	tm.WaitFor(f.host() + " · 4 models")
	tm.Press("home", "enter")
	s := tm.WaitFor("Model on Ollama")
	tm.ExpectNoText("nomic-embed-text")
	selected := rgb(themed(darkTheme).Style(theme.PickerItemSelected).BG)
	x, y := find(t, s, "gemma4:e4b")
	if s.Cell(x, y).Bg != selected {
		t.Fatalf("gemma4:e4b is not preselected:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("Test and save")
	tm.WaitFor("gemma4:e4b")
}

func TestQA5TheConfiguredLANServerIsOfferedInSetup(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := session{
		files: map[string]string{"Model.md": modelNote}, open: "Model.md", env: qa5Proxied(f),
		config: modelConfig(qa5Remote, testModel) + detectConfig(map[string]string{"Ollama": "http://" + closedPort(t) + "/v1"}),
	}.start(t)
	tm.WaitFor("# Model")
	openSetup(tm)
	s := tm.WaitFor("grammar-box.lan:11434 · 1 model")
	_, y := find(t, s, "Configured server")
	if !strings.Contains(s.Line(y), "current") {
		t.Fatalf("the configured server is not marked current: %q", s.Line(y))
	}
	tm.Press("enter")
	tm.WaitFor("Model on grammar-box.lan:11434")
}

func TestQA5TheThinkingOptionWarnsThatSomeModelsFail(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"Model.md": modelNote}, open: "Model.md"}.start(t)
	tm.WaitFor("# Model")
	palette(tm, "Preferences")
	tm.WaitFor("Appearance")
	tm.ClickText("Grammar")
	tm.WaitFor("Let the model think first")
	tm.ClickText("Let the model think first")
	tm.WaitFor("some models fail")
}

func TestQA5AutosaveDoesNotSendTheNoteToTheModelButCtrlSDoes(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := model(t, f, session{}, "check_on_save = true\n[autosave]\nmode = \"after_delay\"\ndelay_ms = 250\n")
	tm.Press("ctrl+end")
	tm.Type(" Autosaved.")
	tm.WaitFor("Model.md ●")
	waitFile(t, tm, filepath.Join(tm.Dir(), "Model.md"), "Autosaved.")
	tm.WaitGone("Model.md ●")
	tm.Type(" Again.")
	waitFile(t, tm, filepath.Join(tm.Dir(), "Model.md"), "Again.")
	if n := f.chatCount(); n != 0 {
		t.Fatalf("autosave sent the note to the model %d times", n)
	}
	tm.Press("ctrl+s")
	waitGrammar(tm, "She dont like", 8, darkTheme)
}

func TestQA5F6WithGrammarOffAndNoServerTurnsOnTheBuiltInRulesWithEnter(t *testing.T) {
	t.Parallel()
	tm := session{
		files: map[string]string{"Model.md": modelNote}, open: "Model.md",
		config: detectConfig(map[string]string{"Ollama": "http://" + closedPort(t) + "/v1", "LM Studio": "http://" + closedPort(t) + "/v1", "llama.cpp": "http://" + closedPort(t) + "/v1"}),
	}.start(t)
	tm.WaitFor("# Model")
	waitStatus(tm, "Grammar: off")
	tm.Press("f6")
	tm.WaitFor("0 local servers found")
	tm.Press("enter")
	tm.WaitFor("Grammar checks use the built-in rules")
	waitStatus(tm, "Grammar: basic")
	tm.Press("ctrl+end")
	tm.Type("It is is so.")
	waitGrammar(tm, "is is so", 5, darkTheme)
}

func TestQA5TheConfiguredServerIsProbedWithItsAPIKey(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	f.key = "probe-key"
	tm := session{
		files: map[string]string{"Model.md": modelNote}, open: "Model.md",
		config: modelConfig(f.base(), testModel, "api_key = \"probe-key\"\n") + detectConfig(map[string]string{"Ollama": "http://" + closedPort(t) + "/v1"}),
	}.start(t)
	tm.WaitFor("# Model")
	openSetup(tm)
	s := tm.WaitFor(f.host() + " · 1 model")
	_, y := find(t, s, "Configured server")
	if !strings.Contains(s.Line(y), "current") {
		t.Fatalf("the configured server is not marked current: %q", s.Line(y))
	}
	tm.Press("enter")
	tm.WaitFor("Model on " + f.host())
	tm.Press("enter")
	tm.WaitFor("Connected. The model checked a sample sentence and")
	if got := f.lastAuth(); got != "Bearer probe-key" {
		t.Fatalf("the server received Authorization %q", got)
	}
}

func TestQA5ReplaceAllOnOtherLinesKeepsTheModelsFindingsInBetween(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := model(t, f, session{})
	tm.Press("f6")
	waitGrammar(tm, "their going", 11, darkTheme)
	waitGrammar(tm, "She dont", 8, darkTheme)
	tm.Press("ctrl+f")
	tm.WaitFor("Aa")
	tm.Press("alt+r")
	tm.Type("apples|won")
	tm.WaitFor("1 of 2")
	tm.Press("ctrl+r")
	tm.Type("X")
	tm.Press("alt+a")
	tm.WaitFor("Replaced 2 occurrences")
	tm.WaitFor("She dont like X.")
	tm.WaitFor("We could of X.")
	waitGrammar(tm, "their going", 11, darkTheme)
	tm.Press("ctrl+z")
	tm.WaitFor("She dont like apples.")
	waitGrammar(tm, "their going", 11, darkTheme)
}
