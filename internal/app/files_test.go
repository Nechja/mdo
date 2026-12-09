package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
)

func linkedNotes() map[string]string {
	return map[string]string{
		"/vault/target.md": "# Target\n",
		"/vault/a.md":      "See [[target]] and [[target#Target|alias]].\r\n[md](target.md) and [h](target.md#target)\r\n",
		"/vault/sub/b.md":  "[up](../target.md)\n[[target|T]]\n",
		"/vault/dirty.md":  "intro\n[[target]] ünïcode\n",
		"/vault/other.md":  "nothing to see\n",
	}
}

func backlinkSources(f *fixture, p string) []string {
	var out []string
	for _, b := range f.w.Vault().Backlinks(p) {
		if !slices.Contains(out, b.Source) {
			out = append(out, b.Source)
		}
	}
	slices.Sort(out)
	return out
}

func TestRenameNoteRewritesLinksOnDiskAndInOpenBuffers(t *testing.T) {
	f := newFixture(t, linkedNotes())
	target := f.open("/vault/target.md")
	clean := f.open("/vault/sub/b.md")
	dirty := f.open("/vault/dirty.md")
	insertAt(t, dirty, 0, 0, "new first line\n")

	res, err := f.w.Rename("/vault/target.md", "/vault/renamed.md")
	if err != nil {
		t.Fatal(err)
	}

	wantText(t, "closed note rewritten on disk", f.disk("/vault/a.md"),
		"See [[renamed]] and [[renamed#Target|alias]].\r\n[md](renamed.md) and [h](renamed.md#target)\r\n")

	wantText(t, "clean buffer", clean.Buffer().Text(), "[up](../renamed.md)\n[[renamed|T]]\n")
	wantText(t, "clean buffer saved", f.disk("/vault/sub/b.md"), "[up](../renamed.md)\n[[renamed|T]]\n")
	if clean.Modified() {
		t.Error("clean document left modified")
	}
	clean.Buffer().Undo()
	wantText(t, "link rewrite is one undo step", clean.Buffer().Text(), "[up](../target.md)\n[[target|T]]\n")

	wantText(t, "dirty buffer", dirty.Buffer().Text(), "new first line\nintro\n[[renamed]] ünïcode\n")
	wantText(t, "dirty document not saved", f.disk("/vault/dirty.md"), "intro\n[[target]] ünïcode\n")
	if !dirty.Modified() {
		t.Error("dirty document lost its modified state")
	}

	wantText(t, "untouched note", f.disk("/vault/other.md"), "nothing to see\n")
	if target.Path() != "/vault/renamed.md" || f.count(target, DocRenamed) != 1 || f.w.Find("/vault/target.md") != nil {
		t.Errorf("renamed note not rebound: %q", target.Path())
	}
	if f.fs.ReadFile("/vault/target.md"); f.w.exists("/vault/target.md") || f.disk("/vault/renamed.md") != "# Target\n" {
		t.Error("file not moved")
	}
	wantFiles := []string{"/vault/a.md", "/vault/dirty.md", "/vault/sub/b.md"}
	if !slices.Equal(res.UpdatedFiles, wantFiles) || res.UpdatedLinks != 7 {
		t.Errorf("result %+v", res)
	}
	if got := backlinkSources(f, "/vault/renamed.md"); !slices.Equal(got, wantFiles) {
		t.Errorf("index backlinks %v", got)
	}
	if _, stale := f.w.Vault().Note("/vault/target.md"); stale {
		t.Error("old path still indexed")
	}
}

func TestMovingNoteRewritesItsOwnRelativeLinks(t *testing.T) {
	f := newFixture(t, linkedNotes())
	if _, err := f.w.Rename("/vault/sub/b.md", "/vault/deep/er/b.md"); err != nil {
		t.Fatal(err)
	}
	wantText(t, "moved note", f.disk("/vault/deep/er/b.md"), "[up](../../target.md)\n[[target|T]]\n")
	if got := backlinkSources(f, "/vault/target.md"); !slices.Contains(got, "/vault/deep/er/b.md") {
		t.Errorf("index backlinks %v", got)
	}
}

