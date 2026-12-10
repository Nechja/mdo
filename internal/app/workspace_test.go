package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
)

func TestSaveKeepsLineEndingsAndFinalNewlineState(t *testing.T) {
	originals := map[string]string{
		"/vault/crlf.md":          "one\r\ntwo\r\nthree\r\n",
		"/vault/crlf-no-final.md": "one\r\ntwo\r\nthree",
		"/vault/lf.md":            "one\ntwo\n",
		"/vault/lf-no-final.md":   "one\ntwo",
	}
	f := newFixture(t, originals)
	for p, original := range originals {
		d := f.open(p)
		insertAt(t, d, 0, 0, "X")
		if err := f.w.Save(d); err != nil {
			t.Fatal(err)
		}
		wantText(t, p, f.disk(p), "X"+original)
	}
}

func TestSaveRestoresFinalNewlineTheUserRemoved(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "one\r\ntwo\r\n"})
	d := f.open("/vault/a.md")
	if err := d.ReplaceLines(2, 2, nil); err != nil {
		t.Fatal(err)
	}
	wantText(t, "buffer", d.Buffer().Text(), "one\r\ntwo")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	wantText(t, "disk", f.disk("/vault/a.md"), "one\r\ntwo\r\n")
}

func TestOpenMissingPathSavesNewFileWithFinalNewlineAndParents(t *testing.T) {
	f := newFixture(t, nil)
	d := f.open("/vault/deep/er/new.md")
	if d.Modified() {
		t.Fatal("an empty document bound to a missing path must start unmodified")
	}
	insertAt(t, d, 0, 0, "hello")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	wantText(t, "disk", f.disk("/vault/deep/er/new.md"), "hello\n")
	if d.Modified() {
		t.Error("document still modified after save")
	}
	if _, ok := f.w.Vault().Note("/vault/deep/er/new.md"); !ok {
		t.Error("saved note missing from the vault index")
	}
}

func TestOpenRejectsDirectoriesAndBinaryFiles(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/dir/x.md": "x", "/vault/blob.md": "a\x00b"})
	if _, err := f.w.Open("/vault/dir"); !errors.Is(err, ErrIsDirectory) {
		t.Errorf("directory: got %v", err)
	}
	if _, err := f.w.Open("/vault/blob.md"); !errors.Is(err, ErrBinaryFile) {
		t.Errorf("binary: got %v", err)
	}
	if len(f.w.Documents()) != 0 {
		t.Error("rejected files must not leave documents behind")
	}
}

func TestOpenSamePathTwiceReturnsSameDocument(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/sub/a.md": "a\n"})
	first := f.open("/vault/sub/a.md")
	second := f.open("/vault/sub/../sub/./a.md")
	third := f.open("sub/a.md")
	if first != second || first != third {
		t.Fatal("same file opened as different documents")
	}
	if f.count(first, DocOpened) != 1 {
		t.Errorf("DocOpened emitted %d times", f.count(first, DocOpened))
	}
}

func TestUntitledNumbersAreReusedButIDsAreNot(t *testing.T) {
	f := newFixture(t, nil)
	a, b, c := f.w.New(""), f.w.New(""), f.w.New("")
	f.w.Close(b)
	d := f.w.New("")
	if d.Name() != "Untitled-2" {
		t.Errorf("got %s, want Untitled-2", d.Name())
	}
	if e := f.w.New(""); e.Name() != "Untitled-4" {
		t.Errorf("got %s, want Untitled-4", e.Name())
	}
	ids := []int{a.ID(), b.ID(), c.ID(), d.ID()}
	slices.Sort(ids)
	if len(slices.Compact(ids)) != 4 {
		t.Errorf("document ids reused: %v", ids)
	}
}

func TestUntitledModifiedTracksContent(t *testing.T) {
	f := newFixture(t, nil)
	if f.w.New("").Modified() {
		t.Error("empty untitled document reported modified")
	}
	if !f.w.New("draft").Modified() {
		t.Error("untitled document with content reported unmodified")
	}
}

func TestSaveUntitledFailsWithErrUntitled(t *testing.T) {
	f := newFixture(t, nil)
	if err := f.w.Save(f.w.New("x")); !errors.Is(err, ErrUntitled) {
		t.Fatalf("got %v", err)
	}
}

