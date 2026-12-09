package git

import (
	"testing"

	"mdoffice/internal/core/gitstate"
)

func TestUJPanelDirectoriesTruncateFromTheLeft(t *testing.T) {
	if got := truncateLeft("internal/plugins/git/diffview", 12); got != "…it/diffview" {
		t.Fatalf("%q", got)
	}
	if got := truncateLeft("docs", 12); got != "docs" {
		t.Fatalf("%q", got)
	}
}

func TestUJRenamedEntriesShowBothNames(t *testing.T) {
	r := &repoState{}
	p := &Plugin{}
	req := p.entryRequest(r, gitstate.Entry{Path: "new.md", Orig: "old.md", X: 'R'}, "new.md", true)
	if req.title != "old.md → new.md · Index ↔ HEAD" || req.oldPath != "old.md" {
		t.Fatalf("%+v", req)
	}
}