func TestRenameRefusesToOverwrite(t *testing.T) {
	f := newFixture(t, linkedNotes())
	if _, err := f.w.Rename("/vault/a.md", "/vault/other.md"); !errors.Is(err, ErrExists) {
		t.Fatalf("got %v", err)
	}
	unsaved := f.open("/vault/unsaved.md")
	if _, err := f.w.Rename("/vault/a.md", unsaved.Path()); !errors.Is(err, ErrExists) {
		t.Fatalf("path of an unsaved open document: got %v", err)
	}
	if _, err := f.w.Rename("/vault/sub", "/vault/sub/inner"); err == nil {
		t.Fatal("folder moved into itself")
	}
	wantText(t, "nothing rewritten", f.disk("/vault/a.md"), linkedNotes()["/vault/a.md"])
}

func TestRenameFolderRebindsDocumentsAndFixesLinks(t *testing.T) {
	f := newFixture(t, map[string]string{
		"/vault/target.md":       "# Target\n",
		"/vault/index.md":        "[one](proj/one.md) [[proj/two]] [[one]]\n",
		"/vault/proj/one.md":     "[two](two.md) [[target]] [out](../target.md)\n",
		"/vault/proj/two.md":     "two\n",
		"/vault/proj/deep/3.md":  "[one](../one.md)\n",
		"/vault/proj/assets.txt": "not a note\n",
	})
	one := f.open("/vault/proj/one.md")
	two := f.open("/vault/proj/two.md")
	asset := f.open("/vault/proj/assets.txt")
	insertAt(t, two, 0, 0, "unsaved ")

	res, err := f.w.Rename("/vault/proj", "/vault/archive/work")
	if err != nil {
		t.Fatal(err)
	}

	if one.Path() != "/vault/archive/work/one.md" || two.Path() != "/vault/archive/work/two.md" || asset.Path() != "/vault/archive/work/assets.txt" {
		t.Fatalf("documents not rebound: %q %q %q", one.Path(), two.Path(), asset.Path())
	}
	for _, d := range []*Document{one, two, asset} {
		if f.count(d, DocRenamed) != 1 {
			t.Errorf("%s: DocRenamed emitted %d times", d.Name(), f.count(d, DocRenamed))
		}
	}
	wantText(t, "outside note", f.disk("/vault/index.md"), "[one](archive/work/one.md) [[archive/work/two]] [[one]]\n")
	wantText(t, "moved open note", one.Buffer().Text(), "[two](two.md) [[target]] [out](../../target.md)\n")
	wantText(t, "moved open note saved at new path", f.disk("/vault/archive/work/one.md"), one.Buffer().Text())
	wantText(t, "sibling links inside the folder untouched", f.disk("/vault/archive/work/deep/3.md"), "[one](../one.md)\n")
	wantText(t, "dirty document keeps its edits", two.Buffer().Text(), "unsaved two\n")
	if one.Modified() || !two.Modified() {
		t.Errorf("modified flags: one=%v two=%v", one.Modified(), two.Modified())
	}
	if f.w.exists("/vault/proj") {
		t.Error("old folder still exists")
	}
	if !slices.Equal(res.UpdatedFiles, []string{"/vault/archive/work/one.md", "/vault/index.md"}) || res.UpdatedLinks != 3 {
		t.Errorf("result %+v", res)
	}
	var indexed []string
	for _, n := range f.w.Vault().Notes() {
		indexed = append(indexed, n.Path)
	}
	slices.Sort(indexed)
	want := []string{"/vault/archive/work/deep/3.md", "/vault/archive/work/one.md", "/vault/archive/work/two.md", "/vault/index.md", "/vault/target.md"}
	if !slices.Equal(indexed, want) {
		t.Errorf("index %v", indexed)
	}
	if err := f.w.Save(two); err != nil {
		t.Fatal(err)
	}
	wantText(t, "dirty document saves to the new location", f.disk("/vault/archive/work/two.md"), "unsaved two\n")
}

