package proofing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const (
	llmPatience = 5 * time.Minute
	llmNote     = "---\ntitle: weekly notes\n---\n# Weekly notes\n\n" +
		"Hi Sam, thanks for the update. Their going to send the invoice on Friday.\n\n" +
		"Run `npm install --save-dev` first and read the [setup guide](https://example.com/setup) before you start.\n\n" +
		"会議メモ 📝👩‍💻: The designers is happy with the new colours 🎨.\n\n" +
		"The quarterly report is attached. Revenue grew by eight percent.\n\n" +
		"We should of booked the room earlier.\n"
)

func llmHost(t testing.TB, base string) string {
	t.Helper()
	host := strings.TrimPrefix(strings.TrimPrefix(base, "http://"), "https://")
	host, _, _ = strings.Cut(host, "/")
	return host
}

func dotted(s *rig.Screen, anchor string, from, width int) bool {
	x, y, ok := s.Find(anchor)
	if !ok {
		return false
	}
	for i := from; i < from+width; i++ {
		if s.Cell(x+i, y).Underline == rig.UnderlineDotted {
			return true
		}
	}
	return false
}

func llmConsent(t testing.TB, tm *rig.Term, host string) {
	t.Helper()
	s := tm.WaitFor("Send Text to Another Computer?")
	find(t, s, host)
	tm.Press("enter")
	tm.WaitGone("Send Text to Another Computer?")
}

func waitChecked(tm *rig.Term) *rig.Screen {
	return tm.WaitForFunc("the grammar check to finish", func(s *rig.Screen) bool {
		line := statusLine(s)
		return !strings.Contains(line, "Checking grammar") &&
			(strings.Contains(line, "Grammar: no issues") || strings.Contains(line, " issue") || strings.Contains(line, "Grammar: error"))
	}, llmPatience)
}

func TestQA4LLMSetUpFromPreferencesThenCheckAndFix(t *testing.T) {
	base := llmServer(t)
	model := llmModel()
	host := llmHost(t, base)
	tm := session{files: map[string]string{"Notes.md": llmNote}, open: "Notes.md"}.start(t)
	tm.WaitFor("# Weekly notes")
	waitStatus(tm, "Grammar: off")

	tm.Press("shift+f9")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.ClickText("Grammar/AI")
	tm.WaitFor("Run grammar setup…")
	tm.ClickText("Run grammar setup…")
	tm.WaitFor("Where should grammar checks run?")
	tm.WaitForFunc("local detection to finish", func(s *rig.Screen) bool { return strings.Contains(s.Text(), "found · Enter select") })
	tm.ClickText("Custom server…")
	tm.WaitFor("Custom model server")
	tm.Press("ctrl+a")
	tm.Type(base)
	tm.WaitFor("Another computer: text is sent to " + host + ".")
	tm.Press("enter")
	s := tm.WaitFor("Model on "+host, 30*time.Second)
	s = tm.WaitForFunc("the model list", func(s *rig.Screen) bool { return strings.Contains(s.Text(), " models · Enter select") }, 30*time.Second)
	tm.SnapshotPNG("real-models")
	if strings.Contains(s.Text(), "embed") {
		t.Fatalf("an embedding model is offered for grammar checking:\n%s", s.Text())
	}
	tm.Type(model)
	tm.WaitFor(model)
	tm.Press("enter")
	find(t, tm.WaitFor("Test and save"), model)
	if !strings.HasPrefix(host, "localhost") && !strings.HasPrefix(host, "127.") {
		llmConsent(t, tm, host)
	}
	s = tm.WaitForFunc("the connection test", func(s *rig.Screen) bool {
		return strings.Contains(s.Text(), "Connected.") || strings.Contains(s.Text(), "✗") || strings.Contains(s.Text(), "not found")
	}, llmPatience)
	tm.SnapshotPNG("real-tested")
	find(t, s, "Connected. The model checked a sample sentence and")
	find(t, s, "text is sent to "+host)
	tm.Press("enter")
	tm.WaitGone("Test and save")
	waitStatus(tm, "Grammar: "+model)
	waitFile(t, tm, configFile(tm), `model = "`+model+`"`)
	waitFile(t, tm, configFile(tm), `base_url = "http://`+host+`/v1"`)
	tm.Press("esc")
	tm.WaitGone("Search settings, shortcuts and plugins")

	tm.Press("f6")
	waitStatus(tm, "Checking grammar · ")
	s = waitChecked(tm)
	tm.SnapshotPNG("real-checked")
	if strings.Contains(statusLine(s), "Grammar: error") {
		t.Fatalf("the check failed:\n%s", s.Text())
	}
	for _, want := range []struct {
		anchor      string
		from, width int
	}{{"Their going", 0, 5}, {"designers is", 10, 2}, {"should of", 7, 2}} {
		if !dotted(s, want.anchor, want.from, want.width) {
			t.Errorf("%q is not underlined:\n%s", want.anchor, s.Text())
		}
	}
	for _, clean := range []string{"Weekly notes", "title: weekly notes", "npm install --save-dev", "setup guide", "会議メモ", "colours", "The quarterly report is attached.", "Revenue grew by eight percent."} {
		if dotted(s, clean, 0, len([]rune(clean))) {
			t.Errorf("%q is underlined although it is correct or not prose:\n%s", clean, s.Text())
		}
	}

	palette(tm, "Fix All Grammar Issues")
	tm.WaitForFunc("the fixes to land", func(s *rig.Screen) bool { return !strings.Contains(s.Text(), "Their going") })
	tm.Press("ctrl+s")
	path := filepath.Join(tm.Dir(), "Notes.md")
	tm.WaitForFunc("the fixed note on disk", func(*rig.Screen) bool {
		data, _ := os.ReadFile(path)
		return !strings.Contains(string(data), "Their going")
	})
	data, _ := os.ReadFile(path)
	fixed := string(data)
	for _, keep := range []string{"---\ntitle: weekly notes\n---\n# Weekly notes\n", "Run `npm install --save-dev` first", "[setup guide](https://example.com/setup)", "会議メモ 📝👩‍💻: The designers", "colours 🎨.", "The quarterly report is attached. Revenue grew by eight percent.\n"} {
		if !strings.Contains(fixed, keep) {
			t.Errorf("fixing changed %q:\n%s", keep, fixed)
		}
	}
	for _, gone := range []string{"designers is", "should of"} {
		if strings.Contains(fixed, gone) {
			t.Errorf("%q survived Fix All:\n%s", gone, fixed)
		}
	}
	harness.Quit(t, tm)
}

