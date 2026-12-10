package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/buffer"
)

type switchableHistory struct {
	*history.Store
	broken *bool
}

func (s switchableHistory) Write(key, name string, data []byte) error {
	if *s.broken {
		return errors.New("history folder is a file")
	}
	return s.Store.Write(key, name, data)
}

func switchableFixture(t *testing.T, files map[string]string) (*fixture, *bool) {
	t.Helper()
	f := newFixture(t, files)
	broken := new(bool)
	f.w = NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: switchableHistory{history.New(f.fs, "/state"), broken}})
	return f, broken
}

func replaceAllText(t *testing.T, d *Document, text string) {
	t.Helper()
	if err := d.Apply([]buffer.Edit{{Range: buffer.Range{End: d.Buffer().End()}, Text: text}}); err != nil {
		t.Fatal(err)
	}
}

func TestUJSaveAfterReloadNeverReplacesTheVersionFromBeforeTheReload(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/n.md": "# N\n\nbase line\n"})
	d := f.open("/vault/n.md")
	insertAt(t, d, 3, 0, "MY SAVED PARAGRAPH\n")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	f.clock.now = f.clock.now.Add(5 * time.Second)
	f.write("/vault/n.md", "# N\n\nbase line\nTHEIR REWRITE\n")
	if err := f.w.Reload(d); err != nil {
		t.Fatal(err)
	}
	f.clock.now = f.clock.now.Add(5 * time.Second)
	insertAt(t, d, 0, 0, "x")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	if !keptCopy(f, "/vault/n.md", "# N\n\nbase line\nMY SAVED PARAGRAPH\n") {
		t.Fatalf("the save from before the reload was coalesced away: %s", reasons(f.w.Versions("/vault/n.md")))
	}
	if !keptCopy(f, "/vault/n.md", "# N\n\nbase line\nTHEIR REWRITE\n") {
		t.Fatalf("the reloaded text is not in history: %s", reasons(f.w.Versions("/vault/n.md")))
	}
	wantText(t, "disk", f.disk("/vault/n.md"), "x# N\n\nbase line\nTHEIR REWRITE\n")
}

func TestUJSaveAfterGitPutBackReloadKeepsTheParagraph(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/journal.md": "# Journal\n\nCOMMITTED\n"})
	d := f.open("/vault/journal.md")
	insertAt(t, d, 3, 0, "A whole paragraph I wrote and saved.\n")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	f.clock.now = f.clock.now.Add(3 * time.Second)
	f.write("/vault/journal.md", "# Journal\n\nCOMMITTED\n")
	if err := f.w.Reload(d); err != nil {
		t.Fatal(err)
	}
	f.clock.now = f.clock.now.Add(3 * time.Second)
	insertAt(t, d, 3, 0, "new line\n")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	if !keptCopy(f, "/vault/journal.md", "# Journal\n\nCOMMITTED\nA whole paragraph I wrote and saved.\n") {
		t.Fatalf("paragraph lost from history: %s", reasons(f.w.Versions("/vault/journal.md")))
	}
}

func TestUJQuickSaveThatCutsMostOfTheTextKeepsThePreviousVersion(t *testing.T) {
	for name, replacement := range map[string]string{
		"select all and type": "oops\n",
		"same length rewrite": strings.Repeat("z", 60) + "\n",
	} {
		f := historyFixture(t, map[string]string{"/vault/essay.md": "# Essay\n\n"})
		d := f.open("/vault/essay.md")
		draft := "# Essay\n\nFirst draft paragraph that took a while to write.\n"
		replaceAllText(t, d, draft)
		if err := f.w.Save(d); err != nil {
			t.Fatal(err)
		}
		f.clock.now = f.clock.now.Add(10 * time.Second)
		replaceAllText(t, d, replacement)
		if err := f.w.Save(d); err != nil {
			t.Fatal(err)
		}
		wantText(t, name+" disk", f.disk("/vault/essay.md"), replacement)
		if !keptCopy(f, "/vault/essay.md", draft) {
			t.Fatalf("%s: the draft was coalesced away: %s", name, reasons(f.w.Versions("/vault/essay.md")))
		}
	}
}

func TestUJRenameLinkRewriteRetriesInsteadOfWritingOverALogger(t *testing.T) {
	files := map[string]string{"/vault/Target.md": "# Target\n", "/vault/log.md": "# Log\n\nSee [[Target]].\nLOG-0\n"}
	f := historyFixture(t, files)
	logger := &appendingFS{FS: f.fs, path: "/vault/log.md", line: "LOG-1\n"}
	f.w = NewWorkspace(Options{FS: logger, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: history.New(f.fs, "/state")})
	if err := f.w.ScanVault(t.Context()); err != nil {
		t.Fatal(err)
	}
	logger.times = 1
	res, err := f.w.Rename("/vault/Target.md", "/vault/Bullseye.md")
	if err != nil {
		t.Fatal(err)
	}
	got := f.disk("/vault/log.md")
	if !strings.Contains(got, "LOG-1") {
		t.Fatalf("the logger's line was written over: %q", got)
	}
	if !strings.Contains(got, "[[Bullseye]]") || res.UpdatedLinks != 1 {
		t.Fatalf("link not rewritten after the retry: %q %+v", got, res)
	}
	if !keptCopy(f, "/vault/log.md", "# Log\n\nSee [[Target]].\nLOG-0\nLOG-1\n") {
		t.Fatalf("the copy before the rewrite is not kept: %s", reasons(f.w.Versions("/vault/log.md")))
	}
}

