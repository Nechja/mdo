package proofing

import (
	"os"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	setupTitle   = "Writing help (AI)"
	setupCommand = "AI Setup…"
)

func detectConfig(servers map[string]string) string {
	var entries []string
	for _, name := range []string{"Ollama", "LM Studio", "llama.cpp"} {
		if base, ok := servers[name]; ok {
			entries = append(entries, "\""+name+"="+base+"\"")
		}
	}
	return "[plugins.grammar]\nenabled = true\ndetect = [" + strings.Join(entries, ", ") + "]\n"
}

func setupSession(t testing.TB, alive *fakeModelServer, s session) *rig.Term {
	t.Helper()
	s.files = map[string]string{"Model.md": modelNote}
	s.open = "Model.md"
	s.config += detectConfig(map[string]string{
		"Ollama": alive.base(), "LM Studio": "http://" + closedPort(t) + "/v1", "llama.cpp": "http://" + closedPort(t) + "/v1",
	})
	tm := s.start(t)
	tm.WaitFor("# Model")
	return tm
}

func openSetup(tm *rig.Term) *rig.Screen {
	palette(tm, setupCommand)
	return tm.WaitFor("Where should writing help run?")
}

func TestSetupDetectsLocalServersPicksAModelTestsAndSaves(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, "llama3.2:latest", "mistral:7b", "qwen2.5:14b")
	tm := setupSession(t, f, session{})
	waitStatus(tm, "Grammar: off")
	f.holdLists()
	openSetup(tm)
	s := tm.WaitFor("Looking for local model servers…")
	tm.SnapshotPNG("detecting")
	find(t, s, "looking…")
	for _, row := range []string{"Ollama", "LM Studio", "llama.cpp", "Custom server…", "Built-in rules", "Turn off"} {
		find(t, s, row)
	}
	f.releaseLists()
	s = tm.WaitFor(f.host() + " · 3 models")
	tm.WaitFor("1 local server found")
	tm.SnapshotPNG("detected")
	lmX, lmY := find(t, s, "LM Studio")
	if got := strings.TrimSpace(textAt(s, lmX, lmY, 30)); !strings.Contains(got, "not running") {
		t.Fatalf("a dead server is shown as %q", got)
	}
	disabled := rgb(themed(darkTheme).Style(theme.MenuItemDisabled).FG)
	if s.Cell(lmX, lmY).Fg != disabled {
		t.Fatalf("the dead server row is not dimmed: %v, want fg %v", s.Cell(lmX, lmY), disabled)
	}
	selected := rgb(themed(darkTheme).Style(theme.PickerItemSelected).BG)
	x, y := find(t, s, "Turn off")
	if s.Cell(x, y).Bg == selected || !strings.Contains(s.Line(y), "current") {
		t.Fatalf("“Turn off” must stay marked current without being preselected")
	}
	x, y = find(t, s, "Ollama")
	if s.Cell(x, y).Bg != selected {
		t.Fatalf("the live server is not preselected while grammar is off")
	}

	tm.Press("home", "enter")
	s = tm.WaitFor("Model on Ollama")
	tm.SnapshotPNG("models")
	for _, name := range []string{"llama3.2:latest", "mistral:7b", "qwen2.5:14b", "3 models"} {
		find(t, s, name)
	}
	tm.Type("mst")
	s = tm.WaitForFunc("the fuzzy filter to keep only mistral", func(s *rig.Screen) bool {
		return strings.Contains(s.Text(), "mistral:7b") && !strings.Contains(s.Text(), "qwen2.5:14b")
	})
	match := rgb(themed(darkTheme).Style(theme.PickerMatch).FG)
	x, y = find(t, s, "mistral:7b")
	if s.Cell(x, y).Fg != match {
		t.Fatalf("the matched letters are not highlighted")
	}
	tm.Press("enter")
	tm.WaitFor("Test and save")
	s = tm.WaitFor("Connected. The model checked a sample sentence and")
	tm.SnapshotPNG("tested")
	for _, want := range []string{f.base(), "mistral:7b", "stays on this computer", "reported 1 issue.", "Back", "Test Connection", "Save"} {
		find(t, s, want)
	}
	if !strings.Contains(f.sent(), "She dont like apples.") {
		t.Fatalf("the test did not run a real check: %q", f.sent())
	}
	if strings.Contains(f.sent(), "I think their going home") {
		t.Fatalf("the connection test sent the document")
	}
	tm.Press("enter")
	tm.WaitGone("Test and save")
	tm.WaitFor("Grammar checks use mistral:7b")
	waitStatus(tm, "Grammar: mistral:7b")
	for _, want := range []string{"provider = \"openai-compatible\"", "base_url = \"" + f.base() + "\"", "model = \"mistral:7b\""} {
		waitFile(t, tm, configFile(tm), want)
	}
	if data, _ := os.ReadFile(configFile(tm)); !strings.Contains(string(data), "[grammar]\nenabled = true") {
		t.Fatalf("saving did not turn grammar checking on:\n%s", data)
	}
	tm.Press("f6")
	waitGrammar(tm, "their going home", 11, darkTheme)

	openSetup(tm)
	s = tm.WaitFor(f.host() + " · 3 models")
	x, y = find(t, s, "Ollama")
	if !strings.Contains(s.Line(y), "current") {
		t.Fatalf("the configured server is not marked as current: %q", s.Line(y))
	}
	tm.Press("enter")
	s = tm.WaitFor("Model on Ollama")
	x, y = find(t, s, "mistral:7b")
	if s.Cell(x, y).Bg != selected {
		t.Fatalf("the configured model is not preselected")
	}
	tm.Press("esc")
	tm.WaitFor("Where should writing help run?")
	tm.Press("esc")
	tm.WaitGone(setupTitle)
	harness.Quit(t, tm)
}

