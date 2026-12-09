package gitstate

import (
	"strings"
	"testing"
)

func TestUJParseNameStatusKeepsRenames(t *testing.T) {
	got := ParseNameStatus([]byte("M\x00a.go\x00R087\x00old.go\x00new.go\x00A\x00b.md\x00D\x00gone.txt\x00"))
	want := []ChangedFile{{Status: 'M', Path: "a.go"}, {Status: 'R', Path: "new.go", Orig: "old.go", Similarity: 87}, {Status: 'A', Path: "b.md"}, {Status: 'D', Path: "gone.txt"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got[1].Label() != "old.go → new.go" {
		t.Fatalf("label %q", got[1].Label())
	}
}

const samplePatch = `commit abc
Author: Ada

    Subject line

 a.go | 2 +-
diff --git a/a.go b/a.go
index 1..2 100644
--- a/a.go
+++ b/a.go
@@ -1,4 +1,4 @@ package main
 package main
-func old() {}
+func renamed() {}

--- not a header
@@ -10,2 +10,3 @@ func tail()
 x
+y
 z
diff --git a/old.md b/new.md
similarity index 90%
rename from old.md
rename to new.md
--- a/old.md
+++ b/new.md
@@ -1 +1 @@
-# Old
+# New
diff --git a/gone.txt b/gone.txt
deleted file mode 100644
--- a/gone.txt
+++ /dev/null
@@ -1 +0,0 @@
-bye`

func TestUJParsePatchListsFilesAndHunks(t *testing.T) {
	lines := strings.Split(samplePatch, "\n")
	files := ParsePatch(lines)
	if len(files) != 3 {
		t.Fatalf("files %+v", files)
	}
	if files[0].Path() != "a.go" || len(files[0].Hunks) != 2 || files[0].Hunks[0].Context != "package main" {
		t.Fatalf("first %+v", files[0])
	}
	if files[1].Status != 'R' || files[1].Old != "old.md" || files[1].New != "new.md" {
		t.Fatalf("rename %+v", files[1])
	}
	if files[2].Status != 'D' || files[2].Path() != "gone.txt" {
		t.Fatalf("delete %+v", files[2])
	}
	at := func(text string) int {
		for i, l := range lines {
			if l == text {
				return i
			}
		}
		t.Fatalf("no line %q", text)
		return -1
	}
	cases := []struct {
		line string
		path string
		want int
	}{
		{"+func renamed() {}", "a.go", 1},
		{"-func old() {}", "a.go", 1},
		{" package main", "a.go", 0},
		{"+y", "a.go", 10},
		{" z", "a.go", 11},
		{"+# New", "new.md", 0},
	}
	for _, c := range cases {
		f, line, ok := PatchTarget(files, lines, at(c.line))
		if !ok || f.Path() != c.path || line != c.want {
			t.Fatalf("%q -> %s:%d ok=%v, want %s:%d", c.line, f.Path(), line, ok, c.path, c.want)
		}
	}
}

func TestUJUnifiedPatchWithoutGitHeader(t *testing.T) {
	lines := []string{"--- a/n.md", "+++ b/n.md", "@@ -3,3 +3,3 @@", " a", "-b", "+c", " d"}
	files := ParsePatch(lines)
	if len(files) != 1 || files[0].Path() != "n.md" || len(files[0].Hunks) != 1 {
		t.Fatalf("%+v", files)
	}
	if _, line, _ := PatchTarget(files, lines, 5); line != 3 {
		t.Fatalf("line %d", line)
	}
}
