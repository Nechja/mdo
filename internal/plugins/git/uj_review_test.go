package git

import (
	"testing"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/ui/diffview"
)

func TestUJPanelDirectoriesTruncateFromTheLeft(t *testing.T) {
	if got := diffview.TruncateLeft("internal/plugins/git/diffview", 12); got != "…it/diffview" {
		t.Fatalf("%q", got)
	}
	if got := diffview.TruncateLeft("docs", 12); got != "docs" {
		t.Fatalf("%q", got)
	}
}

func TestUJRenamedEntriesShowBothNames(t *testing.T) {
	r := &repoState{}
	p := &Plugin{}
	req := p.entryRequest(r, gitstate.Entry{Path: "new.md", Orig: "old.md", X: 'R'}, "new.md", true)
	if req.title != "new.md" || req.detail != "renamed from old.md" || req.before != lastCommit || req.after != "Staged" || req.oldPath != "old.md" {
		t.Fatalf("%+v", req)
	}
}