func TestSaveAsBindsUntitledDocument(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/taken.md": "t\n"})
	taken := f.open("/vault/taken.md")
	d := f.w.New("draft")
	if err := f.w.SaveAs(d, "/vault/taken.md"); !errors.Is(err, ErrAlreadyOpen) {
		t.Fatalf("saving over an open document: got %v", err)
	}
	if !d.Untitled() || taken.Buffer().Text() != "t\n" {
		t.Fatal("failed SaveAs changed state")
	}
	if err := f.w.SaveAs(d, "/vault/notes/draft.md"); err != nil {
		t.Fatal(err)
	}
	wantText(t, "disk", f.disk("/vault/notes/draft.md"), "draft\n")
	if d.Untitled() || d.Modified() || d.Name() != "draft.md" || f.w.Find("/vault/notes/draft.md") != d {
		t.Errorf("document not rebound: path=%q modified=%v", d.Path(), d.Modified())
	}
	if got := f.kinds(d); !slices.Equal(got, []EventKind{DocOpened, DocRenamed, DocSaved}) {
		t.Errorf("events %v", got)
	}
	if n := f.w.New("").Name(); n != "Untitled-1" {
		t.Errorf("untitled number not released: %s", n)
	}
}

func TestSaveAsFailureLeavesDocumentBoundToOldPath(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n", "/vault/file": "x"})
	d := f.open("/vault/a.md")
	if err := f.w.SaveAs(d, "/vault/file/under-a-file.md"); err == nil {
		t.Fatal("expected an error")
	}
	if d.Path() != "/vault/a.md" || f.count(d, DocRenamed) != 0 {
		t.Errorf("path %q after failed SaveAs", d.Path())
	}
}

func TestMarkdownCacheIsInvalidatedBeforeListenersRun(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "plain\n"})
	d := f.open("/vault/a.md")
	if d.Markdown().HeadingLevel(0) != 0 {
		t.Fatal("precondition: line 0 is not a heading")
	}
	seen := -1
	f.w.OnEvent(func(e Event) {
		if e.Kind == DocChanged {
			seen = e.Doc.Markdown().HeadingLevel(0)
		}
	})
	insertAt(t, d, 0, 0, "## ")
	if seen != 2 {
		t.Errorf("listener saw heading level %d, want 2", seen)
	}
}

func TestReplaceLinesIsOneUndoStepAndKeepsCursorInPlace(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\nbb\ncc\ndd\ne"})
	d := f.open("/vault/a.md")
	b := d.Buffer()
	insertAt(t, d, 0, 1, "!")
	b.MoveTo(buffer.Pos{Line: 2, Col: 1}, false)
	if err := d.ReplaceLines(1, 3, []string{"x", "yyyy"}); err != nil {
		t.Fatal(err)
	}
	wantText(t, "replaced", b.Text(), "a!\nx\nyyyy\ne")
	if got := b.Cursor(); got != (buffer.Pos{Line: 2, Col: 1}) {
		t.Errorf("cursor %v", got)
	}
	b.Undo()
	wantText(t, "after one undo", b.Text(), "a!\nbb\ncc\ndd\ne")
	if err := d.ReplaceLines(3, 4, nil); err != nil {
		t.Fatal(err)
	}
	wantText(t, "trailing lines removed", b.Text(), "a!\nbb\ncc")
	if err := d.ReplaceLines(0, 0, nil); err != nil {
		t.Fatal(err)
	}
	wantText(t, "leading line removed", b.Text(), "bb\ncc")
	if err := d.ReplaceLines(1, 5, nil); !errors.Is(err, buffer.ErrBadRange) {
		t.Errorf("out of range: got %v", err)
	}
}

func TestExternalChangeReloadsCleanDocumentSilently(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "one\ntwo\nthree\n"})
	d := f.open("/vault/a.md")
	d.Buffer().MoveTo(buffer.Pos{Line: 2, Col: 4}, false)
	f.write("/vault/a.md", "short\r\nx")
	if got := f.w.CheckExternalChanges(); len(got) != 0 {
		t.Fatalf("clean document reported as conflict: %v", got)
	}
	wantText(t, "buffer", d.Buffer().Text(), "short\r\nx")
	if d.Modified() || d.ExternallyChanged() {
		t.Error("silently reloaded document must be clean")
	}
	if got := d.Buffer().Cursor(); got != (buffer.Pos{Line: 1, Col: 1}) {
		t.Errorf("cursor not clamped: %v", got)
	}
	if f.count(d, DocChanged) != 1 {
		t.Errorf("DocChanged emitted %d times", f.count(d, DocChanged))
	}
	insertAt(t, d, 0, 0, "X")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	wantText(t, "reloaded file keeps its new line endings and missing final newline", f.disk("/vault/a.md"), "Xshort\r\nx")
}

