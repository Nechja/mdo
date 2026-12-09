package app

import "testing"

func TestAutosaveResumesOnceEveryMergeConflictIsResolved(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "mine ")
	f.write("/vault/a.md", "theirs a\n")
	if len(f.w.CheckExternalChanges()) != 1 {
		t.Fatal("conflict not flagged")
	}
	r, err := f.w.MergeWithDisk(d)
	if err != nil || r.Conflicts == 0 {
		t.Fatalf("merge = %+v, %v", r, err)
	}
	if len(f.w.AutosaveCandidates()) != 0 {
		t.Fatal("autosave must wait while conflicts are open")
	}
	f.w.ConflictsResolved(d)
	if len(f.w.AutosaveCandidates()) != 1 {
		t.Fatal("autosave should resume once the last conflict is resolved")
	}
}

func TestResolvingConflictsDoesNotLiftAHoldFromALaterOutsideChange(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "mine ")
	f.write("/vault/a.md", "theirs a\n")
	f.w.CheckExternalChanges()
	if _, err := f.w.MergeWithDisk(d); err != nil {
		t.Fatal(err)
	}
	f.write("/vault/a.md", "again\n")
	f.w.CheckExternalChanges()
	f.w.KeepLocal(d)
	f.w.ConflictsResolved(d)
	if len(f.w.AutosaveCandidates()) != 0 {
		t.Fatal("a newer outside change still needs an explicit save")
	}
}
