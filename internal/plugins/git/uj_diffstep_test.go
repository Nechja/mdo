package git

import (
	"testing"

	"mdoffice/internal/core/gitstate"
)

func TestUJUnstagedChangesCompareWithTheIndex(t *testing.T) {
	r := &repoState{}
	p := &Plugin{}
	mm := gitstate.Entry{Path: "notes.md", X: 'M', Y: 'M'}
	unstaged := p.entryRequest(r, mm, "notes.md", false)
	if onlyWorking := p.entryRequest(r, gitstate.Entry{Path: "a.md", X: '.', Y: 'M'}, "a.md", false); onlyWorking.before != lastCommit || onlyWorking.after != workingCopy {
		t.Fatalf("nothing staged should read Last commit → Working copy: %+v", onlyWorking)
	}
	if unstaged.oldRev != "" || unstaged.oldPath != "notes.md" || !unstaged.hasOld || !unstaged.fromDisk {
		t.Fatalf("unstaged should be index → working tree: %+v", unstaged)
	}
	staged := p.entryRequest(r, mm, "notes.md", true)
	if staged.oldRev != headRev || staged.newRev != "" || staged.fromDisk {
		t.Fatalf("staged should be HEAD → index: %+v", staged)
	}
	added := p.entryRequest(r, gitstate.Entry{Path: "new.md", X: 'A', Y: 'M'}, "new.md", false)
	if !added.hasOld || added.oldRev != "" {
		t.Fatalf("an added file with unstaged edits diffs against its staged copy: %+v", added)
	}
	renamed := p.entryRequest(r, gitstate.Entry{Path: "new.md", Orig: "old.md", X: 'R', Y: 'M'}, "new.md", false)
	if renamed.oldPath != "new.md" || renamed.title != "new.md" || renamed.detail != "renamed from old.md" || renamed.before != "Staged" || renamed.after != workingCopy {
		t.Fatalf("renamed: %+v", renamed)
	}
	conflict := p.entryRequest(r, gitstate.Entry{Path: "f.md", X: 'U', Y: 'U', Kind: gitstate.Unmerged}, "f.md", false)
	if conflict.oldRev != headRev || conflict.title != "f.md" || conflict.before != lastCommit {
		t.Fatalf("a conflicted file has no index copy to diff against: %+v", conflict)
	}
}
