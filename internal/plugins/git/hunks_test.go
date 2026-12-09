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
			base = gitstate.SplitText(stagedContent(base, b, hunks[rng.Intn(len(hunks))]))
		}
		if got := string(base.Bytes()); got != cur {
			t.Fatalf("base %q cur %q: index became %q", old, cur, got)
		}
	}
}

func TestStagingKeepsCRLFIndex(t *testing.T) {
	base := gitstate.SplitText([]byte("a\r\nb\r\nc\r\n"))
	b := buffer.NewFromBytes([]byte("a\r\nB\r\nc\r\n"), buffer.Options{})
	got := string(stagedContent(base, b, hunksOf(base, b)[0]))
	if got != "a\r\nB\r\nc\r\n" {
		t.Fatalf("%q", got)
	}
}
