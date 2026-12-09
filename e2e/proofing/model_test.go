package proofing

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const testModel = "proof-7b"

func model(t testing.TB, f *fakeModelServer, s session, extra ...string) *rig.Term {
	t.Helper()
	if s.files == nil {
		s.files = map[string]string{"Model.md": modelNote}
	}
	s.open = "Model.md"
	if s.config == "" {
		s.config = modelConfig(f.base(), testModel, extra...)
	}
	tm := s.start(t)
	tm.WaitFor("# Model")
	waitStatus(tm, "Grammar: "+testModel)
	return tm
}

func TestGrammarModelChecksOnCommandOnly(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := model(t, f, session{})
	tm.Press("ctrl+end")
	tm.Type("More words here.")
	tm.WaitFor("More words here.")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Model.md")
	s := tm.WaitStable(2 * settle)
	if f.chatCount() != 0 {
		t.Fatalf("the model was asked %d times without Check Grammar", f.chatCount())
	}
	if !undotted(s, "She dont like") {
		t.Fatalf("an issue is underlined before any check ran")
	}

	f.hold()
	tm.Press("f6")
	s = waitStatus(tm, "Checking grammar · "+f.host()+"/"+testModel)
	tm.SnapshotPNG("checking")
	f.release()
	waitGrammar(tm, "She dont like", 8, darkTheme)
	waitSquiggle(tm, "dont like", 4, darkTheme)
	s = waitGrammar(tm, "their going home", 11, darkTheme)
	waitGrammar(tm, "could of won", 8, darkTheme)
	tm.SnapshotPNG("checked")
	waitStatus(tm, "Grammar: 3 issues")
	waitStatus(tm, "Grammar: "+testModel)
	if !undotted(s, "I think") || !undotted(s, "More words here") {
		t.Fatalf("text outside the reported fragments is underlined")
	}
	if sent := f.sent(); !strings.Contains(sent, "She dont like apples.") || !strings.Contains(sent, "More words here.") {
		t.Fatalf("the model did not receive the document text: %q", sent)
	}

	x, y := find(t, s, "their going home")
	tm.MouseMove(x+2, y)
	tm.WaitFor("Their versus they're")
	tm.ExpectText("Suggestion: they're going")
	tm.RightClick(x+2, y)
	tm.WaitFor("Replace with “they're going”")
	tm.ClickText("Replace with “they're going”")
	tm.WaitFor("I think they're going home.")
	waitUndotted(tm, "they're going home")
	tm.Press("ctrl+z")
	tm.WaitFor("I think their going home.")
	tm.Press("ctrl+y")
	tm.WaitFor("I think they're going home.")
	if !marked(tm.Screen(), "She dont like", 8, rig.UnderlineDotted, grammarColour(darkTheme)) {
		t.Fatalf("fixing one issue removed another one")
	}
	save(t, tm, "Model.md", "I think they're going home.\n")
	before := f.chatCount()
	tm.WaitStable(2 * settle)
	if f.chatCount() != before {
		t.Fatalf("saving ran a check although check_on_save is off")
	}
	harness.Quit(t, tm)
}

func TestGrammarModelCheckFromMenuAndPalette(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := model(t, f, session{theme: lightTheme})
	menu(t, tm, "Tools", "Check Grammar")
	waitGrammar(tm, "She dont like", 8, lightTheme)
	tm.SnapshotPNG("checked-light")
	palette(tm, "Dismiss All Grammar Issues")
	waitUndotted(tm, "She dont like")
	palette(tm, "Check Grammar")
	waitStatus(tm, "Grammar: no issues found")
}