func TestRenameSkipsLinkLinesTheUserAlreadyChanged(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/target.md": "t\n", "/vault/src.md": "[[target]]\nsame\n"})
	src := f.open("/vault/src.md")
	if err := src.ReplaceLines(0, 0, []string{"link removed by the user"}); err != nil {
		t.Fatal(err)
	}
	res, err := f.w.Rename("/vault/target.md", "/vault/renamed.md")
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, "buffer", src.Buffer().Text(), "link removed by the user\nsame\n")
	if len(res.UpdatedFiles) != 0 || res.UpdatedLinks != 0 {
		t.Errorf("result %+v", res)
	}
}

func TestChangedSpanNeverSplitsARune(t *testing.T) {
	start, end, text := changedSpan("[[é]] tail", "[[è]] tail")
	if got := "[[é]] tail"[:start] + text + "[[é]] tail"[end:]; got != "[[è]] tail" {
		t.Fatalf("span does not reproduce the change: %q", got)
	}
	if text != "è" || "[[é]] tail"[start:end] != "é" {
		t.Errorf("span [%d,%d) replacement %q", start, end, text)
	}
}

func TestDeleteFolderClosesDocumentsAndUnindexesNotes(t *testing.T) {
	f := newFixture(t, map[string]string{
		"/vault/keep.md":         "[[gone]]\n",
		"/vault/dir/gone.md":     "g\n",
		"/vault/dir/sub/deep.md": "d\n",
		"/vault/dir/data.bin":    "x",
	})
	if err := f.w.CreateFolder("/vault/dir/empty/nested"); err != nil {
		t.Fatal(err)
	}
	keep := f.open("/vault/keep.md")
	gone := f.open("/vault/dir/gone.md")
	deep := f.open("/vault/dir/sub/deep.md")
	insertAt(t, deep, 0, 0, "unsaved")

	if err := f.w.Delete("/vault/dir"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.w.Documents(), []*Document{keep}) {
		t.Errorf("open documents: %d", len(f.w.Documents()))
	}
	if f.count(gone, DocClosed) != 1 || f.count(deep, DocClosed) != 1 || f.count(keep, DocClosed) != 0 {
		t.Error("wrong DocClosed events")
	}
	if f.w.exists("/vault/dir") {
		t.Error("folder still exists")
	}
	if f.w.Vault().Len() != 1 || len(backlinkSources(f, "/vault/dir/gone.md")) != 0 {
		t.Errorf("index still has %d notes", f.w.Vault().Len())
	}
	if err := f.w.Delete("/vault"); err == nil {
		t.Error("vault root deleted")
	}
}

func TestDeleteSingleFile(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n", "/vault/ab.md": "ab\n"})
	a, ab := f.open("/vault/a.md"), f.open("/vault/ab.md")
	if err := f.w.Delete("/vault/a.md"); err != nil {
		t.Fatal(err)
	}
	if f.w.Document(a.ID()) != nil || f.w.Document(ab.ID()) != ab || f.w.Vault().Len() != 1 {
		t.Error("exactly the deleted file must be closed and unindexed")
	}
}

func TestCreateFileAndFolderRefuseExistingPaths(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "content\n"})
	if err := f.w.CreateFile("/vault/a.md"); !errors.Is(err, ErrExists) {
		t.Fatalf("got %v", err)
	}
	wantText(t, "existing file untouched", f.disk("/vault/a.md"), "content\n")
	if err := f.w.CreateFile("/vault/new/dir/n.md"); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.w.Vault().Note("/vault/new/dir/n.md"); !ok || f.disk("/vault/new/dir/n.md") != "" {
		t.Error("created note missing from disk or index")
	}
	if err := f.w.CreateFolder("/vault/new"); !errors.Is(err, ErrExists) {
		t.Fatalf("got %v", err)
	}
}

