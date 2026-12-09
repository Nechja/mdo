package trust

import "testing"

func TestTrustCoversSubfoldersAndRevokeRemovesOnlyTheExactEntry(t *testing.T) {
	var tl List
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
	if again := Parse(tl.String()); again.String() != tl.String() {
		t.Fatalf("round trip = %q", again.String())
	}
	tl.Add("/work/repo3")
	if tl.Revoke("/work/repo/sub/mod") || !tl.Trusted("/work/repo/sub/mod") || !tl.Trusted("/work/repo/other") {
		t.Fatal("revoking a subfolder must not untrust its parent or the parent's other folders")
	}
	if by, ok := tl.Covering("/work/repo/sub/mod"); !ok || by != "/work/repo" {
		t.Fatalf("covering = %q %v", by, ok)
	}
	if _, ok := tl.Covering("/work/repo2"); ok {
		t.Fatal("a shared prefix is not a covering folder")
	}
	if !tl.Revoke("/work/repo/") || tl.Trusted("/work/repo/sub/mod") || !tl.Trusted("/work/repo3") {
		t.Fatal("revoking the exact entry untrusts it and nothing else")
	}
	if !tl.Trusted("/other") {
		t.Fatal("revoke touched an unrelated folder")
	}
}
