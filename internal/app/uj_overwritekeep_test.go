package app

import (
	"errors"
	"testing"

	"mdoffice/internal/adapters/history"
	corehistory "mdoffice/internal/core/history"
)

func keptCopy(f *fixture, p, want string) bool {
	for _, v := range f.w.Versions(p) {
		if data, err := f.w.ReadVersion(p, v); err == nil && string(data) == want {
			return true
		}
	}
	return false
}

func TestUJSaveAsFromAnUntitledTabKeepsTheReplacedFile(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/plan.md": "their plan\n"})
	d := f.w.New("my plan\n")
	if err := f.w.SaveAs(d, "/vault/plan.md"); err != nil {
		t.Fatal(err)
	}
	wantText(t, "disk", f.disk("/vault/plan.md"), "my plan\n")
	if !keptCopy(f, "/vault/plan.md", "their plan\n") {
		t.Fatalf("replaced text not kept: %s", reasons(f.w.Versions("/vault/plan.md")))
	}
}

func TestUJSaveCopyOntoAnExistingFileKeepsIt(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "mine\n", "/vault/b.md": "theirs\n"})
	d := f.open("/vault/a.md")
	if err := f.w.SaveCopy(d, "/vault/b.md"); err != nil {
		t.Fatal(err)
	}
	wantText(t, "disk", f.disk("/vault/b.md"), "mine\n")
	if !keptCopy(f, "/vault/b.md", "theirs\n") {
		t.Fatalf("replaced text not kept: %s", reasons(f.w.Versions("/vault/b.md")))
	}
}

type brokenHistory struct {
	*history.Store
	panics bool
}

func (b brokenHistory) Write(string, string, []byte) error {
	if b.panics {
		panic("disk on fire")
	}
	return errors.New("no space left")
}

func TestUJOverwriteIsBlockedWhenTheOldFileCannotBeKept(t *testing.T) {
	for _, panics := range []bool{false, true} {
		f := newFixture(t, map[string]string{"/vault/a.md": "first\n", "/vault/b.md": "other\n"})
		f.w = NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: brokenHistory{history.New(f.fs, "/state"), panics}})
		d := f.open("/vault/a.md")
		insertAt(t, d, 0, 0, "edited ")
		if err := f.w.Save(d); !errors.Is(err, ErrNotKept) {
			t.Fatalf("save = %v", err)
		}
		wantText(t, "disk", f.disk("/vault/a.md"), "first\n")
		if err := f.w.SaveCopy(d, "/vault/b.md"); !errors.Is(err, ErrNotKept) {
			t.Fatalf("save copy = %v", err)
		}
		wantText(t, "copy target", f.disk("/vault/b.md"), "other\n")
		f.w.OverwriteUnkept(d)
		if err := f.w.Save(d); err != nil {
			t.Fatal(err)
		}
		wantText(t, "disk after asking", f.disk("/vault/a.md"), "edited first\n")
		insertAt(t, d, 0, 0, "again ")
		if err := f.w.Save(d); !errors.Is(err, ErrNotKept) {
			t.Fatalf("permission outlived one save: %v", err)
		}
	}
}

func TestUJEverydaySavesKeepTheirUsualVersions(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "river\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "wide ")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	for _, v := range f.w.Versions("/vault/a.md") {
		if v.Reason == corehistory.Theirs {
			t.Fatalf("own save kept as theirs: %s", reasons(f.w.Versions("/vault/a.md")))
		}
	}
	if !keptCopy(f, "/vault/a.md", "river\n") || !keptCopy(f, "/vault/a.md", "wide river\n") {
		t.Fatalf("versions: %s", reasons(f.w.Versions("/vault/a.md")))
	}
}

func TestUJAutosaveKeepsTheVersionBeforeYourEdits(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "river\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "wide ")
	job, ok := f.w.BeginAutosave(d)
	if !ok {
		t.Fatal("autosave not started")
	}
	f.w.FinishAutosave(f.w.RunAutosave(job))
	wantText(t, "disk", f.disk("/vault/a.md"), "wide river\n")
	if !keptCopy(f, "/vault/a.md", "river\n") {
		t.Fatalf("the text before your edits was not kept: %s", reasons(f.w.Versions("/vault/a.md")))
	}
}

func TestUJAutosaveWaitsWhenTheOldFileCannotBeKept(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "first\n"})
	f.w = NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: brokenHistory{history.New(f.fs, "/state"), false}})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "edited ")
	if _, ok := f.w.BeginAutosave(d); ok {
		t.Fatal("autosave overwrote a file it could not keep")
	}
	wantText(t, "disk", f.disk("/vault/a.md"), "first\n")
}