func names(entries []Entry) string {
	var out []string
	for _, e := range entries {
		n := e.Name
		if e.IsDir {
			n += "/"
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

func TestListOrdersFoldersFirstNaturallyAndHidesIgnored(t *testing.T) {
	f := newFixture(t, map[string]string{
		"/vault/note10.md":            "",
		"/vault/note2.md":             "",
		"/vault/Note1.md":             "",
		"/vault/apple.md":             "",
		"/vault/Banana.md":            "",
		"/vault/.hidden.md":           "",
		"/vault/scratch.tmp":          "",
		"/vault/zeta/z.md":            "",
		"/vault/Alpha/deep/deeper.md": "",
		"/vault/Alpha/a.md":           "",
		"/vault/.git/config":          "",
		"/vault/node_modules/m/i.js":  "",
		"/vault/build/out/o.md":       "",
		"/vault/docs/build/kept.md":   "",
	})
	f.prefs.Vault.Ignore = []string{".git/**", "node_modules/**", "*.tmp", "/build"}
	if err := f.w.CreateFolder("/vault/empty"); err != nil {
		t.Fatal(err)
	}
	got, err := f.w.List("/vault")
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, "root", names(got), "Alpha/ docs/ empty/ zeta/ apple.md Banana.md Note1.md note2.md note10.md")
	if got[0].Path != "/vault/Alpha" || got[4].Path != "/vault/apple.md" {
		t.Errorf("paths %q %q", got[0].Path, got[4].Path)
	}
	inner, err := f.w.List("/vault/Alpha")
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, "subfolder", names(inner), "deep/ a.md")
	anchored, _ := f.w.List("/vault/docs")
	wantText(t, "anchored pattern only applies at the root", names(anchored), "build/")
	if _, err := f.w.List("/vault/apple.md"); err == nil {
		t.Error("listing a file must fail")
	}
}

func TestFilesSkipsHiddenAndIgnoredPaths(t *testing.T) {
	f := newFixture(t, map[string]string{
		"/vault/b.md":                "",
		"/vault/a/x.md":              "",
		"/vault/a/.secret":           "",
		"/vault/.obsidian/app.json":  "",
		"/vault/node_modules/m/i.js": "",
		"/vault/a/cache/c.md":        "",
		"/vault/a/keep.txt":          "",
	})
	f.prefs.Vault.Ignore = []string{"node_modules/**", "cache"}
	want := []string{"/vault/a/keep.txt", "/vault/a/x.md", "/vault/b.md"}
	if got := f.w.Files(); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestRelOnlyStripsTheVaultRoot(t *testing.T) {
	f := newFixture(t, nil)
	cases := map[string]string{
		"/vault/notes/a.md": "notes/a.md",
		"/vaultish/a.md":    "/vaultish/a.md",
		"/elsewhere/a.md":   "/elsewhere/a.md",
		"/vault":            "/vault",
	}
	for in, want := range cases {
		if got := f.w.Rel(in); got != want {
			t.Errorf("Rel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDocumentApplyRejectsOverlappingEditsWithoutChangingText(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "abcdef\n"})
	d := f.open("/vault/a.md")
	overlapping := []buffer.Edit{
		{Range: buffer.Range{Start: buffer.Pos{Col: 0}, End: buffer.Pos{Col: 4}}, Text: "x"},
		{Range: buffer.Range{Start: buffer.Pos{Col: 2}, End: buffer.Pos{Col: 5}}, Text: "y"},
	}
	if err := d.Apply(overlapping); err == nil {
		t.Fatal("expected an error")
	}
	if d.Modified() || d.Buffer().Text() != "abcdef\n" {
		t.Error("failed Apply changed the document")
	}
}
