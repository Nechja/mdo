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

func TestUnifiedDiffRebuildsBothSidesAndFoldsLongRuns(t *testing.T) {
	old := []string{"head", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "tail"}
	cur := []string{"HEAD", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "tail", "extra"}
	u := unifiedDiff("x.md", "x.md", old, cur)
	var gotOld, gotCur []string
	for _, l := range u.lines[3:] {
		switch l[0] {
		case ' ':
			gotOld, gotCur = append(gotOld, l[1:]), append(gotCur, l[1:])
		case '-':
			gotOld = append(gotOld, l[1:])
		case '+':
			gotCur = append(gotCur, l[1:])
		}
	}
	if strings.Join(gotOld, "|") != strings.Join(old, "|") || strings.Join(gotCur, "|") != strings.Join(cur, "|") {
		t.Fatalf("%q", u.lines)
	}
	if len(u.folds) != 1 || u.lines[u.folds[0].Start] != " b" || u.lines[u.folds[0].End+1] != " j" {
		t.Fatalf("folds %+v over %q", u.folds, u.lines)
	}
	if spans := u.words[3]; len(spans) != 1 || u.lines[3][spans[0].Start:spans[0].End] != "head" {
		t.Fatalf("word spans %+v on %q", spans, u.lines[3])
	}
	if len(unifiedDiff("x", "x", old, old).lines) != 2 {
		t.Fatal("identical files should have only the header")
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
