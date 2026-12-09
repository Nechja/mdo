package proofing

import (
	"os"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestQA4GrammarRecheckSendsOnlyTheChangedParagraph(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	tm := model(t, f, session{})
	tm.Press("f6")
	waitStatus(tm, "Grammar: 3 issues")
	before := f.chatCount()

	x, y := find(t, tm.Screen(), "We could of won.")
	tm.Click(x+len("We could of won."), y)
	tm.Type(" Then we left.")
	tm.WaitFor("We could of won. Then we left.")
	waitUndotted(tm, "could of won")
	tm.Press("f6")
	waitGrammar(tm, "could of won", 8, darkTheme)
	s := waitStatus(tm, "Grammar: 3 issues")
	if !marked(s, "She dont like", 8, rig.UnderlineDotted, grammarColour(darkTheme)) || !marked(s, "their going home", 11, rig.UnderlineDotted, grammarColour(darkTheme)) {
		t.Fatalf("issues in unchanged paragraphs were lost on the re-check")
	}
	sent := f.sentSince(before)
	if len(sent) != 1 || !strings.Contains(sent[0], "Then we left.") || strings.Contains(sent[0], "She dont") || strings.Contains(sent[0], "their going") {
		t.Fatalf("the re-check sent %q; want only the edited paragraph", sent)
	}
}

func TestQA4GrammarStreamedThinkingReplyLandsOnTheRightCellsAfterCJKAndEmoji(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	f.answer(replyStreamedThinking)
	note := "# Model\n\n会議メモ 📝👩‍💻: She dont like the new colours 🎨.\n\nPlain line.\n"
	tm := model(t, f, session{files: map[string]string{"Model.md": note}})
	tm.Press("f6")
	s := waitGrammar(tm, "She dont", 8, darkTheme)
	tm.SnapshotPNG("cjk-emoji")
	if !undotted(s, "会議メモ 📝👩‍💻:") || !undotted(s, "like the new colours") {
		t.Fatalf("the underline spills outside “She dont”:\n%s", s.Text())
	}
	waitStatus(tm, "Grammar: 1 issue")
	x, y := find(t, s, "She dont")
	tm.RightClick(x+1, y)
	tm.WaitFor("Replace with “She doesn't”")
	tm.ClickText("Replace with “She doesn't”")
	save(t, tm, "Model.md", "会議メモ 📝👩‍💻: She doesn't like the new colours 🎨.\n")
}

func TestQA4GrammarSetupTakesABareServerAddressAndHidesEmbeddingModels(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, "nomic-embed-text:latest", "gemma4:e4b", "tiny:1b")
	f.tags = `{"models":[{"name":"gemma4:e4b","details":{"family":"gemma4","parameter_size":"8.0B"}},{"name":"nomic-embed-text:latest","details":{"family":"nomic-bert","parameter_size":"137M"}},{"name":"tiny:1b","details":{"family":"llama","parameter_size":"1.2B"}}]}`
	tm := setupSession(t, f, session{})
	openSetup(tm)
	tm.WaitFor("1 local server found")
	tm.ClickText("Custom server…")
	tm.WaitFor("Custom model server")
	tm.Press("ctrl+a")
	tm.Type(f.srv.URL)
	tm.Press("enter")
	s := tm.WaitFor("2 models · Enter select")
	tm.SnapshotPNG("bare-url-models")
	if strings.Contains(s.Text(), "nomic-embed-text") {
		t.Fatalf("the embedding model is offered:\n%s", s.Text())
	}
	_, y := find(t, s, "gemma4:e4b")
	if !strings.Contains(s.Line(y), "8.0B") {
		t.Fatalf("the model row does not show its size: %q", s.Line(y))
	}
	tm.ClickText("gemma4:e4b")
	tm.WaitFor("Connected. The model checked a sample sentence and")
	tm.Press("enter")
	tm.WaitGone("Test and save")
	waitFile(t, tm, configFile(tm), `base_url = "`+f.base()+`"`)
}

func TestQA4GrammarShowsResultsAsParagraphsFinishAndSurvivesTheServerGoingAway(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, testModel)
	note := "# Model\n\nShe dont like apples.\n\n```\ncode\n```\n\nWe could of won.\n"
	tm := model(t, f, session{files: map[string]string{"Model.md": note}})
	f.holdOnly("could of")
	tm.Press("f6")
	waitGrammar(tm, "She dont like", 8, darkTheme)
	s := waitStatus(tm, "Checking grammar · "+f.host()+"/"+testModel+" · 1/2")
	tm.SnapshotPNG("partial")
	if !undotted(s, "could of won") {
		t.Fatalf("a paragraph still being checked is underlined")
	}
	f.release()
	waitGrammar(tm, "could of won", 8, darkTheme)
	waitStatus(tm, "Grammar: 2 issues")

	f.srv.Close()
	tm.Press("ctrl+end")
	tm.Type("They was late.")
	tm.Press("f6")
	tm.WaitFor("Grammar: no model server at")
	tm.WaitFor(f.base())
	s = waitStatus(tm, "Grammar: error")
	if !marked(s, "She dont like", 8, rig.UnderlineDotted, grammarColour(darkTheme)) || !marked(s, "could of won", 8, rig.UnderlineDotted, grammarColour(darkTheme)) {
		t.Fatalf("a failed re-check wiped the issues that are still valid:\n%s", s.Text())
	}
	if data, _ := os.ReadFile(configFile(tm)); strings.Contains(string(data), "enabled = false") {
		t.Fatalf("a server outage changed the settings:\n%s", data)
	}
}

func TestQA4GrammarAsksTheModelNotToThinkUnlessThePreferenceIsOn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, extra, want string
	}{{"default", "", "none"}, {"thinking", "[plugins.grammar]\nthinking = true\n", "absent"}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeModelServer(t, testModel)
			tm := model(t, f, session{}, tc.extra)
			tm.Press("f6")
			waitStatus(tm, "Grammar: 3 issues")
			got := f.efforts()
			if len(got) == 0 {
				t.Fatal("no check reached the server")
			}
			for _, e := range got {
				if e != tc.want {
					t.Fatalf("reasoning_effort was %q in %v; want %q", e, got, tc.want)
				}
			}
		})
	}
}
