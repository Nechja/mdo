package app

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/gitstate"
)

func recoverable(f *fixture, p, text string) bool {
	if strings.Contains(f.disk(p), text) {
		return true
	}
	for _, v := range f.w.Versions(p) {
		if data, err := f.w.ReadVersion(p, v); err == nil && strings.Contains(string(data), text) {
			return true
		}
	}
	return false
}

func TestUJGradualDeletionsWithinTheCoalesceMinuteKeepEveryParagraph(t *testing.T) {
	cases := map[string][]string{
		"english paragraphs": {
			"Alpha harbour notes describe the morning tide and the ferry schedule for the whole week.",
			"Bravo orchard plans list the apple varieties, the pruning dates and who brings ladders.",
			"Charlie budget lines cover flour, sugar, butter and the new oven that arrives in May.",
			"Delta meeting minutes record the vote on the library roof and the volunteers for Saturday.",
			"Echo travel diary remembers the night train, the border crossing and the cold coffee.",
			"Foxtrot recipe card keeps the grandmother's measurements exactly as she wrote them down.",
		},
		"short spanish sentences": {
			"Pan dulce: veinte conchas para el sábado temprano.",
			"Pedido de harina y azúcar para la semana próxima.",
			"Llamar al proveedor de leche antes del mediodía.",
			"Pagar la renta del local el primer día del mes.",
			"Revisar el horno nuevo con el técnico el martes.",
		},
	}
	for name, paragraphs := range cases {
		t.Run(name, func(t *testing.T) {
			f := historyFixture(t, map[string]string{"/vault/notes.md": "# Notes\n"})
			d := f.open("/vault/notes.md")
			replaceAllText(t, d, "# Notes\n\n"+strings.Join(paragraphs, "\n\n")+"\n")
			if err := f.w.Save(d); err != nil {
				t.Fatal(err)
			}
			for i := range paragraphs {
				f.clock.now = f.clock.now.Add(2 * time.Second)
				replaceAllText(t, d, "# Notes\n\n"+strings.Join(paragraphs[i+1:], "\n\n")+"\n")
				if err := f.w.Save(d); err != nil {
					t.Fatal(err)
				}
			}
			for _, p := range paragraphs {
				if !recoverable(f, "/vault/notes.md", p) {
					t.Fatalf("%q is neither on disk nor in history: %s", p, reasons(f.w.Versions("/vault/notes.md")))
				}
			}
		})
	}
}

func TestUJTypingWithinTheMinuteStillCoalesces(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/diary.md": "# Diary\n"})
	d := f.open("/vault/diary.md")
	text := "# Diary\n\n"
	for i, word := range strings.Fields("Today the river was high and the bakery sold out of bread before noon again") {
		text += word + " "
		if i == 6 {
			text = strings.Replace(text, "river", "rivr", 1)
		}
		if i == 8 {
			text = strings.Replace(text, "rivr", "river", 1)
		}
		replaceAllText(t, d, text)
		if err := f.w.Save(d); err != nil {
			t.Fatal(err)
		}
		f.clock.now = f.clock.now.Add(2 * time.Second)
	}
	if got := reasons(f.w.Versions("/vault/diary.md")); got != "saved before-editing" {
		t.Fatalf("typing a sentence left %s", got)
	}
}

func TestUJRestoredTextSurvivesASecondCrashBeforeTheNextSnapshot(t *testing.T) {
	for name, background := range map[string]bool{"direct": false, "background": true} {
		t.Run(name, func(t *testing.T) {
			fsys := memfs.FromMap(map[string]string{"/vault/Kapitel 3.md": "Einleitung\n"})
			first := NewWorkspace(Options{FS: fsys, Root: "/vault", StateDir: "/state", PID: 11})
			d, _ := first.Open("/vault/Kapitel 3.md")
			insertAt(t, d, 1, 0, "RESTORE-ME paragraph typed before the first crash\n")
			if len(first.WriteRecovery()) != 1 {
				t.Fatal("no recovery written")
			}
			second := NewWorkspace(Options{FS: fsys, Root: "/vault", StateDir: "/state", PID: 12})
			if background {
				second.RecoveryInBackground()
			}
			r, ok := second.RecoveryFor("/vault/Kapitel 3.md")
			if !ok {
				t.Fatal("first crash not offered")
			}
			reopened, _ := second.Open("/vault/Kapitel 3.md")
			if err := second.ApplyRecovery(reopened, r); err != nil {
				t.Fatal(err)
			}
			insertAt(t, reopened, 0, 0, "typing on ")
			second.FlushRecovery()
			third := NewWorkspace(Options{FS: fsys, Root: "/vault", StateDir: "/state", PID: 13})
			again, ok := third.RecoveryFor("/vault/Kapitel 3.md")
			if !ok {
				t.Fatal("the restored text has no safety copy after a second crash")
			}
			data, _ := fsys.ReadFile(again.File)
			if !strings.Contains(string(data), "RESTORE-ME") {
				t.Fatalf("safety copy lacks the restored paragraph: %q", data)
			}
			if got := len(third.Recoveries()); got != 1 {
				t.Fatalf("offered %d copies of the same note", got)
			}
		})
	}
}

