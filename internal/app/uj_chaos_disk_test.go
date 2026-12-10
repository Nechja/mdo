package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/core/settings"
)

func diskWorkspace(t *testing.T, history bool, files map[string]string) (*Workspace, string) {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prefs := settings.Default()
	prefs.History.Enabled = history
	w := NewWorkspace(Options{FS: osfs.New(root), Root: root, Settings: func() settings.Settings { return prefs }, StateDir: t.TempDir()})
	if err := w.ScanVault(context.Background()); err != nil {
		t.Fatal(err)
	}
	return w, root
}

func readDisk(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func sneakyRewrite(t *testing.T, p, content string, replace bool) {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if replace {
		tmp := p + ".swap"
		if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, p); err != nil {
			t.Fatal(err)
		}
	} else {
		file, err := os.OpenFile(p, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.WriteAt([]byte(content), 0); err != nil {
			t.Fatal(err)
		}
		file.Close()
	}
	if err := os.Chtimes(p, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(p)
	if after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		t.Fatalf("the outside write changed size or mtime: %v %v", after.Size(), after.ModTime())
	}
}

func TestUJSameSizeSameMtimeOutsideWriteIsNeverWrittenOver(t *testing.T) {
	for name, replace := range map[string]bool{"in place": false, "renamed into place": true} {
		w, root := diskWorkspace(t, false, map[string]string{"s.md": "# S\n\nAAAA-ORIGINAL\n"})
		p := filepath.Join(root, "s.md")
		d, err := w.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		insertAt(t, d, 3, 0, "MINE\n")
		sneakyRewrite(t, p, "# S\n\nBBBB-EXTERNAL\n", replace)
		if err := w.Save(d); !errors.Is(err, ErrChangedOnDisk) {
			t.Fatalf("%s: save over a same-size same-mtime outside write = %v", name, err)
		}
		wantText(t, name+" disk", readDisk(t, p), "# S\n\nBBBB-EXTERNAL\n")
		job, ok := w.BeginAutosave(d)
		if ok {
			if r := w.RunAutosave(job); !r.Conflict() {
				t.Fatalf("%s: autosave wrote over the outside write", name)
			}
		}
		wantText(t, name+" disk after autosave", readDisk(t, p), "# S\n\nBBBB-EXTERNAL\n")
	}
}

func TestUJSameSizeSameMtimeOutsideWriteReloadsACleanNote(t *testing.T) {
	w, root := diskWorkspace(t, true, map[string]string{"s.md": "# S\n\nAAAA-ORIGINAL\n"})
	p := filepath.Join(root, "s.md")
	d, err := w.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	w.CheckExternalChanges()
	sneakyRewrite(t, p, "# S\n\nBBBB-EXTERNAL\n", false)
	w.CheckExternalChanges()
	wantText(t, "buffer", d.Buffer().Text(), "# S\n\nBBBB-EXTERNAL\n")
}

func TestUJSymlinkSwappedUnderAnOpenNoteAsksInsteadOfMerging(t *testing.T) {
	w, root := diskWorkspace(t, true, map[string]string{"a.md": "CONTENT-OF-A\n", "b.md": "CONTENT-OF-B\n"})
	link := filepath.Join(root, "link.md")
	if err := os.Symlink("a.md", link); err != nil {
		t.Skip("symlinks unsupported here")
	}
	d, err := w.Open(link)
	if err != nil {
		t.Fatal(err)
	}
	insertAt(t, d, 1, 0, "MINE\n")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("b.md", link); err != nil {
		t.Fatal(err)
	}
	if conflicts := w.CheckExternalChanges(); len(conflicts) != 1 {
		t.Fatalf("a link pointed at another file without asking: %d", len(conflicts))
	}
	target, moved := d.Retargeted()
	if !moved || filepath.Base(target) != "b.md" {
		t.Fatalf("retargeted = %q %v", target, moved)
	}
	if _, err := w.MergeWithDisk(d); !errors.Is(err, ErrRetargeted) {
		t.Fatalf("merge into another file = %v", err)
	}
	if err := w.Save(d); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("save into another file = %v", err)
	}
	wantText(t, "a.md", readDisk(t, filepath.Join(root, "a.md")), "CONTENT-OF-A\n")
	wantText(t, "b.md", readDisk(t, filepath.Join(root, "b.md")), "CONTENT-OF-B\n")
	wantText(t, "buffer", d.Buffer().Text(), "CONTENT-OF-A\nMINE\n")
}

func TestUJSymlinkSwappedUnderACleanNoteAsksToo(t *testing.T) {
	w, root := diskWorkspace(t, true, map[string]string{"a.md": "SAME\n", "b.md": "OTHER\n"})
	link := filepath.Join(root, "link.md")
	if err := os.Symlink("a.md", link); err != nil {
		t.Skip("symlinks unsupported here")
	}
	d, err := w.Open(link)
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(link)
	os.Symlink("b.md", link)
	if len(w.CheckExternalChanges()) != 1 {
		t.Fatal("a clean note quietly became another file")
	}
	if err := w.Reload(d); err != nil {
		t.Fatal(err)
	}
	if _, moved := d.Retargeted(); moved {
		t.Fatal("still flagged after reloading the new target")
	}
	wantText(t, "buffer", d.Buffer().Text(), "OTHER\n")
}
