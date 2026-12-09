package vault

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/adapters/memfs"
)

func performRename(t *testing.T, v *Vault, fsys *memfs.FS, oldPath, newPath string) *Vault {
	t.Helper()
	for _, fe := range v.RenameNote(oldPath, newPath) {
		data, err := fsys.ReadFile(fe.Path)
		if err != nil {
			t.Fatalf("edit for unknown file %q", fe.Path)
		}
		if !slices.IsSortedFunc(fe.Edits, func(a, b TextEdit) int {
			if a.Line != b.Line {
				return a.Line - b.Line
			}
			return a.Start - b.Start
		}) {
			t.Errorf("edits for %s not sorted: %+v", fe.Path, fe.Edits)
		}
		fsys.WriteFile(fe.Path, []byte(ApplyEdits(string(data), fe.Edits)))
	}
	if dir := dirOf(newPath); dir != "" {
		fsys.MkdirAll(dir)
	}
	if err := fsys.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	fresh := New(fsys, v.Root())
	if err := fresh.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	return fresh
}

func linkKeys(bl []Backlink) []string {
	var out []string
	for _, b := range bl {
		out = append(out, fmt.Sprintf("%s:%d#%s^%s|%s", b.Source, b.Line, b.Link.Heading, b.Link.BlockID, b.Link.Text))
	}
	slices.Sort(out)
	return out
}

func renameFixture() map[string]string {
	return map[string]string{
		"Old Name.md": "---\naliases: [ON]\n---\n# Old Name\n## Part\nself [[Old Name#Part]] and [rel](notes/a.md) and [abs](/notes/a.md) [[b]]\n",
		"notes/a.md": strings.Join([]string{
			"plain [[Old Name]] and lower [[old name]]",
			"alias [[Old Name|shown text]] heading [[Old Name#Part]] both [[Old Name#Part|x]] block [[Old Name#^id1]]",
			"embed ![[Old Name]] with ext [[Old Name.md]] qualified [[/Old Name]]",
			"via alias [[ON]] stays",
			"md [one](../Old%20Name.md) anchor [two](../Old%20Name.md#part \"Title\") angle [three](<../Old Name.md>)",
			"md abs [four](/Old%20Name.md) no ext [five](../Old%20Name)",
			"`[[Old Name]]` in code and 日本語 [[Old Name]] after multibyte, twice [[Old Name]]",
			"```",
			"[[Old Name]] fenced",
			"```",
			"other [[b]] and [[Missing]] untouched",
		}, "\r\n"),
		"notes/deep/c.md": "[up](../../Old%20Name.md) [[Old Name]]",
		"b.md":            "[here](Old%20Name.md) [dot](./Old%20Name.md)",
		"unrelated.md":    "[[b]] Old Name in plain text",
	}
}

