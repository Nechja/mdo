package vault

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/adapters/memfs"
)

func TestQA5RenameToNamesWithLinkSyntaxKeepsEveryBacklinkResolving(t *testing.T) {
	names := []string{
		"Q&A [draft].md",
		"Issue #12.md",
		"x ^ y.md",
		"a | b.md",
		"50% (final) ünï 日本.md",
		"folder name/sub [1]/Note #2.md",
	}
	for _, to := range names {
		t.Run(to, func(t *testing.T) {
			v, fsys := build(t, map[string]string{
				"Old.md":       "# Head\n\npara ^blk\n",
				"src/links.md": "[[Old]] [[Old|alias]] [[Old#Head]] [[Old#^blk|b]] ![[Old]] [md](../Old.md) [mh](../Old.md#head)\n",
			})
			before := len(v.Backlinks("Old.md"))
			after := performRename(t, v, fsys, "Old.md", to)
			got := after.Backlinks(to)
			if len(got) != before {
				text, _ := fsys.ReadFile("src/links.md")
				t.Fatalf("%d of %d backlinks survive the rename; links now:\n%s", len(got), before, text)
			}
			if to == "Issue #12.md" {
				text, _ := fsys.ReadFile("src/links.md")
				want := "[Issue #12](../Issue%20%2312.md) [alias](../Issue%20%2312.md) [Issue #12 > Head](../Issue%20%2312.md#head) [b](../Issue%20%2312.md#^blk) ![Issue #12](../Issue%20%2312.md)"
				if !strings.HasPrefix(string(text), want) {
					t.Errorf("wikilinks to an unlinkable name became\n%s\nwant\n%s", text, want)
				}
			}
			for _, o := range after.Outgoing("src/links.md") {
				if !o.Target.Resolved || o.Target.Path != to || o.Target.AnchorMissing {
					t.Errorf("%s -> %+v", o.Link.Target, o.Target)
				}
			}
		})
	}
}

func TestQA5DuplicateNamesAcrossFoldersResolveDeterministically(t *testing.T) {
	files := map[string]string{"Home.md": "[[Todo]] [[todo]] [[TODO#x]]"}
	for _, dir := range []string{"b", "a", "c/d", "A2"} {
		files[dir+"/Todo.md"] = "# x"
	}
	first := ""
	for range 5 {
		v, _ := build(t, files)
		for _, o := range v.Outgoing("Home.md") {
			if !o.Target.Resolved {
				t.Fatalf("%q unresolved", o.Link.Target)
			}
			if first == "" {
				first = o.Target.Path
			}
			if o.Target.Path != first {
				t.Fatalf("case variants resolve to %q and %q", first, o.Target.Path)
			}
		}
	}
	if first != "A2/Todo.md" && first != "a/Todo.md" {
		t.Fatalf("duplicate name resolved to %q", first)
	}
}

func TestQA5ByteOrderMarkNotesKeepFrontMatterAndTitles(t *testing.T) {
	v, _ := build(t, map[string]string{
		"bom.md":   "\ufeff---\naliases: [Byte]\ntags: [marked]\n---\n# Heading One\n",
		"Home.md":  "[[Byte]] [[bom#Heading One]]",
		"plain.md": "\ufeff# Plain Title\n[[Home]]",
	})
	for _, o := range v.Outgoing("Home.md") {
		if !o.Target.Resolved || o.Target.Path != "bom.md" || o.Target.AnchorMissing {
			t.Errorf("%s -> %+v", o.Link.Target, o.Target)
		}
	}
	if notes := v.NotesWithTag("marked"); len(notes) != 1 {
		t.Errorf("tag in BOM front matter lost: %v", notes)
	}
	if len(v.Backlinks("Home.md")) != 1 {
		t.Error("link on the BOM line was lost")
	}
}

func TestQA5TenThousandNotesIndexAndSearchQuickly(t *testing.T) {
	files := map[string]string{}
	for i := range 10_000 {
		files[fmt.Sprintf("d%02d/Note %05d.md", i%50, i)] = fmt.Sprintf("# Note %d\n\nlinks to [[Note %05d]] and #tag%d\nshared words everywhere\n", i, (i+1)%10_000, i%7)
	}
	fsys := memfs.FromMap(files)
	began := time.Now()
	v := New(fsys, "")
	if err := v.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	scanned := time.Since(began)
	if v.Len() != 10_000 {
		t.Fatalf("indexed %d notes", v.Len())
	}
	began = time.Now()
	res := v.Search("shared words", SearchOptions{Limit: 50})
	notes := v.FindNotes("note 0999", 20)
	bl := v.Backlinks("d00/Note 00000.md")
	searched := time.Since(began)
	if len(res) == 0 || len(notes) == 0 || len(bl) != 1 {
		t.Fatalf("search %d, find %d, backlinks %d", len(res), len(notes), len(bl))
	}
	t.Logf("scan %v, search+find+backlinks %v", scanned, searched)
	if scanned > 20*time.Second || searched > 10*time.Second {
		t.Fatalf("10k notes: scan %v, queries %v", scanned, searched)
	}
	edits := v.RenameNote("d00/Note 00000.md", "d00/Renamed.md")
	if len(edits) != 1 || !strings.Contains(ApplyEdits(files[edits[0].Path], edits[0].Edits), "[[Renamed]]") {
		t.Fatalf("rename edits %+v", edits)
	}
}
