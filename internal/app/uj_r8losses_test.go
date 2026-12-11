package app

import (
	"context"

	"errors"
	adhistory "mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/core/settings"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func linkedHistoryWorkspace(t *testing.T, files map[string]string) (*Workspace, string) {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		os.WriteFile(filepath.Join(root, name), []byte(content), 0o644)
	}
	prefs := settings.Default()
	fsys := osfs.New(root)
	state := t.TempDir()
	w := NewWorkspace(Options{FS: fsys, Root: root, Settings: func() settings.Settings { return prefs }, StateDir: state, History: adhistory.New(fsys, state)})
	w.ScanVault(context.Background())
	return w, root
}

func keptSomewhere(w *Workspace, p, text string) bool {
	if data, err := os.ReadFile(p); err == nil && strings.Contains(string(data), text) {
		return true
	}
	for _, v := range w.Versions(p) {
		if data, err := w.ReadVersion(p, v); err == nil && strings.Contains(string(data), text) {
			return true
		}
	}
	return false
}

func TestUJSavingThroughALinkAndItsTargetNeverWritesOverEitherTab(t *testing.T) {
	w, root := linkedHistoryWorkspace(t, map[string]string{"a.md": "ORIGINAL-A\n"})
	link := filepath.Join(root, "link.md")
	if err := os.Symlink("a.md", link); err != nil {
		t.Skip("symlinks unsupported here")
	}
	d, err := w.Open(link)
	if err != nil {
		t.Fatal(err)
	}
	insertAt(t, d, 1, 0, "MINE\n")
	if err := w.Save(d); err != nil {
		t.Fatal(err)
	}
	li, _ := os.Lstat(link)
	if li.Mode()&os.ModeSymlink == 0 {
		t.Fatal("link replaced by a file")
	}
	wantText(t, "a", readDisk(t, filepath.Join(root, "a.md")), "ORIGINAL-A\nMINE\n")

	a, err := w.Open(filepath.Join(root, "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	insertAt(t, a, 0, 0, "VIA-A\n")
	insertAt(t, d, 0, 0, "VIA-LINK\n")
	if err := w.Save(a); err != nil {
		t.Fatal(err)
	}
	err = w.Save(d)
	if !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("second tab on the same file saved blind: %v", err)
	}
	for _, s := range []string{"VIA-A", "VIA-LINK", "ORIGINAL-A", "MINE"} {
		if !keptSomewhere(w, filepath.Join(root, "a.md"), s) && !keptSomewhere(w, link, s) && !strings.Contains(d.Buffer().Text(), s) {
			t.Errorf("lost %s", s)
		}
	}
}

func TestUJSavingThroughALinkAsksWhenTheTargetChangedOutside(t *testing.T) {
	w, root := linkedHistoryWorkspace(t, map[string]string{"a.md": "ORIGINAL-A\n"})
	link := filepath.Join(root, "link.md")
	if err := os.Symlink("a.md", link); err != nil {
		t.Skip("symlinks unsupported here")
	}
	d, _ := w.Open(link)
	insertAt(t, d, 1, 0, "MINE\n")
	sneakyRewrite(t, filepath.Join(root, "a.md"), "EXTERNAL-A\n", true)
	err := w.Save(d)
	if !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("save = %v disk=%q", err, readDisk(t, filepath.Join(root, "a.md")))
	}
}

func TestUJKeepingMineOverASameSizeSameMtimeWriteKeepsTheirsInHistory(t *testing.T) {
	for _, replace := range []bool{false, true} {
		w, root := linkedHistoryWorkspace(t, map[string]string{"s.md": "# S\n\nAAAA-ORIGINAL\n"})
		p := filepath.Join(root, "s.md")
		d, _ := w.Open(p)
		w.CheckExternalChanges()
		insertAt(t, d, 3, 0, "MINE\n")
		sneakyRewrite(t, p, "# S\n\nBBBB-EXTERNAL\n", replace)
		w.CheckExternalChanges()
		err := w.Save(d)
		if !errors.Is(err, ErrChangedOnDisk) {
			t.Fatalf("save = %v", err)
		}
		w.KeepLocal(d)
		if err := w.Save(d); err != nil {
			t.Fatalf("keep local save: %v", err)
		}
		if !keptSomewhere(w, p, "BBBB-EXTERNAL") {
			t.Fatal("external lost")
		}
		w2, root2 := linkedHistoryWorkspace(t, map[string]string{"s.md": "# S\n\nAAAA-ORIGINAL\n"})
		p2 := filepath.Join(root2, "s.md")
		d2, _ := w2.Open(p2)
		insertAt(t, d2, 3, 0, "MINE\n")
		sneakyRewrite(t, p2, "# S\n\nBBBB-EXTERNAL\n", replace)
		w2.CheckExternalChanges()
		if err := w2.Save(d2); !errors.Is(err, ErrChangedOnDisk) {
			t.Fatalf("save = %v", err)
		}
		if err := w2.Reload(d2); err != nil {
			t.Fatal(err)
		}
		if !keptSomewhere(w2, p2, "MINE") {
			t.Fatal("mine lost on reload")
		}
	}
}

func TestUJReloadAfterQuickSavesKeepsEverySavedAndUnsavedText(t *testing.T) {
	w, root := linkedHistoryWorkspace(t, map[string]string{"r.md": "BASE\n"})
	p := filepath.Join(root, "r.md")
	d, _ := w.Open(p)
	insertAt(t, d, 1, 0, "FIRST-SAVE\n")
	if err := w.Save(d); err != nil {
		t.Fatal(err)
	}
	insertAt(t, d, 2, 0, "SECOND-SAVE\n")
	if err := w.Save(d); err != nil {
		t.Fatal(err)
	}
	replaceAllText(t, d, "TRIMMED\n")
	if err := w.Save(d); err != nil {
		t.Fatal(err)
	}
	insertAt(t, d, 1, 0, "UNSAVED\n")
	os.WriteFile(p, []byte("OUTSIDE\n"), 0o644)
	w.CheckExternalChanges()
	if err := w.Reload(d); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"BASE", "FIRST-SAVE", "SECOND-SAVE", "TRIMMED", "UNSAVED", "OUTSIDE"} {
		if !keptSomewhere(w, p, s) {
			t.Errorf("lost %s", s)
		}
	}
	insertAt(t, d, 1, 0, "AFTER\n")
	w.Save(d)
	replaceAllText(t, d, "X\n")
	w.Save(d)
	for _, s := range []string{"UNSAVED", "OUTSIDE", "AFTER"} {
		if !keptSomewhere(w, p, s) {
			t.Errorf("lost later %s", s)
		}
	}
}

func TestUJOutsideWriteOverAFreshSaveKeepsBothTexts(t *testing.T) {
	w, root := linkedHistoryWorkspace(t, map[string]string{"r.md": "BASE\n"})
	p := filepath.Join(root, "r.md")
	d, _ := w.Open(p)
	insertAt(t, d, 1, 0, "SAVED-ONE paragraph with plenty of words in it\n")
	if err := w.Save(d); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p, []byte("OUTSIDE-ONE\n"), 0o644)
	w.CheckExternalChanges()
	for _, s := range []string{"BASE", "SAVED-ONE", "OUTSIDE-ONE"} {
		if !keptSomewhere(w, p, s) && !strings.Contains(d.Buffer().Text(), s) {
			t.Errorf("lost %s", s)
		}
	}
}
