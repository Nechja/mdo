package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQC5PinFixingADrawingKeepsTheProseWriteShowsAfterIt(t *testing.T) {
	t.Parallel()
	body := "size: 4x2\npalette:\n  .: transparent\n  r: #E40303 red\n---\n.r..\n..r.\n"
	doc := "# Art\n\n```pixels\n" + body + "    ```\n\nProse paragraph here.\n\n```\ncode\n```\n"
	tm := start(t, harness.Launch{Dir: vaultWith(t, map[string]string{"Art.md": doc}), Args: []string{"Art.md"}})
	tm.WaitFor("17 problems · Alt+U to fix")
	tm.Press("alt+u")
	tm.WaitFor("Fix and Paint")
	tm.ClickText("Fix and Paint")
	tm.WaitFor("Zoom ")
	got := save(t, tm)
	if !strings.Contains(got, "Prose paragraph here.") {
		t.Fatalf("fixing the drawing rewrote the paragraph after it into pixels:\n%s", got)
	}
	if !strings.HasSuffix(got, "```\n\nProse paragraph here.\n\n```\ncode\n```\n") {
		t.Fatalf("the code block after the drawing lost its fences:\n%s", got)
	}
}

func paintKeepsPrefix(t *testing.T, prefix string) {
	t.Helper()
	blank := strings.TrimRight(prefix, " ")
	block := []string{"```pixels", "size: 2x2", "palette:", "  .: transparent", "  r: #E40303 red", "---", "r.", ".r", "```"}
	for i, line := range block {
		if line == "" {
			block[i] = blank
			continue
		}
		block[i] = prefix + line
	}
	doc := "# Art\n\nBefore the drawing.\n\n" + strings.Join(block, "\n") + "\n\nAfter the drawing.\n"
	if strings.HasPrefix(prefix, " ") {
		doc = "# Art\n\nBefore the drawing.\n\n1. Step one\n\n" + strings.Join(block, "\n") + "\n\nAfter the drawing.\n"
	}
	tm := openArt(t, doc, harness.Launch{})
	tm.WaitFor("2×2 · 1 colour · Alt+U to paint")
	tm.Press("alt+u")
	tm.WaitFor("Zoom ")
	g := locate(t, tm)
	expectPixel(t, tm, g, 1, 1, red)
	dragPixels(tm, g, rig.MouseLeft, 1, 0, 1, 0)
	park(tm, g)
	expectPixel(t, tm, g, 1, 0, red)
	got := save(t, tm)
	lines := strings.Split(got, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasSuffix(line, "```pixels") {
			start = i
		}
	}
	if start < 0 {
		t.Fatalf("the drawing is gone:\n%s", got)
	}
	end := start + 1
	for end < len(lines) && strings.TrimSpace(strings.TrimLeft(lines[end], "> ")) != "```" {
		end++
	}
	if end == len(lines) {
		t.Fatalf("the drawing lost its closing fence:\n%s", got)
	}
	for _, line := range lines[start : end+1] {
		if !strings.HasPrefix(line, blank) || (line != blank && !strings.HasPrefix(line, prefix)) {
			t.Fatalf("line %q lost the container prefix %q:\n%s", line, prefix, got)
		}
	}
	if !strings.Contains(got, prefix+"rr\n") {
		t.Fatalf("the painted row is missing:\n%s", got)
	}
}

func TestPaintingAQuotedDrawingKeepsTheQuoteOnEveryLine(t *testing.T) {
	t.Parallel()
	paintKeepsPrefix(t, "> ")
}

func TestPaintingAListItemDrawingKeepsItsIndent(t *testing.T) {
	t.Parallel()
	paintKeepsPrefix(t, "    ")
}

func TestAnUnclosedFenceInsideACommentDoesNotHideTheDrawingAfterIt(t *testing.T) {
	t.Parallel()
	doc := "# Art\n\nBefore the drawing.\n\n<!-- draft\n```\n-->\n\n```pixels\nsize: 2x1\npalette:\n  .: transparent\n  r: #E40303 red\n---\nr.\n```\n\nAfter the drawing.\n"
	tm := openArt(t, doc, harness.Launch{})
	tm.WaitFor("2×1 · 1 colour · Alt+U to paint")
	tm.Press("alt+u")
	tm.WaitFor("Zoom ")
}