func TestExternalChangeFlagsDirtyDocumentOncePerDiskChange(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "one\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "mine ")
	f.write("/vault/a.md", "theirs, longer\n")
	if got := f.w.CheckExternalChanges(); len(got) != 1 || got[0] != d || !d.ExternallyChanged() {
		t.Fatalf("dirty document not flagged: %v", got)
	}
	wantText(t, "buffer untouched", d.Buffer().Text(), "mine one\n")
	if got := f.w.CheckExternalChanges(); len(got) != 0 {
		t.Fatal("conflict reported twice for the same disk state")
	}
	if len(f.w.AutosaveCandidates()) != 0 {
		t.Error("a conflicted document must not be autosaved")
	}
	f.write("/vault/a.md", "theirs again, even longer\n")
	if got := f.w.CheckExternalChanges(); len(got) != 1 {
		t.Fatal("second disk change not reported")
	}
	f.w.KeepLocal(d)
	if d.ExternallyChanged() || !d.Modified() {
		t.Error("KeepLocal must clear the flag and keep the document modified")
	}
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	wantText(t, "local version wins", f.disk("/vault/a.md"), "mine one\n")
}

func TestKeptLocalVersionStaysModifiedEvenAfterUndo(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "one\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "mine ")
	f.write("/vault/a.md", "theirs, longer\n")
	f.w.CheckExternalChanges()
	f.w.KeepLocal(d)
	d.Buffer().Undo()
	if !d.Modified() {
		t.Error("buffer equals the old disk content, not the current one: it must still count as modified")
	}
}

func TestReloadDiscardsLocalEdits(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "one\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "mine ")
	f.write("/vault/a.md", "theirs, longer\n")
	f.w.CheckExternalChanges()
	if err := f.w.Reload(d); err != nil {
		t.Fatal(err)
	}
	wantText(t, "buffer", d.Buffer().Text(), "theirs, longer\n")
	if d.Modified() || d.ExternallyChanged() {
		t.Error("reloaded document must be clean")
	}
	if got := f.w.CheckExternalChanges(); len(got) != 0 {
		t.Error("reload did not refresh the disk snapshot")
	}
}

func TestTouchedFileIsNotAnExternalChange(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "one\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "mine ")
	before, _ := f.fs.Stat("/vault/a.md")
	for !time.Now().After(before.ModTime()) {
		runtime.Gosched()
	}
	f.write("/vault/a.md", "one\n")
	after, _ := f.fs.Stat("/vault/a.md")
	if after.ModTime().Equal(before.ModTime()) {
		t.Fatal("precondition: rewrite must change the modification time")
	}
	if got := f.w.CheckExternalChanges(); len(got) != 0 || d.ExternallyChanged() {
		t.Fatal("identical content with a new mtime reported as a change")
	}
}

func TestSaveRefreshesDiskSnapshot(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "one\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "a much longer first line ")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	if got := f.w.CheckExternalChanges(); len(got) != 0 || d.ExternallyChanged() {
		t.Fatal("our own save was seen as an external change")
	}
	wantText(t, "buffer", d.Buffer().Text(), "a much longer first line one\n")
	f.write("/vault/a.md", "external\n")
	if got := f.w.CheckExternalChanges(); len(got) != 1 || !d.ExternallyChanged() {
		t.Fatal("later external change not detected")
	}
}

func TestFileDeletedOnDiskKeepsBufferAndCanBeSavedAgain(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "keep me\n"})
	d := f.open("/vault/a.md")
	if err := f.fs.Remove("/vault/a.md"); err != nil {
		t.Fatal(err)
	}
	if got := f.w.CheckExternalChanges(); len(got) != 0 {
		t.Errorf("deletion reported as conflict: %v", got)
	}
	if !d.Modified() || !d.DeletedOnDisk() || d.Buffer().Text() != "keep me\n" {
		t.Fatal("deleted file must leave a modified document with its content")
	}
	if len(f.w.AutosaveCandidates()) != 0 {
		t.Error("autosave must not resurrect a file deleted on disk")
	}
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	wantText(t, "disk", f.disk("/vault/a.md"), "keep me\n")
	if d.Modified() || d.DeletedOnDisk() {
		t.Error("document still marked after saving again")
	}
}