func llmSession(t testing.TB, base, model, text string) *rig.Term {
	t.Helper()
	host := llmHost(t, base)
	cfg := modelConfig(base, model, "timeout_seconds = 120\n") + "[plugins.grammar]\nconfirmed_hosts = [\"" + host + "\"]\n"
	if strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.") {
		cfg = modelConfig(base, model, "timeout_seconds = 120\n")
	}
	tm := session{files: map[string]string{"Notes.md": text}, open: "Notes.md", config: cfg}.start(t)
	tm.WaitFor("Notes.md")
	waitStatus(tm, "Grammar: "+model)
	return tm
}

func TestQA4LLMTypingDuringACheckStaysFastAndDropsStaleResults(t *testing.T) {
	base := llmServer(t)
	doc, _ := corpusDocument(llmCorpus[:12])
	doc = "Their going to send the invoice on Friday.\n\n" + doc + "\n"
	tm := llmSession(t, base, llmModel(), doc)
	began := time.Now()
	tm.Press("f6")
	waitStatus(tm, "Checking grammar · ")
	tm.Press("ctrl+home", "end")
	var slowest time.Duration
	typed := ""
	for _, burst := range []string{" Adding", " a few", " words while", " it checks."} {
		sent := time.Now()
		tm.Type(burst)
		typed += burst
		tm.WaitFor("Friday."+typed, 2*time.Second)
		slowest = max(slowest, time.Since(sent))
	}
	if !strings.Contains(statusLine(tm.Screen()), "Checking grammar") {
		t.Logf("the check finished within %v, before the typing ended", time.Since(began))
	}
	if slowest > time.Second {
		t.Errorf("a burst of typing took %v to appear while a check was in flight", slowest)
	}
	s := waitChecked(tm)
	first := time.Since(began)
	tm.SnapshotPNG("typed-during-check")
	if dotted(s, "Adding a few words while it checks.", 0, 35) {
		t.Fatalf("a stale result was applied to the edited text:\n%s", s.Text())
	}
	if !dotted(s, "I has three", 0, 5) && !dotted(s, "should of booked", 0, 9) {
		t.Errorf("results for untouched paragraphs were not applied:\n%s", s.Text())
	}

	began = time.Now()
	tm.Press("f6")
	s = tm.WaitForFunc("the edited paragraph to be re-checked", func(s *rig.Screen) bool {
		return dotted(s, "Their going", 0, 5) && !strings.Contains(statusLine(s), "Checking grammar")
	}, llmPatience)
	second := time.Since(began)
	tm.SnapshotPNG("rechecked")
	if second > first/2+2*time.Second {
		t.Errorf("re-checking after one edit took %v, the first check %v: unchanged paragraphs were sent again", second, first)
	}
	t.Logf("first check %v, re-check after one edited paragraph %v, slowest typing echo %v", first, second, slowest)
}

func TestQA4LLMUnknownModelOffersTheServersModels(t *testing.T) {
	base := llmServer(t)
	model := llmModel()
	host := llmHost(t, base)
	tm := llmSession(t, base, "no-such-model:1b", llmNote)
	tm.Press("f6")
	s := tm.WaitFor("no-such-model:1b is not on "+host, time.Minute)
	tm.SnapshotPNG("unknown-model")
	find(t, s, "Model on "+host)
	tm.WaitFor(model)
	tm.Type(model)
	tm.Press("enter")
	tm.WaitFor("Connected. The model checked a sample sentence and", llmPatience)
	tm.Press("enter")
	tm.WaitGone("Test and save")
	waitStatus(tm, "Grammar: "+model)
	tm.Press("f6")
	s = waitChecked(tm)
	if !dotted(s, "should of", 7, 2) {
		t.Errorf("checking with the newly picked model found nothing:\n%s", s.Text())
	}
}
