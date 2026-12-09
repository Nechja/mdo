package vault

import (
	"context"
	"strings"
	"testing"

	"mdoffice/internal/adapters/memfs"
)

func TestUJExcludedNotesStayOutOfTheIndex(t *testing.T) {
	fsys := memfs.FromMap(map[string]string{
		"Home.md":           "see [[Plan]] #area",
		"Templates/Plan.md": "# {{title}}\n[[{{title}}]] #template",
	})
	v := New(fsys, "")
	v.SetExclude(func(p string) bool { return strings.HasPrefix(strings.ToLower(p), "templates/") })
	if err := v.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := v.Note("Templates/Plan.md"); ok {
		t.Fatal("a template was indexed")
	}
	for _, tag := range v.Tags() {
		if tag.Tag == "template" {
			t.Fatal("a template's tag was counted")
		}
	}
	for _, u := range v.UnresolvedLinks() {
		if strings.Contains(u.Target, "{{") {
			t.Fatalf("a template's placeholder link is listed as unresolved: %+v", u)
		}
	}
	v.Update("Templates/Plan.md", "# changed #template")
	if _, ok := v.Note("Templates/Plan.md"); ok {
		t.Fatal("saving a template indexed it")
	}
}

func TestUJTagCountsIncludeNestedTagsLikeTagSearch(t *testing.T) {
	v, _ := build(t, map[string]string{
		"a.md": "#area/health",
		"b.md": "#area/health/sleep",
		"c.md": "#area/health #area/health/sleep",
		"d.md": "#area",
	})
	for _, c := range v.Tags() {
		if want := len(v.NotesWithTag(c.Tag)); c.Count != want {
			t.Errorf("#%s counts %d notes, tag search finds %d", c.Tag, c.Count, want)
		}
	}
}

func TestUJSearchOpenTasksMentioningSomeone(t *testing.T) {
	v, _ := build(t, map[string]string{
		"Mon.md":  "# Mon\n- [ ] call [[Bob]] about the budget\n- [x] email Bob\n- [/] review @Bob draft\nBob said hi\n",
		"Tue.md":  "- [ ] buy milk\n- [-] Bob dropped this\n",
		"Bob.md":  "# Bob\nfriend\n",
		"todo.md": "- [ ] water plants\n",
	})
	results := v.Search("task:open bob", SearchOptions{})
	if len(results) != 1 || results[0].Path != "Mon.md" || results[0].TotalHits != 2 {
		t.Fatalf("task:open bob found %+v", results)
	}
	if results[0].Hits[0].Line != 1 || results[0].Hits[1].Line != 3 {
		t.Fatalf("wrong lines: %+v", results[0].Hits)
	}
	if got := v.Search("task:open", SearchOptions{}); len(got) != 3 {
		t.Fatalf("task:open alone found %d notes", len(got))
	}
}
