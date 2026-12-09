package code

import "testing"

func TestTrustCoversSubfoldersAndRevokeRemovesTheCoveringEntry(t *testing.T) {
	var tl TrustList
	if tl.Trusted("/work/repo") || tl.Trusted("") {
		t.Fatal("nothing is trusted by default")
	}
	tl.Add("/work/repo/")
	if !tl.Trusted("/work/repo") || !tl.Trusted("/work/repo/sub/mod") {
		t.Fatal("a trusted folder covers its subfolders")
	}
	if tl.Trusted("/work/repo2") || tl.Trusted("/work") {
		t.Fatal("a sibling with a shared prefix or a parent is not trusted")
	}
	tl.Add("/work/repo/sub")
	tl.Add("/other")
	if got := tl.String(); got != "/other\n/work/repo\n" {
		t.Fatalf("list = %q, want covered entries folded away", got)
	}
	if again := ParseTrust(tl.String()); again.String() != tl.String() {
		t.Fatalf("round trip = %q", again.String())
	}
	if !tl.Revoke("/work/repo/sub/mod") || tl.Trusted("/work/repo/sub/mod") || tl.Trusted("/work/repo") {
		t.Fatal("revoking inside a trusted folder removes the folder that trusted it")
	}
	if !tl.Trusted("/other") {
		t.Fatal("revoke touched an unrelated folder")
	}
}
