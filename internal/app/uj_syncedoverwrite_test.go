package app

import (
	"errors"
	"testing"

	corehistory "mdoffice/internal/core/history"
)

const chapter = "# One\n\nShe left at dawn.\n\nThe road was long.\n"

func TestOlderCopySyncedOverASavedFileIsMergedNotReloaded(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/c.md": chapter})
	d := f.open("/vault/c.md")
	insertAt(t, d, 2, 17, " Rain followed her.")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	f.write("/vault/c.md", "# One\n\nShe left at dawn.\n\nThe road was long and dry.\n")
	if got := f.w.CheckExternalChanges(); len(got) != 0 {
		t.Fatalf("clean merge flagged a conflict")
	}
	want := "# One\n\nShe left at dawn. Rain followed her.\n\nThe road was long and dry.\n"
	wantText(t, "buffer", d.Buffer().Text(), want)
	wantText(t, "disk", f.disk("/vault/c.md"), want)
	if d.Modified() {
		t.Fatal("merged text was not written")
	}
	if _, ok := d.TakeMergedOutside(); !ok {
		t.Fatal("merge not reported")
	}
}

func TestOlderCopyThatClashesWithSavedTextIsAConflict(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/c.md": chapter})
	d := f.open("/vault/c.md")
	insertAt(t, d, 4, 12, " very")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	f.write("/vault/c.md", "# One\n\nShe left at dawn.\n\nThe road was short.\n")
	if got := f.w.CheckExternalChanges(); len(got) != 1 {
		t.Fatal("clash was reloaded silently")
	}
	wantText(t, "buffer", d.Buffer().Text(), "# One\n\nShe left at dawn.\n\nThe road was very long.\n")
	r, err := f.w.MergeWithDisk(d)
	if err != nil || r.Conflicts != 1 {
		t.Fatalf("merge = %+v, %v", r, err)
	}
}

func TestNewerOutsideEditOnTopOfSavedTextStillReloads(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/c.md": chapter})
	d := f.open("/vault/c.md")
	insertAt(t, d, 2, 17, " Rain followed her.")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	next := "# One\n\nShe left at dawn. Rain followed her.\n\nThe road was long and dry.\n"
	f.write("/vault/c.md", next)
	if got := f.w.CheckExternalChanges(); len(got) != 0 {
		t.Fatal("fast-forward flagged")
	}
	wantText(t, "buffer", d.Buffer().Text(), next)
	if _, ok := d.TakeMergedOutside(); ok {
		t.Fatal("fast-forward reported as a merge")
	}
}

func TestASaveWhileAnOutsideChangeIsHeldNeverWritesBlind(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/s.md": "a\nb\n"})
	d := f.open("/vault/s.md")
	f.write("/vault/s.md", "a\nTHEIRS\n")
	if got := f.w.CheckExternalChangesHolding(func(*Document) bool { return true }); len(got) != 1 {
		t.Fatal("held change not flagged")
	}
	insertAt(t, d, 0, 1, " mine")
	if err := f.w.Save(d); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("save = %v, disk %q", err, f.disk("/vault/s.md"))
	}
	wantText(t, "disk", f.disk("/vault/s.md"), "a\nTHEIRS\n")
	f.w.KeepLocal(d)
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	var kept bool
	for _, v := range f.w.Versions("/vault/s.md") {
		if data, _ := f.w.ReadVersion("/vault/s.md", v); v.Reason == corehistory.Theirs && string(data) == "a\nTHEIRS\n" {
			kept = true
		}
	}
	if !kept {
		t.Fatalf("their version was not kept: %s", reasons(f.w.Versions("/vault/s.md")))
	}
}