func TestSetupCustomServerWithAPIKey(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel, "other-model")
	f.key = "s3cret-key"
	tm := setupSession(t, f, session{})
	openSetup(tm)
	tm.WaitFor("0 local servers found")
	tm.ClickText("Custom server…")
	s := tm.WaitFor("Custom model server")
	tm.SnapshotPNG("custom")
	find(t, s, "API key (optional)")
	find(t, s, "This computer: text stays on this machine.")
	tm.Press("ctrl+a")
	tm.Type("http://192.168.1.20:11434/v1")
	tm.WaitFor("Another computer: text is sent to 192.168.1.20:11434.")
	tm.Press("ctrl+a", "backspace", "enter")
	tm.WaitFor("Enter a server URL such as")
	tm.Type(f.base())
	tm.Press("tab")
	tm.Type("wrong")
	s = tm.WaitForFunc("the key to be masked", func(s *rig.Screen) bool {
		_, y, ok := s.Find("API key (optional)")
		return ok && strings.Contains(s.Line(y+1), "•••••") && !strings.Contains(s.Text(), "wrong")
	})
	tm.SnapshotPNG("masked-key")
	tm.Press("enter")
	s = tm.WaitFor("rejected the API")
	tm.SnapshotPNG("auth-error")
	find(t, s, "F5 retry")
	tm.Press("esc")
	tm.WaitFor("Custom model server")
	tm.Press("ctrl+a")
	tm.Type("s3cret-key")
	tm.Press("tab")
	tm.Press("enter")
	s = tm.WaitFor("Model on " + f.host())
	tm.WaitFor("other-model")
	if strings.Contains(tm.Screen().Text(), "s3cret") {
		t.Fatalf("the API key is visible on screen")
	}
	tm.ClickText(testModel)
	tm.WaitFor("Connected. The model checked a sample sentence and")
	if got := f.lastAuth(); got != "Bearer s3cret-key" {
		t.Fatalf("the server received Authorization %q", got)
	}
	tm.ClickText("Save")
	tm.WaitGone("Test and save")
	waitStatus(tm, "Grammar: "+testModel)
	waitFile(t, tm, configFile(tm), `api_key = "s3cret-key"`)
	waitFile(t, tm, configFile(tm), `model = "`+testModel+`"`)

	openSetup(tm)
	s = tm.WaitFor("0 local servers found")
	_, y := find(t, s, "Custom server…")
	if !strings.Contains(s.Line(y), "current") {
		t.Fatalf("the custom server is not marked as current: %q", s.Line(y))
	}
}

func TestSetupErrorStatesExplainWhatToDo(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := setupSession(t, f, session{})
	dead := closedPort(t)
	openSetup(tm)
	tm.WaitFor("1 local server found")
	tm.Press("home", "down", "down", "down", "enter")
	tm.WaitFor("Custom model server")
	tm.Press("ctrl+a")
	tm.Type("http://" + dead + "/v1")
	tm.Press("enter")
	s := tm.WaitFor("no model server at http://" + dead + "/v1")
	tm.SnapshotPNG("unreachable")
	failure := rgb(themed(darkTheme).Style(theme.DiagError).FG)
	x, y := find(t, s, "no model server at")
	if got := s.Cell(x, y); themed(darkTheme).Style(theme.DiagError).FG.IsSet() && got.Fg != failure {
		t.Fatalf("the error is drawn as %v; want the theme's error colour %v", got, failure)
	}
	tm.Press("f5")
	tm.WaitFor("no model server at http://" + dead + "/v1")
	tm.Type("typed-model")
	tm.WaitFor("Enter uses “typed-model”")
	tm.Press("enter")
	tm.WaitFor("Test and save")
	s = tm.WaitFor("no model server at")
	tm.SnapshotPNG("test-unreachable")
	tm.Press("esc")
	tm.WaitFor("Model on " + dead)
	tm.Press("esc")
	tm.WaitFor("Custom model server")
	tm.Press("esc")
	tm.WaitFor("Where should writing help run?")

	tm.Press("home", "enter")
	tm.WaitFor("Model on Ollama")
	tm.Type("ghost")
	tm.WaitFor("Use “ghost”")
	tm.Press("enter")
	s = tm.WaitFor("model ghost not found")
	tm.SnapshotPNG("model-missing")
	tm.Press("esc")
	tm.WaitFor("Model on Ollama")
	tm.Press("ctrl+a", "backspace")
	f.answer(replyGarbage)
	tm.WaitFor(testModel)
	tm.Press("enter")
	tm.WaitFor("returned non-JSON output")
	f.answer(replyIssues)
	tm.Type("t")
	tm.WaitFor("Connected. The model checked a sample sentence and")
	tm.Type("b")
	tm.WaitFor("Model on Ollama")
	tm.Press("esc", "esc")
	tm.WaitGone(setupTitle)
	waitStatus(tm, "Grammar: off")
	if data, _ := os.ReadFile(configFile(tm)); strings.Contains(string(data), `provider = "openai-compatible"`) {
		t.Fatalf("backing out of the dialog still changed the provider:\n%s", data)
	}
}