func TestExternalChangeDetectionOnRealFiles(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	file := dir + "/a.md"
	if err := os.WriteFile(file, []byte("one\r\ntwo"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{FS: osfs.New(dir), Root: dir})
	clean, err := w.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(file, future, future); err != nil {
		t.Fatal(err)
	}
	insertAt(t, clean, 0, 0, "X")
	if got := w.CheckExternalChanges(); len(got) != 0 {
		t.Fatal("mtime-only change flagged")
	}
	if err := w.Save(clean); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	wantText(t, "atomic save output", string(data), "Xone\r\ntwo")
	if got := w.CheckExternalChanges(); len(got) != 0 {
		t.Fatal("own save flagged")
	}
	insertAt(t, clean, 0, 0, "Y")
	if err := os.WriteFile(file, []byte("replaced by another program\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := w.CheckExternalChanges(); len(got) != 1 {
		t.Fatal("real external write not flagged")
	}
}

func TestAutosaveCandidatesAreModifiedFileDocuments(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n", "/vault/b.md": "b\n"})
	a := f.open("/vault/a.md")
	f.open("/vault/b.md")
	f.w.New("untitled with content")
	insertAt(t, a, 0, 0, "x")
	if got := f.w.AutosaveCandidates(); len(got) != 1 || got[0] != a {
		t.Errorf("candidates %v", got)
	}
}

func TestAutosavePolicy(t *testing.T) {
	edit := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	delayed := AutosavePolicyFrom(settings.Autosave{Mode: settings.AutosaveAfterDelay, DelayMS: 1500})
	cases := []struct {
		name   string
		policy AutosavePolicy
		last   time.Time
		after  time.Duration
		due    bool
	}{
		{"before the delay", delayed, edit, 1499 * time.Millisecond, false},
		{"exactly at the delay", delayed, edit, 1500 * time.Millisecond, true},
		{"never edited", delayed, time.Time{}, time.Hour, false},
		{"off", AutosavePolicy{Mode: settings.AutosaveOff, Delay: time.Second}, edit, time.Hour, false},
		{"focus mode ignores the delay", AutosavePolicy{Mode: settings.AutosaveFocusChange, Delay: time.Second}, edit, time.Hour, false},
	}
	for _, c := range cases {
		if got := c.policy.DueAfterEdit(c.last, edit.Add(c.after)); got != c.due {
			t.Errorf("%s: due=%v", c.name, got)
		}
	}
	if delayed.OnFocusLoss() || !(AutosavePolicy{Mode: settings.AutosaveFocusChange}).OnFocusLoss() {
		t.Error("only on-focus-change saves on focus loss")
	}
}

func autosaveNow(t *testing.T, f *fixture, d *Document) AutosaveResult {
	t.Helper()
	job, ok := f.w.BeginAutosave(d)
	if !ok {
		t.Fatal("autosave did not start")
	}
	if _, again := f.w.BeginAutosave(d); again {
		t.Fatal("a second autosave started while one was in flight")
	}
	return f.w.RunAutosave(job)
}

func TestAutosaveWritesAndMarksSavedOnlyIfUntouchedSince(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "x")
	r := autosaveNow(t, f, d)
	if !f.w.FinishAutosave(r) || d.Modified() || f.disk("/vault/a.md") != "xa\n" {
		t.Fatalf("modified=%v disk=%q", d.Modified(), f.disk("/vault/a.md"))
	}

	insertAt(t, d, 0, 0, "1")
	job, _ := f.w.BeginAutosave(d)
	r = f.w.RunAutosave(job)
	insertAt(t, d, 0, 0, "2")
	if f.w.FinishAutosave(r) || !d.Modified() {
		t.Fatal("typing during an autosave must leave the document modified")
	}
	if got := f.w.CheckExternalChanges(); len(got) != 0 {
		t.Fatal("our own autosave was taken for an external change")
	}
	r = autosaveNow(t, f, d)
	if !f.w.FinishAutosave(r) || f.disk("/vault/a.md") != "21xa\n" {
		t.Fatalf("disk=%q", f.disk("/vault/a.md"))
	}
}

func TestAutosaveNeverOverwritesAnExternalChange(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "x")
	job, _ := f.w.BeginAutosave(d)
	f.write("/vault/a.md", "theirs\n")
	r := f.w.RunAutosave(job)
	if !r.Conflict() || f.w.FinishAutosave(r) || f.disk("/vault/a.md") != "theirs\n" || !d.Modified() {
		t.Fatalf("conflict=%v disk=%q", r.Conflict(), f.disk("/vault/a.md"))
	}

	f.fs.Remove("/vault/a.md")
	r = autosaveNow(t, f, d)
	if !r.Conflict() {
		t.Fatal("autosave resurrected a file deleted on disk")
	}
	if _, err := f.fs.Stat("/vault/a.md"); err == nil {
		t.Fatal("deleted file was written back")
	}
}