func TestUJRestoringTheSavedTextLeavesNoRecoveryBehind(t *testing.T) {
	fsys := memfs.FromMap(map[string]string{"/vault/same.md": "same\n"})
	first := NewWorkspace(Options{FS: fsys, Root: "/vault", StateDir: "/state", PID: 21})
	d, _ := first.Open("/vault/same.md")
	insertAt(t, d, 0, 0, "x")
	first.WriteRecovery()
	fsys.WriteFile("/vault/same.md", []byte("xsame\n"))
	second := NewWorkspace(Options{FS: fsys, Root: "/vault", StateDir: "/state", PID: 22})
	r, _ := second.RecoveryFor("/vault/same.md")
	reopened, _ := second.Open("/vault/same.md")
	if err := second.ApplyRecovery(reopened, r); err != nil {
		t.Fatal(err)
	}
	if got := NewWorkspace(Options{FS: fsys, Root: "/vault", StateDir: "/state", PID: 23}).Recoveries(); len(got) != 0 {
		t.Fatalf("recovery kept for text already on disk: %+v", got)
	}
}

type midWriteAppender struct {
	*memfs.FS
	lines map[string]int
	next  int
}

func (a *midWriteAppender) appendLine(p string) {
	if a.lines[p] <= 0 {
		return
	}
	a.lines[p]--
	a.next++
	data, _ := a.FS.ReadFile(p)
	a.FS.WriteFile(p, append(data, []byte("LOG-"+strings.Repeat("x", a.next)+"\n")...))
}

func (a *midWriteAppender) WriteFile(p string, data []byte) error {
	a.appendLine(p)
	return a.FS.WriteFile(p, data)
}

func (a *midWriteAppender) WriteFileIf(p string, data []byte, unchanged func([]byte) bool) error {
	a.appendLine(p)
	return a.FS.WriteFileIf(p, data, unchanged)
}

func appenderFixture(t *testing.T, files map[string]string, lines map[string]int) (*fixture, *midWriteAppender) {
	t.Helper()
	f := historyFixture(t, files)
	racing := &midWriteAppender{FS: f.fs, lines: map[string]int{}}
	f.w = NewWorkspace(Options{FS: racing, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: history.New(f.fs, "/state")})
	if err := f.w.ScanVault(t.Context()); err != nil {
		t.Fatal(err)
	}
	for p, n := range lines {
		racing.lines[p] = n
	}
	return f, racing
}

func TestUJRenameNeverWritesOverALineAppendedWhileTheLinkIsRewritten(t *testing.T) {
	files := map[string]string{
		"/vault/Target.md":          "# Target\n",
		"/vault/log.md":             "# Log\n\nSee [[Target]].\nLOG-0\n",
		"/vault/notes/Protokoll.md": "Siehe [[Target]].\n",
	}
	f, _ := appenderFixture(t, files, map[string]int{"/vault/log.md": 3, "/vault/notes/Protokoll.md": 1})
	res, err := f.w.Rename("/vault/Target.md", "/vault/Bullseye.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/vault/log.md", "/vault/notes/Protokoll.md"} {
		got := f.disk(p)
		if !strings.Contains(got, "[[Bullseye]]") {
			t.Fatalf("%s: link not rewritten: %q", p, got)
		}
		if !strings.Contains(got, "LOG-x") {
			t.Fatalf("%s: the appended line was written over: %q", p, got)
		}
	}
	if strings.Count(f.disk("/vault/log.md"), "LOG-") != 4 {
		t.Fatalf("log lost lines: %q", f.disk("/vault/log.md"))
	}
	if res.UpdatedLinks != 2 {
		t.Fatalf("updated %d links", res.UpdatedLinks)
	}
}