func TestRenameRoundTrip(t *testing.T) {
	moves := []struct{ name, to string }{
		{"new name, same folder", "New Name.md"},
		{"move to folder, same name", "archive/2024/Old Name.md"},
		{"move and rename", "notes/deep/Fresh (v2) 100%.md"},
		{"name that another note already has", "notes/deep/b.md"},
		{"unicode name", "メモ/新しい 名前.md"},
	}
	for _, mv := range moves {
		t.Run(mv.name, func(t *testing.T) {
			files := renameFixture()
			v, fsys := build(t, files)
			before := linkKeys(v.Backlinks("Old Name.md"))
			if len(before) != 21 {
				t.Fatalf("fixture has %d backlinks, expected 21:\n%s", len(before), strings.Join(before, "\n"))
			}
			outBefore := v.Outgoing("Old Name.md")
			otherBefore := linkKeys(v.Backlinks("b.md"))

			after := performRename(t, v, fsys, "Old Name.md", mv.to)

			if got := linkKeys(after.Backlinks(mv.to)); !slices.Equal(got, before) {
				t.Errorf("backlinks changed\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(before, "\n     "))
			}

			outAfter := after.Outgoing(mv.to)
			if len(outAfter) != len(outBefore) {
				t.Fatalf("outgoing link count changed: %d -> %d", len(outBefore), len(outAfter))
			}
			for i := range outBefore {
				want := outBefore[i].Target.Path
				if want == "Old Name.md" {
					want = mv.to
				}
				if got := outAfter[i].Target; got.Path != want || got.Line != outBefore[i].Target.Line {
					t.Errorf("own link %d now leads to %q:%d, want %q:%d", i, got.Path, got.Line, want, outBefore[i].Target.Line)
				}
			}

			otherAfter := linkKeys(after.Backlinks("b.md"))
			for i := range otherAfter {
				otherAfter[i] = strings.Replace(otherAfter[i], mv.to+":", "Old Name.md:", 1)
			}
			slices.Sort(otherAfter)
			if !slices.Equal(otherAfter, otherBefore) {
				t.Errorf("backlinks of an uninvolved note changed: %v -> %v", otherBefore, otherAfter)
			}
			a, _ := fsys.ReadFile("notes/a.md")
			for _, keep := range []string{"`[[Old Name]]` in code", "[[Old Name]] fenced", "via alias [[ON]] stays", "[[Missing]] untouched", "\r\n"} {
				if !strings.Contains(string(a), keep) {
					t.Errorf("%q should have been left alone in:\n%s", keep, a)
				}
			}
			if u, _ := fsys.ReadFile("unrelated.md"); string(u) != files["unrelated.md"] {
				t.Errorf("unrelated note was edited: %q", u)
			}
		})
	}
}

func TestRenameKeepsLinkStyle(t *testing.T) {
	v, fsys := build(t, renameFixture())
	performRename(t, v, fsys, "Old Name.md", "archive/New Name.md")
	a, _ := fsys.ReadFile("notes/a.md")
	lines := strings.Split(string(a), "\r\n")
	want := []string{
		"plain [[New Name]] and lower [[New Name]]",
		"alias [[New Name|shown text]] heading [[New Name#Part]] both [[New Name#Part|x]] block [[New Name#^id1]]",
		"embed ![[New Name]] with ext [[New Name.md]] qualified [[archive/New Name]]",
		"via alias [[ON]] stays",
		"md [one](../archive/New%20Name.md) anchor [two](../archive/New%20Name.md#part \"Title\") angle [three](<../archive/New Name.md>)",
		"md abs [four](/archive/New%20Name.md) no ext [five](../archive/New%20Name)",
		"`[[Old Name]]` in code and 日本語 [[New Name]] after multibyte, twice [[New Name]]",
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d\n got %s\nwant %s", i, lines[i], w)
		}
	}
	b, _ := fsys.ReadFile("b.md")
	if string(b) != "[here](archive/New%20Name.md) [dot](./archive/New%20Name.md)" {
		t.Errorf("b.md: %s", b)
	}
	self, _ := fsys.ReadFile("archive/New Name.md")
	if !strings.Contains(string(self), "self [[New Name#Part]] and [rel](../notes/a.md) and [abs](/notes/a.md) [[b]]") {
		t.Errorf("renamed note's own links: %s", self)
	}
}

func TestRenameToAmbiguousNameQualifiesWikilinks(t *testing.T) {
	v, fsys := build(t, map[string]string{
		"Draft.md":     "",
		"old/Final.md": "",
		"a.md":         "[[Draft]] and [[Final]]",
	})
	after := performRename(t, v, fsys, "Draft.md", "new/Final.md")
	a, _ := fsys.ReadFile("a.md")
	if string(a) != "[[new/Final]] and [[old/Final]]" {
		t.Errorf("a.md = %q", a)
	}
	if got := after.Outgoing("a.md"); got[0].Target.Path != "new/Final.md" || got[1].Target.Path != "old/Final.md" {
		t.Errorf("links after rename: %+v", got)
	}
}

func TestRenameWithoutTextChangeProducesNoEdits(t *testing.T) {
	v, _ := build(t, map[string]string{
		"Note.md": "",
		"a.md":    "[[Note]] [[note|x]] [[Note#h]]",
	})
	if edits := v.RenameNote("Note.md", "folder/Note.md"); len(edits) != 0 {
		t.Errorf("bare wikilinks survive a move unchanged, got %+v", edits)
	}
	if edits := v.RenameNote("Missing.md", "x.md"); edits != nil {
		t.Errorf("unknown note: %+v", edits)
	}
}

func TestApplyEditsSkipsStaleEdits(t *testing.T) {
	got := ApplyEdits("ab\ncd", []TextEdit{
		{Line: 1, Start: 1, End: 2, NewText: "X"},
		{Line: 0, Start: 0, End: 1, NewText: "YY"},
		{Line: 5, Start: 0, End: 1, NewText: "no such line"},
		{Line: 1, Start: 1, End: 9, NewText: "past the end"},
	})
	if got != "YYb\ncX" {
		t.Errorf("got %q", got)
	}
}