func TestSetupBuiltInRulesAndTurnOffFromTheStatusBar(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := setupSession(t, f, session{theme: lightTheme})
	s := tm.WaitForFunc("the status bar to settle with grammar off", func(s *rig.Screen) bool {
		return strings.Contains(statusLine(s), "Grammar: off") && strings.Contains(statusLine(s), "Spelling: 1")
	})
	x, _ := find(t, s, "Grammar: off")
	_, rows := s.Size()
	tm.Click(x+2, rows-1)
	s = tm.WaitFor("1 local server found")
	tm.SnapshotPNG("light")
	_, y := find(t, s, "Turn off")
	if !strings.Contains(s.Line(y), "current") {
		t.Fatalf("“Turn off” is not marked as the current choice: %q", s.Line(y))
	}
	tm.ClickText("Built-in rules")
	tm.WaitFor("Grammar checks use the built-in rules")
	waitStatus(tm, "Grammar: basic")
	waitFile(t, tm, configFile(tm), `provider = "rules"`)
	tm.Press("ctrl+end")
	tm.Type("It is is so.")
	waitGrammar(tm, "is is so", 5, lightTheme)

	menu(t, tm, "Tools", setupCommand)
	tm.WaitFor("1 local server found")
	tm.Press("end", "enter")
	tm.WaitFor("Grammar checking is off")
	waitStatus(tm, "Grammar: off")
	waitUndotted(tm, "is is so")
	waitFile(t, tm, configFile(tm), "[grammar]\nenabled = false")

	tm.Press("f6")
	tm.WaitFor("Where should writing help run?")
	tm.Press("esc")
	tm.WaitGone(setupTitle)
	menu(t, tm, "Tools", "Grammar Checking")
	waitStatus(tm, "Grammar: basic")
	waitGrammar(tm, "is is so", 5, lightTheme)
}

func TestSetupInATinyTerminalWithMouseAndResize(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, "llama3.2:latest", "mistral:7b")
	tm := setupSession(t, f, session{cols: 60, rows: 16, env: []string{"MDO_ICONS=ascii"}})
	openSetup(tm)
	s := tm.WaitFor("1 local server found")
	tm.SnapshotPNG("tiny-backend")
	for _, row := range []string{"Ollama", "LM Studio", "llama.cpp", "Custom server", "Built-in rules", "Turn off"} {
		find(t, s, row)
	}
	assertASCII(t, s, setupTitle)
	tm.Resize(100, 30)
	tm.WaitForFunc("the dialog to centre in the larger terminal", func(s *rig.Screen) bool {
		_, y, ok := s.Find(setupTitle)
		return ok && y > 4 && strings.Contains(s.Text(), "1 local server found")
	})
	tm.SnapshotPNG("resized")
	tm.Resize(60, 16)
	tm.WaitForFunc("the dialog to fit the small terminal again", func(s *rig.Screen) bool {
		cols, _ := s.Size()
		_, y, ok := s.Find(setupTitle)
		return cols == 60 && ok && y == 1 && strings.Contains(s.Text(), "1 local server found")
	})
	tm.ClickText("Ollama")
	s = tm.WaitFor("Model on Ollama")
	tm.SnapshotPNG("tiny-models")
	assertASCII(t, s, setupTitle)
	tm.ClickText("mistral:7b")
	s = tm.WaitFor("reported 1 issue.")
	tm.SnapshotPNG("tiny-test")
	assertASCII(t, s, setupTitle)
	for _, want := range []string{"Back", "Test Connection", "Save", "mistral:7b"} {
		find(t, s, want)
	}
	tm.ClickText("Back")
	tm.WaitFor("Model on Ollama")
	tm.ClickText("llama3.2:latest")
	tm.WaitFor("reported 1 issue.")
	tm.ClickText("Test Connection")
	tm.WaitFor("reported 1 issue.")
	tm.ClickText("Save")
	tm.WaitGone(setupTitle)
	waitFile(t, tm, configFile(tm), `model = "llama3.2:latest"`)
}