func TestUJRenameNamesEveryNoteItCouldNotUpdate(t *testing.T) {
	files := map[string]string{
		"/vault/Plan.md":      "# Plan\n",
		"/vault/a-log.md":     "[[Plan]]\n",
		"/vault/journal/b.md": "See [[Plan]] today.\n",
		"/vault/quiet.md":     "Also [[Plan]].\n",
	}
	f, _ := appenderFixture(t, files, map[string]int{"/vault/a-log.md": 1000, "/vault/journal/b.md": 1000})
	res, err := f.w.Rename("/vault/Plan.md", "/vault/Roadmap.md")
	var partial *LinksNotUpdatedError
	if !errors.As(err, &partial) {
		t.Fatalf("err = %v", err)
	}
	if strings.Join(partial.Files, " ") != "a-log.md journal/b.md" {
		t.Fatalf("named %v", partial.Files)
	}
	for _, name := range []string{"a-log.md", "journal/b.md"} {
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("message %q leaves out %s", err, name)
		}
	}
	if !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("cause lost: %v", err)
	}
	for _, p := range []string{"/vault/a-log.md", "/vault/journal/b.md"} {
		got := f.disk(p)
		if !strings.Contains(got, "[[Plan]]") || !strings.Contains(got, "LOG-") {
			t.Fatalf("%s was written over: %q", p, got)
		}
	}
	if !strings.Contains(f.disk("/vault/quiet.md"), "[[Roadmap]]") || res.UpdatedLinks != 1 {
		t.Fatalf("the quiet note was not updated: %q %+v", f.disk("/vault/quiet.md"), res)
	}
	if !f.w.exists("/vault/Roadmap.md") {
		t.Fatal("the rename itself did not happen")
	}
}

func utf16File(text string, bigEndian bool) string {
	out := []byte{0xFF, 0xFE}
	if bigEndian {
		out = []byte{0xFE, 0xFF}
	}
	for _, unit := range utf16.Encode([]rune(text)) {
		if bigEndian {
			out = append(out, byte(unit>>8), byte(unit))
		} else {
			out = append(out, byte(unit), byte(unit>>8))
		}
	}
	return string(out)
}

func TestUJUTF16NotesOpenAsTextAndSaveBackInUTF16(t *testing.T) {
	for name, big := range map[string]bool{"little endian": false, "big endian": true} {
		t.Run(name, func(t *testing.T) {
			original := "# Notizen\r\n\r\nGrüße aus Köln 😀\r\n"
			f := historyFixture(t, map[string]string{"/vault/windows.md": utf16File(original, big)})
			d := f.open("/vault/windows.md")
			if d.LooksBinary() {
				t.Fatal("a UTF-16 note opened as binary")
			}
			wantText(t, "buffer", d.Buffer().Text(), original)
			insertAt(t, d, 2, 0, "Neu: ")
			if err := f.w.Save(d); err != nil {
				t.Fatal(err)
			}
			wantText(t, "disk", f.disk("/vault/windows.md"), utf16File("# Notizen\r\n\r\nNeu: Grüße aus Köln 😀\r\n", big))
			if !keptCopy(f, "/vault/windows.md", original) {
				t.Fatalf("the text before the edit is not kept readable: %s", reasons(f.w.Versions("/vault/windows.md")))
			}
			insertAt(t, d, 0, 0, "x")
			job, ok := f.w.BeginAutosave(d)
			if !ok {
				t.Fatal("autosave refused")
			}
			f.w.FinishAutosave(f.w.RunAutosave(job))
			wantText(t, "autosaved disk", f.disk("/vault/windows.md"), utf16File("x# Notizen\r\n\r\nNeu: Grüße aus Köln 😀\r\n", big))
			if d.Modified() || len(f.w.CheckExternalChanges()) != 0 {
				t.Fatal("own UTF-16 save looked like an outside change")
			}
		})
	}
}

func TestUJUTF16NoteKeepsItsEncodingWhenALinkIsRewritten(t *testing.T) {
	f := historyFixture(t, map[string]string{
		"/vault/Target.md": "# Target\n",
		"/vault/index.md":  utf16File("Siehe [[Target]].\n", false),
	})
	if _, err := f.w.Rename("/vault/Target.md", "/vault/Ziel.md"); err != nil {
		t.Fatal(err)
	}
	wantText(t, "disk", f.disk("/vault/index.md"), utf16File("Siehe [[Ziel]].\n", false))
}

