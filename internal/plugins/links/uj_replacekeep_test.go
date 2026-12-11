package links

import (
	"errors"
	"path"
	"testing"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

type keepHost struct {
	plugin.Host
	fs       ports.FS
	vault    *vault.Vault
	docs     []plugin.Document
	keepFail map[string]bool
	kept     map[string][]byte
}

func (h *keepHost) Documents() []plugin.Document    { return h.docs }
func (h *keepHost) Vault() *vault.Vault             { return h.vault }
func (h *keepHost) FS() ports.FS                    { return h.fs }
func (h *keepHost) RelPath(p string) string         { return p[1:] }
func (h *keepHost) Settings() settings.Settings     { return settings.Default() }
func (h *keepHost) Toast(plugin.ToastLevel, string) {}
func (h *keepHost) Go(work func() any, done func(any)) {
	done(work())
}

func (h *keepHost) KeepVersion(p string, data []byte, _ history.Reason) error {
	if h.keepFail[p] {
		return errors.New("history folder is read-only")
	}
	h.kept[p] = append([]byte(nil), data...)
	return nil
}

type keepDoc struct {
	path string
	buf  *buffer.Buffer
}

func (d *keepDoc) ID() int                         { return 1 }
func (d *keepDoc) Path() string                    { return d.path }
func (d *keepDoc) Name() string                    { return d.path[1:] }
func (d *keepDoc) Untitled() bool                  { return false }
func (d *keepDoc) Modified() bool                  { return d.buf.Modified() }
func (d *keepDoc) Buffer() *buffer.Buffer          { return d.buf }
func (d *keepDoc) Markdown() *markdown.Cache       { return nil }
func (d *keepDoc) Apply(edits []buffer.Edit) error { return d.buf.ApplyEdits(edits) }
func (d *keepDoc) ReplaceLines(int, int, []string) error {
	return errors.New("not used")
}

type racingFS struct {
	*memfs.FS
	before func()
}

func (f racingFS) WriteFileIf(p string, data []byte, unchanged func([]byte) bool) error {
	f.before()
	return f.FS.WriteFileIf(p, data, unchanged)
}

func replaceScene(t *testing.T, fsys ports.FS, notes map[string]string) (*Plugin, *keepHost) {
	t.Helper()
	for name, text := range notes {
		if err := fsys.MkdirAll(path.Dir(name)); err != nil {
			t.Fatal(err)
		}
		if err := fsys.WriteFile(name, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	h := &keepHost{fs: fsys, vault: vault.New(fsys, "/"), keepFail: map[string]bool{}, kept: map[string][]byte{}}
	p := &Plugin{h: h, sync: &vaultSync{dirty: map[int]plugin.Document{}, unsaved: map[int]string{}}}
	return p, h
}

func runReplace(p *Plugin, files []string, find, with string) rewriteReport {
	var got rewriteReport
	p.rewriteNotes(files, replaceLiteral(find, with, true), history.BeforeReplacing(find, with), func(r rewriteReport) { got = r })
	return got
}

func read(t *testing.T, fsys ports.FS, name string) string {
	t.Helper()
	data, err := fsys.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestUJReplaceLeavesAClosedNoteAloneWhenItsVersionCannotBeKept(t *testing.T) {
	for _, c := range []struct{ broken, fine, find, with string }{
		{"/journal/Ondřej.md", "/inbox.md", "Kvasnice", "Droždí"},
		{"/projects/q3 plan.md", "/a.md", "Acme", "Zenith Labs"},
	} {
		fsys := memfs.New()
		p, h := replaceScene(t, fsys, map[string]string{
			c.broken: "Notes on " + c.find + ".\nSecond line keeps " + c.find + ".\n",
			c.fine:   c.find + " shipped.\n",
		})
		h.keepFail[c.broken] = true
		before := read(t, fsys, c.broken)
		r := runReplace(p, []string{c.broken, c.fine}, c.find, c.with)
		if got := read(t, fsys, c.broken); got != before {
			t.Fatalf("a note whose version could not be kept was rewritten: %q", got)
		}
		if got := read(t, fsys, c.fine); got != c.with+" shipped.\n" {
			t.Fatalf("the other note was not replaced: %q", got)
		}
		if string(h.kept[c.fine]) != c.find+" shipped.\n" {
			t.Fatalf("the replaced note was not kept first: %q", h.kept[c.fine])
		}
		if len(r.unkept) != 1 || r.unkept[0] != c.broken[1:] || r.notes != 1 || r.level() != plugin.ToastWarn {
			t.Fatalf("report = %+v", r)
		}
		if len(r.undo) != 1 || r.undo[0].file != c.fine {
			t.Fatalf("undo covers notes that were not changed: %+v", r.undo)
		}
	}
}

func TestUJReplaceDoesNotWriteOverAnOutsideChangeToAClosedNote(t *testing.T) {
	mem := memfs.New()
	outside := "Acme, rewritten by another program meanwhile.\n"
	fsys := racingFS{FS: mem, before: func() { mem.WriteFile("/n.md", []byte(outside)) }}
	p, h := replaceScene(t, fsys, map[string]string{"/n.md": "Acme here.\n"})
	r := runReplace(p, []string{"/n.md"}, "Acme", "Zenith")
	if got := read(t, fsys, "/n.md"); got != outside {
		t.Fatalf("the outside change was overwritten: %q", got)
	}
	if string(h.kept["/n.md"]) != "Acme here.\n" || len(r.failed) != 1 || len(r.undo) != 0 {
		t.Fatalf("report = %+v kept = %q", r, h.kept["/n.md"])
	}
}

func TestUJReplaceInAnOpenNoteRefusesOnlyWhenUnsavedTextWouldHaveNoCopy(t *testing.T) {
	for _, c := range []struct {
		name     string
		unsaved  bool
		replaced bool
	}{
		{"saved note", false, true},
		{"unsaved edits", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			fsys := memfs.New()
			p, h := replaceScene(t, fsys, map[string]string{"/Draft.md": "Acme draft.\n"})
			d := &keepDoc{path: "/Draft.md", buf: buffer.NewFromBytes([]byte("Acme draft.\n"), buffer.Options{})}
			if c.unsaved {
				if err := d.buf.ApplyEdits([]buffer.Edit{{Range: buffer.Range{Start: buffer.Pos{Line: 1}, End: buffer.Pos{Line: 1}}, Text: "Unsaved Acme idea."}}); err != nil {
					t.Fatal(err)
				}
			}
			before := string(d.buf.Bytes())
			h.docs = []plugin.Document{d}
			h.keepFail["/Draft.md"] = true
			r := runReplace(p, []string{"/Draft.md"}, "Acme", "Zenith")
			after := string(d.buf.Bytes())
			if c.replaced {
				if after == before || len(r.notSaved) != 1 || len(r.unkept) != 0 {
					t.Fatalf("a saved note was not replaced: %q %+v", after, r)
				}
				if read(t, fsys, "/Draft.md") != before {
					t.Fatal("the copy on disk changed")
				}
				return
			}
			if after != before || len(r.unkept) != 1 || r.notes != 0 {
				t.Fatalf("unsaved text was replaced with no copy kept: %q %+v", after, r)
			}
		})
	}
}

type failingWriteFS struct {
	*memfs.FS
	fail string
}

func (f failingWriteFS) WriteFileIf(p string, data []byte, unchanged func([]byte) bool) error {
	if p == f.fail {
		return errors.New("disk full")
	}
	return f.FS.WriteFileIf(p, data, unchanged)
}

func TestUJReplaceFailingMidwayKeepsEveryNoteWholeAndUndoable(t *testing.T) {
	mem := memfs.New()
	fsys := failingWriteFS{FS: mem, fail: "/b/Ünterwegs.md"}
	notes := map[string]string{"/a.md": "Acme one.\n", "/b/Ünterwegs.md": "Acme two.\n", "/c.md": "Acme three.\n"}
	p, h := replaceScene(t, fsys, notes)
	r := runReplace(p, []string{"/a.md", "/b/Ünterwegs.md", "/c.md"}, "Acme", "Zenith")
	if got := read(t, fsys, "/b/Ünterwegs.md"); got != notes["/b/Ünterwegs.md"] {
		t.Fatalf("the note that failed holds %q", got)
	}
	for _, name := range []string{"/a.md", "/c.md"} {
		if got := read(t, fsys, name); got != "Zenith"+notes[name][4:] || string(h.kept[name]) != notes[name] {
			t.Fatalf("%s = %q, kept %q", name, got, h.kept[name])
		}
	}
	if len(r.failed) != 1 || len(r.undo) != 2 || r.notes != 2 {
		t.Fatalf("report = %+v", r)
	}
	p.undoRewrite(r.undo)
	for name, text := range notes {
		if got := read(t, fsys, name); got != text {
			t.Fatalf("after undo %s = %q", name, got)
		}
	}
}