type appendingFS struct {
	*memfs.FS
	path  string
	line  string
	times int
}

func (a *appendingFS) ReadFile(p string) ([]byte, error) {
	data, err := a.FS.ReadFile(p)
	if err == nil && p == a.path && a.times > 0 {
		a.times--
		grown := append(append([]byte{}, data...), a.line...)
		if werr := a.FS.WriteFile(p, grown); werr != nil {
			return nil, werr
		}
	}
	return data, err
}

func TestUJHistoryFailureIsReportedAndBlocksReloads(t *testing.T) {
	f, broken := switchableFixture(t, map[string]string{"/vault/h.md": "# H\n\nORIG-H\n"})
	d := f.open("/vault/h.md")
	insertAt(t, d, 3, 0, "SAVE-ONE\n")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	if f.w.HistoryError() != nil {
		t.Fatal("history reported broken while it works")
	}
	*broken = true
	f.clock.now = f.clock.now.Add(2 * time.Minute)
	insertAt(t, d, 4, 0, "SAVE-TWO\n")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	if f.w.HistoryError() == nil {
		t.Fatal("a save that could not be kept in history said nothing")
	}
	f.write("/vault/h.md", "# H\n\nCLOBBERED\n")
	if conflicts := f.w.CheckExternalChanges(); len(conflicts) != 1 {
		t.Fatalf("reloaded by itself without a kept copy: conflicts=%d buffer=%q", len(conflicts), d.Buffer().Text())
	}
	wantText(t, "buffer kept", d.Buffer().Text(), "# H\n\nORIG-H\nSAVE-ONE\nSAVE-TWO\n")
	if err := f.w.Reload(d); !errors.Is(err, ErrMineNotKept) {
		t.Fatalf("reload without a kept copy = %v", err)
	}
	wantText(t, "buffer after refused reload", d.Buffer().Text(), "# H\n\nORIG-H\nSAVE-ONE\nSAVE-TWO\n")
	f.w.OverwriteUnkept(d)
	if err := f.w.Reload(d); err != nil {
		t.Fatalf("reload anyway = %v", err)
	}
	wantText(t, "reloaded anyway", d.Buffer().Text(), "# H\n\nCLOBBERED\n")
	*broken = false
	f.clock.now = f.clock.now.Add(2 * time.Minute)
	insertAt(t, d, 0, 0, "x")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	if f.w.HistoryError() != nil {
		t.Fatal("history still reported broken after it recovered")
	}
}

type tearingFS struct {
	*memfs.FS
	path string
	tear bool
}

func (t *tearingFS) WriteFile(p string, data []byte) error {
	if t.tear && p == t.path {
		_ = t.FS.WriteFile(p, data[:len(data)/2])
		return errors.New("no space left on device")
	}
	return t.FS.WriteFile(p, data)
}

func TestUJOwnFailedWriteIsNotReportedAsAnOutsideChange(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/linked.md": "ORIGINAL sentence.\n"})
	tearing := &tearingFS{FS: f.fs, path: "/vault/linked.md"}
	f.w = NewWorkspace(Options{FS: tearing, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state"})
	d := f.open("/vault/linked.md")
	insertAt(t, d, 0, 0, "NEW-HEAD paragraph pasted while the disk is full.\n")
	tearing.tear = true
	if err := f.w.Save(d); err == nil {
		t.Fatal("a failed write reported success")
	}
	if conflicts := f.w.CheckExternalChanges(); len(conflicts) != 0 || d.ExternallyChanged() {
		t.Fatal("MDO's own partial write was reported as a change made outside MDO")
	}
	if !d.DiskIncomplete() || !d.Modified() {
		t.Fatalf("incomplete=%v modified=%v", d.DiskIncomplete(), d.Modified())
	}
	wantText(t, "buffer", d.Buffer().Text(), "NEW-HEAD paragraph pasted while the disk is full.\nORIGINAL sentence.\n")
	tearing.tear = false
	if err := f.w.Save(d); err != nil {
		t.Fatalf("saving once there is room = %v", err)
	}
	wantText(t, "disk", f.disk("/vault/linked.md"), "NEW-HEAD paragraph pasted while the disk is full.\nORIGINAL sentence.\n")
	if d.DiskIncomplete() {
		t.Fatal("still flagged incomplete after a good save")
	}
}
