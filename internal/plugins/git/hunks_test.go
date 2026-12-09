package git

import (
	"math/rand"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
)

func randomText(rng *rand.Rand) string {
	words := []string{"a", "b", "c", "", "d"}
	var lines []string
	for range rng.Intn(8) {
		lines = append(lines, words[rng.Intn(len(words))])
	}
	text := strings.Join(lines, "\n")
	if rng.Intn(2) == 0 && text != "" {
		text += "\n"
	}
	return text
}

func hunksOf(base gitstate.Text, b *buffer.Buffer) []gitstate.Hunk {
	return gitstate.DiffLines(comparable(base.Lines, base.FinalNewline), contentLines(b))
}

func TestRevertingEveryHunkRestoresTheBaseExactly(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for range 2000 {
		old, cur := randomText(rng), randomText(rng)
		base := gitstate.SplitText([]byte(old))
		b := buffer.NewFromBytes([]byte(cur), buffer.Options{})
		for guard := 0; guard < 20; guard++ {
			hunks := hunksOf(base, b)
			if len(hunks) == 0 {
				break
			}
			h := hunks[rng.Intn(len(hunks))]
			if err := b.ApplyEdits([]buffer.Edit{revertEdit(b, base, h)}); err != nil {
				t.Fatal(err)
			}
		}
		if got := string(b.Bytes()); got != old {
			t.Fatalf("base %q cur %q: reverted to %q", old, cur, got)
		}
	}
}

func TestStagingEveryHunkReproducesTheBuffer(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	for range 2000 {
		old, cur := randomText(rng), randomText(rng)
		base := gitstate.SplitText([]byte(old))
		b := buffer.NewFromBytes([]byte(cur), buffer.Options{})
		for guard := 0; guard < 20; guard++ {
			hunks := hunksOf(base, b)
			if len(hunks) == 0 {
				break
			}
			base = gitstate.SplitText(stagedContent(base, contentLines(b), hunks[rng.Intn(len(hunks))]))
		}
		if got := string(base.Bytes()); got != cur {
			t.Fatalf("base %q cur %q: index became %q", old, cur, got)
		}
	}
}

func TestStagingKeepsCRLFIndex(t *testing.T) {
	base := gitstate.SplitText([]byte("a\r\nb\r\nc\r\n"))
	b := buffer.NewFromBytes([]byte("a\r\nB\r\nc\r\n"), buffer.Options{})
	got := string(stagedContent(base, contentLines(b), hunksOf(base, b)[0]))
	if got != "a\r\nB\r\nc\r\n" {
		t.Fatalf("%q", got)
	}
}

func TestUnifiedDiffHasARealHeaderPerHunk(t *testing.T) {
	old := []string{"head", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "tail"}
	cur := []string{"HEAD", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "tail", "extra"}
	u := unifiedDiff("x.md", "x.md", old, cur)
	want := []string{
		"--- a/x.md", "+++ b/x.md",
		"@@ -1,4 +1,4 @@", "-head", "+HEAD", " a", " b", " c",
		"@@ -10,3 +10,4 @@", " i", " j", " tail", "+extra",
	}
	if strings.Join(u.lines, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", u.lines)
	}
	if spans := u.words[3]; len(spans) != 1 || u.lines[3][spans[0].Start:spans[0].End] != "head" {
		t.Fatalf("word spans %+v on %q", spans, u.lines[3])
	}
	if len(unifiedDiff("x", "x", old, old).lines) != 2 {
		t.Fatal("identical files should have only the header")
	}
	files := gitstate.ParsePatch(u.lines)
	if len(files) != 1 || len(files[0].Hunks) != 2 || files[0].Hunks[1].NewStart != 10 {
		t.Fatalf("not a valid patch: %+v", files)
	}
}

func TestUnifiedDiffWordSpansAreByteOffsetsIntoTheLine(t *testing.T) {
	u := unifiedDiff("x", "x", []string{"un café — très bien"}, []string{"un cafés — très bien"})
	for i, want := range map[int]string{3: "café", 4: "cafés"} {
		spans := u.words[i]
		if len(spans) != 1 || u.lines[i][spans[0].Start:spans[0].End] != want {
			t.Fatalf("line %q spans %+v, want %q", u.lines[i], spans, want)
		}
	}
}
