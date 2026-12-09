package gitstate

import "testing"

func TestUJNumstatFillsPerFileCountsAndRenames(t *testing.T) {
	files := ParseNameStatus([]byte("M\x00a.go\x00R100\x00old.md\x00new.md\x00A\x00pic.png\x00"))
	ApplyNumstat(files, []byte("3\t1\ta.go\x000\t0\t\x00old.md\x00new.md\x00-\t-\tpic.png\x00"))
	if files[0].Added != 3 || files[0].Deleted != 1 {
		t.Fatalf("a.go %+v", files[0])
	}
	if !files[1].Identical() || files[1].Added != 0 {
		t.Fatalf("rename %+v", files[1])
	}
	if !files[2].Binary {
		t.Fatalf("binary %+v", files[2])
	}
}