func TestStaleAutosaveResultAfterManualSaveIsIgnored(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "x")
	job, _ := f.w.BeginAutosave(d)
	r := f.w.RunAutosave(job)
	insertAt(t, d, 0, 0, "y")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	f.w.FinishAutosave(r)
	if d.Modified() || f.disk("/vault/a.md") != "yxa\n" || len(f.w.CheckExternalChanges()) != 0 {
		t.Fatalf("modified=%v disk=%q", d.Modified(), f.disk("/vault/a.md"))
	}
}

func TestOwnAutosaveInFlightIsNotMistakenForAnExternalChange(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "x")
	job, _ := f.w.BeginAutosave(d)
	r := f.w.RunAutosave(job)
	insertAt(t, d, 0, 0, "y")
	if got := f.w.CheckExternalChanges(); len(got) != 0 || d.ExternallyChanged() {
		t.Fatal("the poll flagged our own autosave as an external change")
	}
	f.w.FinishAutosave(r)
	if got := f.w.CheckExternalChanges(); len(got) != 0 || !d.Modified() {
		t.Fatalf("after the autosave lands: flagged=%d modified=%v", len(got), d.Modified())
	}
}

type fullDisk struct{ *memfs.FS }

func (f fullDisk) WriteFile(p string, data []byte) error {
	return &fs.PathError{Op: "write", Path: p, Err: syscall.ENOSPC}
}

func TestAutosaveOnAFullDiskKeepsTheDocumentModifiedAndTheFileIntact(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "x")
	f.w.fs = fullDisk{f.fs}
	r := autosaveNow(t, f, d)
	if !errors.Is(r.Err(), syscall.ENOSPC) || f.w.FinishAutosave(r) || !d.Modified() {
		t.Fatalf("err=%v modified=%v", r.Err(), d.Modified())
	}
	if f.disk("/vault/a.md") != "a\n" {
		t.Fatalf("disk=%q", f.disk("/vault/a.md"))
	}
	if _, ok := f.w.BeginAutosave(d); !ok {
		t.Fatal("a failed autosave must not block the next attempt")
	}
}

func TestKeepingMyVersionAfterAConflictHoldsAutosaveUntilAnExplicitSave(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "x")
	f.write("/vault/a.md", "theirs\n")
	if len(f.w.CheckExternalChanges()) != 1 {
		t.Fatal("conflict not flagged")
	}
	f.w.KeepLocal(d)
	if len(f.w.AutosaveCandidates()) != 0 {
		t.Fatal("autosave would overwrite their change without an explicit save")
	}
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	insertAt(t, d, 0, 0, "y")
	if got := f.w.AutosaveCandidates(); len(got) != 1 {
		t.Fatal("an explicit save resumes autosave")
	}
}

func TestSaveEventsSayWhetherTheUserAskedForTheSave(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	saved := func() []bool {
		var out []bool
		for _, e := range f.events {
			if e.Kind == DocSaved {
				out = append(out, e.Autosaved)
			}
		}
		f.events = nil
		return out
	}
	insertAt(t, d, 0, 0, "x")
	f.w.FinishAutosave(autosaveNow(t, f, d))
	insertAt(t, d, 0, 0, "y")
	if err := f.w.SaveAutomatically(d); err != nil {
		t.Fatal(err)
	}
	insertAt(t, d, 0, 0, "z")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	if got := saved(); !slices.Equal(got, []bool{true, true, false}) {
		t.Fatalf("autosaved flags = %v", got)
	}
}

func TestSaveRefusesToOverwriteAChangeMadeByAnotherProgram(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "mine ")
	if err := f.fs.WriteFile("/vault/a.md", []byte("theirs\n")); err != nil {
		t.Fatal(err)
	}
	if err := f.w.Save(d); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("save over an outside change: %v", err)
	}
	if f.disk("/vault/a.md") != "theirs\n" || !d.ExternallyChanged() {
		t.Fatalf("disk %q flagged %v", f.disk("/vault/a.md"), d.ExternallyChanged())
	}
	f.w.KeepLocal(d)
	if err := f.w.Save(d); err != nil || f.disk("/vault/a.md") != "mine a\n" {
		t.Fatalf("explicit save after keeping mine: %v %q", err, f.disk("/vault/a.md"))
	}
}