func TestGrammarModelCheckCanBeCancelled(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := model(t, f, session{})
	f.hold()
	tm.Press("f6")
	waitChecking(tm)
	tm.Press("esc")
	waitStatus(tm, "Grammar check cancelled")
	tm.WaitForFunc("the busy indicator to leave", func(s *rig.Screen) bool {
		return !strings.Contains(statusLine(s), "Checking grammar") && strings.Contains(statusLine(s), "Grammar: "+testModel)
	})
	f.release()
	s := tm.WaitStable(2 * settle)
	if !undotted(s, "She dont like") {
		t.Fatalf("a cancelled check still decorated the text")
	}

	f.hold()
	tm.Press("f6")
	waitChecking(tm)
	palette(tm, "Cancel Grammar Check")
	tm.WaitForFunc("the busy indicator to leave", func(s *rig.Screen) bool {
		return !strings.Contains(statusLine(s), "Checking grammar") && strings.Contains(statusLine(s), "Grammar check cancelled")
	})
	f.release()
	s = tm.WaitStable(2 * settle)
	if !undotted(s, "She dont like") {
		t.Fatalf("a cancelled check still decorated the text")
	}
	tm.Press("f6")
	waitGrammar(tm, "She dont like", 8, darkTheme)
}

func TestGrammarModelResultsFollowEditsMadeDuringTheCheck(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := model(t, f, session{})
	f.hold()
	tm.Press("f6")
	waitChecking(tm)
	tm.Press("ctrl+home", "end", "enter", "enter", "up")
	tm.Type("A new line pushes everything down.")
	x, y := find(t, tm.WaitFor("pushes everything down."), "their going home")
	tm.Click(x, y)
	tm.Type("really ")
	tm.WaitFor("I think really their going home.")
	f.release()
	s := waitGrammar(tm, "She dont like", 8, darkTheme)
	waitGrammar(tm, "could of won", 8, darkTheme)
	tm.SnapshotPNG("after-edits")
	waitStatus(tm, "Grammar: 2 issues (1 result on edited lines skipped)")
	s = tm.WaitStable(settle)
	for y, line := range s.Lines() {
		for x := range []rune(line) {
			c := s.Cell(x, y)
			if c.Underline != rig.UnderlineDotted {
				continue
			}
			inFirst := within(line, "She dont", x)
			inLast := within(line, "could of", x)
			if !inFirst && !inLast {
				t.Fatalf("a grammar underline is misplaced at (%d,%d) on %q", x, y, line)
			}
		}
	}

	tm.Press("ctrl+a")
	f.hold()
	tm.Press("f6")
	waitChecking(tm)
	tm.Type("Everything replaced.")
	waitStatus(tm, "Grammar check cancelled: the text changed")
	f.release()
	tm.WaitForFunc("the busy indicator to leave", func(s *rig.Screen) bool {
		return !strings.Contains(statusLine(s), "Checking grammar")
	})
}

func TestGrammarModelErrorsAreActionable(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := model(t, f, session{})
	f.answer(replyMissingModel)
	tm.Press("f6")
	tm.WaitFor("model " + testModel + " not found")
	s := tm.WaitFor(testModel + " is not on " + f.host() + " · pick one")
	tm.SnapshotPNG("model-missing")
	find(t, s, "Model on "+f.host())
	waitStatus(tm, "Grammar: error")
	if !undotted(s, "She dont like") {
		t.Fatalf("a failed check decorated the text")
	}
	tm.Press("esc")
	tm.WaitGone(setupTitle)

	f.answer(replyGarbage)
	tm.Press("f6")
	tm.WaitFor("returned non-JSON")
	waitStatus(tm, "Grammar: error")

	f.answer(replyIssues)
	tm.Press("f6")
	waitGrammar(tm, "She dont like", 8, darkTheme)
	waitStatus(tm, "Grammar: "+testModel)
}

