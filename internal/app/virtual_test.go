package app

import (
	"errors"
	"testing"
)

func TestVirtualDocumentsHaveNoFileToSaveReloadOrRename(t *testing.T) {
	f := newFixture(t, nil)
	d := f.w.OpenVirtual("rev:1", "Notes.md @ r1", "# One\nbody", "Notes.md")
	if err := f.w.Save(d); !errors.Is(err, ErrVirtual) {
		t.Fatalf("Save: %v", err)
	}
	if err := f.w.SaveAs(d, "/vault/Notes.md"); !errors.Is(err, ErrVirtual) {
		t.Fatalf("SaveAs: %v", err)
	}
	if err := f.w.Reload(d); !errors.Is(err, ErrVirtual) {
		t.Fatalf("Reload: %v", err)
	}
	if err := f.w.SaveCopy(d, "kept/One.md"); err != nil {
		t.Fatal(err)
	}
	wantText(t, "copy", f.disk("/vault/kept/One.md"), "# One\nbody\n")
	if d.Path() != "" || d.Virtual() != "rev:1" || d.Name() != "Notes.md @ r1" || !d.Buffer().ReadOnly() {
		t.Fatalf("saving a copy changed the view: path %q key %q name %q", d.Path(), d.Virtual(), d.Name())
	}
	if f.w.OpenVirtual("rev:1", "Notes.md @ r2", "# Two", "Notes.md") != d || d.Buffer().Text() != "# Two" {
		t.Fatal("reopening a key should reuse and refresh the view")
	}
}