func TestUJBrokenUTF16AndUTF32StayBinary(t *testing.T) {
	f := newFixture(t, map[string]string{
		"/vault/odd.md":   "\xFF\xFEa\x00b",
		"/vault/utf32.md": "\xFF\xFE\x00\x00a\x00\x00\x00",
		"/vault/lone.md":  "\xFF\xFE\x00\xD8a\x00",
	})
	for _, p := range []string{"/vault/odd.md", "/vault/utf32.md", "/vault/lone.md"} {
		if _, err := f.w.Open(p); !errors.Is(err, ErrBinaryFile) {
			t.Errorf("%s: open = %v", p, err)
		}
	}
}

func resolveAll(text string, side gitstate.Resolution) string {
	lines := strings.Split(text, "\n")
	cs := gitstate.FindConflicts(lines)
	for i := len(cs) - 1; i >= 0; i-- {
		c := cs[i]
		lines = append(append(append([]string{}, lines[:c.Start]...), c.Resolve(lines, side)...), lines[c.End+1:]...)
	}
	return strings.Join(lines, "\n")
}

func TestUJKeepingMineInAnUnmergedFileKeepsTheirsInsideMarkers(t *testing.T) {
	mineText := "# Plan\n\nIntro stays.\n\nBudget: 40 (mine)\n\nOutro mine.\n"
	disk := "# Plan\n\nIntro stays.\n\n<<<<<<< HEAD\nBudget: 30\n=======\nBudget: 55 (theirs)\n>>>>>>> feature\n\nOutro.\nAppended by theirs.\n"
	cases := []struct {
		name      string
		mineOnTop bool
		yours     gitstate.Resolution
		theirs    string
	}{
		{"merge", true, gitstate.AcceptCurrent, "Budget: 55 (theirs)"},
		{"rebase", false, gitstate.AcceptIncoming, "Budget: 30"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := historyFixture(t, map[string]string{"/vault/plan.md": "# Plan\n\nIntro stays.\n\nBudget: 30\n\nOutro.\n"})
			d := f.open("/vault/plan.md")
			replaceAllText(t, d, mineText)
			f.write("/vault/plan.md", disk)
			if len(f.w.CheckExternalChanges()) != 1 {
				t.Fatal("outside change not flagged")
			}
			blocks, err := f.w.keepMineInsideConflict(d, c.mineOnTop)
			if err != nil {
				t.Fatal(err)
			}
			got := d.Buffer().Text()
			if blocks != 2 || len(gitstate.FindConflicts(strings.Split(got, "\n"))) != 2 {
				t.Fatalf("blocks = %d in %q", blocks, got)
			}
			wantText(t, "keep yours everywhere", resolveAll(got, c.yours), mineText)
			theirSide := resolveAll(got, 1-c.yours)
			for _, want := range []string{c.theirs, "Appended by theirs.", "Intro stays."} {
				if !strings.Contains(theirSide, want) {
					t.Fatalf("theirs lost %q: %q", want, theirSide)
				}
			}
			if !keptCopy(f, "/vault/plan.md", disk) {
				t.Fatalf("the conflicted file is not kept: %s", reasons(f.w.Versions("/vault/plan.md")))
			}
			if err := f.w.Save(d); err != nil {
				t.Fatalf("save after keeping mine inside the conflict: %v", err)
			}
			wantText(t, "disk", f.disk("/vault/plan.md"), got)
		})
	}
}

func TestUJYourSideFollowsTheGitOperationInProgress(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		top   bool
	}{
		"merge":            {map[string]string{"/vault/.git/HEAD": "ref: refs/heads/main\n", "/vault/.git/MERGE_HEAD": "abc\n"}, true},
		"rebase":           {map[string]string{"/vault/.git/HEAD": "abc\n", "/vault/.git/rebase-merge/head-name": "refs/heads/topic\n"}, false},
		"rebase worktree":  {map[string]string{"/vault/.git": "gitdir: /elsewhere/wt\n", "/elsewhere/wt/rebase-apply/head-name": "refs/heads/x\n"}, false},
		"no git operation": {map[string]string{}, true},
	}
	for name, c := range cases {
		files := map[string]string{"/vault/notes/n.md": "x\n"}
		for p, v := range c.files {
			files[p] = v
		}
		f := newFixture(t, files)
		if got := f.w.yoursOnTop("/vault/notes/n.md"); got != c.top {
			t.Errorf("%s: yours on top = %v", name, got)
		}
	}
}