func TestGrammarModelServerDownAndTimeout(t *testing.T) {
	t.Parallel()
	dead := closedPort(t)
	tm := session{
		files: map[string]string{"Model.md": modelNote}, open: "Model.md",
		config: modelConfig("http://"+dead+"/v1", testModel),
	}.start(t)
	tm.WaitFor("# Model")
	tm.Press("f6")
	tm.WaitFor("no model server at")
	tm.WaitFor("http://" + dead + "/v1")
	waitStatus(tm, "Grammar: error")
	harness.Quit(t, tm)

	f := newFakeModelServer(t, testModel)
	tm = model(t, f, session{}, "timeout_seconds = 1\n")
	f.hold()
	tm.Press("f6")
	waitStatus(tm, "Checking grammar · "+f.host()+"/"+testModel+" · waiting for the model…")
	f.release()
	waitGrammar(tm, "She dont like", 8, darkTheme)
	f.hold()
	tm.Press("ctrl+end")
	tm.Type(" Changed.")
	tm.Press("f6")
	tm.WaitFor("timed out")
	waitStatus(tm, "Grammar: error")
}

func TestGrammarModelCheckOnSave(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := model(t, f, session{}, "check_on_save = true\n")
	tm.Press("ctrl+end")
	tm.Type("Typing never asks the model.")
	tm.WaitStable(2 * settle)
	if f.chatCount() != 0 {
		t.Fatalf("typing asked the model %d times", f.chatCount())
	}
	tm.Press("ctrl+s")
	waitGrammar(tm, "She dont like", 8, darkTheme)
	waitStatus(tm, "Grammar: 3 issues")

	menu(t, tm, "Tools", "Check Grammar on Save")
	waitFile(t, tm, configFile(tm), "check_on_save = false")
	palette(tm, "Dismiss All Grammar Issues")
	waitUndotted(tm, "She dont like")
	tm.Type("!")
	before := f.chatCount()
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Model.md")
	tm.WaitStable(2 * settle)
	if f.chatCount() != before {
		t.Fatalf("saving asked the model although check on save was turned off")
	}
}

func TestGrammarRemoteServerNeedsConsentBeforeTheFirstSend(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	const remote = "http://grammar-box.lan:11434/v1"
	tm := session{
		files: map[string]string{"Model.md": modelNote}, open: "Model.md",
		config: modelConfig(remote, testModel),
		env:    []string{"HTTP_PROXY=" + f.srv.URL, "http_proxy=" + f.srv.URL, "NO_PROXY=", "no_proxy="},
	}.start(t)
	tm.WaitFor("# Model")
	tm.Press("f6")
	s := tm.WaitFor("Send Text to Another Computer?")
	tm.SnapshotPNG("consent")
	for _, want := range []string{"“Model.md”", remote, testModel, "not this computer", "Send", "Cancel"} {
		find(t, s, want)
	}
	if f.chatCount() != 0 {
		t.Fatalf("text was sent before the user agreed")
	}
	tm.Press("esc")
	waitStatus(tm, "Grammar check cancelled: nothing was sent")
	tm.Press("f6")
	tm.WaitFor("Send Text to Another Computer?")
	tm.ClickText("Cancel")
	waitStatus(tm, "nothing was sent")
	tm.WaitStable(settle)
	if f.chatCount() != 0 {
		t.Fatalf("text was sent after the user declined")
	}

	tm.Press("f6")
	tm.WaitFor("Send Text to Another Computer?")
	f.hold()
	tm.Press("enter")
	waitStatus(tm, "Checking grammar · ollama/"+testModel+" · waiting for the model…")
	f.release()
	waitGrammar(tm, "She dont like", 8, darkTheme)
	if f.chatCount() == 0 {
		t.Fatalf("the request did not reach the server")
	}
	waitFile(t, tm, configFile(tm), "grammar-box.lan:11434")

	palette(tm, "Dismiss All Grammar Issues")
	waitUndotted(tm, "She dont like")
	tm.Press("f6")
	waitStatus(tm, "Grammar: no issues found")
	tm.ExpectNoText("Send Text to Another Computer?")
}

func within(line, fragment string, x int) bool {
	at := strings.Index(line, fragment)
	if at < 0 {
		return false
	}
	start := len([]rune(line[:at]))
	return x >= start && x < start+len([]rune(fragment))
}
