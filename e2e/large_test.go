package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

const largeLines = 50000

func largeDocument() string {
	var b strings.Builder
	b.Grow(largeLines * 64)
	for i := 1; i <= largeLines; i++ {
		switch {
		case i%100 == 1:
			fmt.Fprintf(&b, "## Section %05d\n", i)
		case i%10 == 0:
			fmt.Fprintf(&b, "- [ ] task %05d with a [[link]] and `code`\n", i)
		default:
			fmt.Fprintf(&b, "Line %05d of the **large** document, with *some* markdown.\n", i)
		}
	}
	return b.String()
}

func launchedWithin(t *testing.T, limit time.Duration, what string, launch func() *rig.Term) {
	t.Helper()
	if took := launch().Uptime(); took > limit {
		t.Fatalf("%s took %v, the limit is %v", what, took, limit)
	} else {
		t.Logf("%s: %v", what, took.Round(time.Millisecond))
	}
}

func within(t *testing.T, limit time.Duration, what string, step func()) {
	t.Helper()
	began := time.Now()
	step()
	if took := time.Since(began); took > limit {
		t.Fatalf("%s took %v, the limit is %v", what, took, limit)
	} else {
		t.Logf("%s: %v", what, took.Round(time.Millisecond))
	}
}

func (e *editorRig) topLineNumber(s *rig.Screen) int {
	fields := strings.Fields(s.Region(0, e.y, e.x, 1).Line(0))
	if len(fields) == 0 {
		return 0
	}
	n, _ := strconv.Atoi(fields[len(fields)-1])
	return n
}

func TestLargeFileStaysResponsive(t *testing.T) {
	t.Parallel()
	rig.Build(t, "./cmd/mdo")
	doc := largeDocument()
	var e *editorRig
	launchedWithin(t, 3*time.Second, "opening a 50,000-line file", func() *rig.Term {
		e = openEditor(t, doc, launch{})
		e.ExpectText("Section 00001")
		return e.Term
	})
	within(t, 2*time.Second, "jumping to the end", func() {
		e.Press("ctrl+end")
		e.status(largeLines+1, 1)
		e.ExpectText("task 50000 with")
	})
	within(t, time.Second, "typing at the end", func() {
		e.Type("typed at the very end")
		e.ExpectText("typed at the very end")
		e.status(largeLines+1, 22)
	})
	page := e.height() - 1
	within(t, 5*time.Second, "fifty page-ups", func() {
		for i := 0; i < 50; i++ {
			e.Press("pgup")
		}
		e.ExpectText(fmt.Sprintf("Ln %d,", largeLines+1-50*page))
	})
	within(t, time.Second, "one more page-up", func() {
		e.Press("pgup")
		e.status(largeLines+1-51*page, 22)
	})
	within(t, 2*time.Second, "go to line 25000", func() {
		e.Press("ctrl+g")
		e.ExpectText("Go to Line")
		e.Type("25000")
		e.Press("enter")
		e.status(25000, 1)
		e.ExpectText("task 25000 with")
	})
	top := e.topLineNumber(e.WaitForFunc("a line number at the top", func(s *rig.Screen) bool { return e.topLineNumber(s) > 0 }))
	within(t, time.Second, "ten wheel notches", func() {
		e.Wheel(e.x+10, e.y+10, 10)
		e.WaitForFunc(fmt.Sprintf("line %d at the top", top+30), func(s *rig.Screen) bool { return e.topLineNumber(s) == top+30 })
	})
	within(t, time.Second, "typing in the middle", func() {
		e.Type("MIDDLE ")
		e.ExpectText("MIDDLE - [ ] task 25000")
		e.status(25000, 8)
	})
	within(t, time.Second, "splitting and joining a line in the middle", func() {
		e.Press("enter")
		e.status(25001, 1)
		e.Press("backspace")
		e.status(25000, 8)
	})
	within(t, 2*time.Second, "dragging the scrollbar to the top", func() {
		bar := e.barX()
		var thumb int
		e.WaitForFunc("the scrollbar thumb", func(s *rig.Screen) bool {
			for y := 0; y < e.height(); y++ {
				if s.Cell(bar, e.y+y).Content == "▐" {
					thumb = y
					return true
				}
			}
			return false
		})
		e.Drag(bar, e.y+thumb, bar, e.y)
		e.ExpectText("Section 00001")
	})
	within(t, 2*time.Second, "undoing back to the pristine middle", func() {
		e.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
		e.status(25000, 1)
		e.ExpectText("25000 - [ ] task 25000 with")
	})
	e.Type("MID ")
	e.status(25000, 5)
	within(t, 3*time.Second, "saving", func() {
		e.Press("ctrl+s")
		e.ExpectTitle("doc.md — " + e.Folder() + " — MDO")
	})
	want := strings.Replace(doc, "- [ ] task 25000", "MID - [ ] task 25000", 1) + "typed at the very end\n"
	info, err := os.Stat(e.path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != int64(len(want)) {
		t.Fatalf("saved file has %d bytes, want %d", info.Size(), len(want))
	}
	if readFile(t, e.path) != want {
		t.Fatal("saved file differs from the edited document")
	}
	within(t, 2*time.Second, "quitting", func() { quit(t, e.Term) })
}

func TestLargeSelectAllAndReplace(t *testing.T) {
	t.Parallel()
	rig.Build(t, "./cmd/mdo")
	e := openEditor(t, largeDocument(), launch{})
	within(t, 2*time.Second, "select all", func() {
		e.Press("ctrl+a")
		e.expectSelected(fmt.Sprintf("%d lines, %d chars", largeLines+1, len(largeDocument())))
	})
	within(t, 2*time.Second, "replacing everything", func() {
		e.Type("x")
		e.status(1, 2)
		e.ExpectText("  1 x")
		e.ExpectNoText("Section")
	})
	within(t, 2*time.Second, "undoing the replacement", func() {
		e.Press("ctrl+z")
		e.ExpectText("task 50000 with")
		e.expectSelected(fmt.Sprintf("%d lines, %d chars", largeLines+1, len(largeDocument())))
	})
	e.ExpectTitle("doc.md — " + e.Folder() + " — MDO")
	quit(t, e.Term)
}

func fullProductDocument() string {
	var b strings.Builder
	b.Grow(largeLines * 72)
	for i := 1; i <= largeLines; i++ {
		switch {
		case i%100 == 1:
			fmt.Fprintf(&b, "## Section %05d\n", i)
		case i%1000 == 554, i%1000 == 556, i%500 == 251, i%500 == 255:
			b.WriteString("\n")
		case i%1000 == 555:
			b.WriteString("---\n")
		case i%500 == 252:
			fmt.Fprintf(&b, "| Item | Price | Total %05d |\n", i)
		case i%500 == 253:
			b.WriteString("|------|------:|------:|\n")
		case i%500 == 254:
			b.WriteString("| Tea | 4 | =B2*3 |\n")
		case i%10 == 0:
			fmt.Fprintf(&b, "- [ ] task %05d with a [[link]], a #tag and `code`\n", i)
		case i%7 == 0:
			fmt.Fprintf(&b, "Line %05d has a mispeled wrod in the **large** document.\n", i)
		default:
			fmt.Fprintf(&b, "Line %05d of the **large** document, with *some* markdown.\n", i)
		}
	}
	return b.String()
}

func median(samples []time.Duration) time.Duration {
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	return sorted[len(sorted)/2]
}

func (e *editorRig) eachWithin(limit time.Duration, what string, count int, step func(i int)) {
	e.t.Helper()
	samples := make([]time.Duration, count)
	for i := range samples {
		began := time.Now()
		step(i)
		samples[i] = time.Since(began)
	}
	mid, worst := median(samples), slices.Max(samples)
	if mid > limit {
		e.t.Fatalf("%s: the median of %d took %v (slowest %v), the limit is %v", what, count, mid, worst, limit)
	}
	e.t.Logf("%s: median %v, slowest %v", what, mid.Round(100*time.Microsecond), worst.Round(100*time.Microsecond))
}

func TestEveryPluginTogetherStaysInteractiveOnAFiftyThousandLineDocument(t *testing.T) {
	rig.Build(t, "./cmd/mdo")
	doc := fullProductDocument()
	var e *editorRig
	launchedWithin(t, 3*time.Second, "opening the document with every plugin enabled", func() *rig.Term {
		e = openEditor(t, doc, launch{})
		e.ExpectText("Section 00001")
		return e.Term
	})
	e.ExpectText("Slide 1/51")
	e.ExpectText("words")
	e.WaitForFunc("the spelling count", func(s *rig.Screen) bool {
		return s.Contains("Spelling: ") && !s.Contains("Spelling: …") && !s.Contains("Spelling: OK")
	})

	const line = 25003
	within(t, 2*time.Second, "go to the middle", func() {
		e.Press("ctrl+g")
		e.ExpectText("Go to Line")
		e.Type(strconv.Itoa(line))
		e.Press("enter")
		e.status(line, 1)
		e.ExpectText("Slide 26/51")
	})
	typed := strings.Repeat("some wurds typed in the midle ", 7)[:200]
	e.eachWithin(100*time.Millisecond, "a keystroke in the middle", len(typed), func(i int) {
		e.Type(typed[i : i+1])
		e.status(line, i+2)
	})
	burst := strings.Repeat("a burst nobody waits for ", 16)
	within(t, 3*time.Second, "a burst of 400 keystrokes", func() {
		e.Type(burst)
		e.status(line, len(typed)+len(burst)+1)
	})
	e.eachWithin(100*time.Millisecond, "a new line in the middle", 20, func(i int) {
		e.Press("enter")
		e.status(line+1+i, 1)
	})
	page := e.height() - 1
	e.eachWithin(100*time.Millisecond, "a page down", 40, func(i int) {
		e.Press("pgdn")
		e.ExpectText(fmt.Sprintf("Ln %d,", line+20+(i+1)*page))
	})
	within(t, 2*time.Second, "jumping to the end", func() {
		e.Press("ctrl+end")
		e.status(largeLines+21, 1)
		e.ExpectText("Slide 51/51")
	})
	e.eachWithin(100*time.Millisecond, "a keystroke at the end", 50, func(i int) {
		e.Type("z")
		e.status(largeLines+21, i+2)
	})
	within(t, 3*time.Second, "saving", func() {
		e.Press("ctrl+s")
		e.ExpectTitle("doc.md — " + e.Folder() + " — MDO")
	})
	lines := strings.Split(doc, "\n")
	lines[line-1] = typed + burst + strings.Repeat("\n", 20) + lines[line-1]
	want := strings.Join(lines, "\n") + strings.Repeat("z", 50) + "\n"
	if got := readFile(t, e.path); got != want {
		t.Fatalf("saved file has %d bytes, want %d: keystrokes were lost or reordered", len(got), len(want))
	}
	within(t, 2*time.Second, "quitting", func() { quit(t, e.Term) })
}

func largeVault(t *testing.T, notes int) string {
	t.Helper()
	dir := t.TempDir()
	for i := 0; i < notes; i++ {
		var b strings.Builder
		fmt.Fprintf(&b, "# Note %04d\n\n#topic%d #area/%d\n\n", i, i%17, i%5)
		for j := 0; j < 30; j++ {
			fmt.Fprintf(&b, "Paragraph %d links to [[Note %04d]] and [[Note %04d|an alias]] with **bold** text.\n", j, (i*7+j)%notes, (i+j*13)%notes)
		}
		if i%100 == 0 {
			b.WriteString("\nBack to [[Home]].\n")
		}
		writeFile(t, filepath.Join(dir, fmt.Sprintf("folder%02d", i%40), fmt.Sprintf("Note %04d.md", i)), b.String())
	}
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n\nStart at [[Note 0001]] or [[Missing Note]].\n")
	return dir
}

func TestFirstFrameDoesNotWaitForALargeVault(t *testing.T) {
	t.Parallel()
	rig.Build(t, "./cmd/mdo")
	const notes = 3000
	dir := largeVault(t, notes)
	var tm *rig.Term
	launchedWithin(t, 2*time.Second, "the first frame in a 3,000-note vault", func() *rig.Term {
		tm = start(t, launch{dir: dir, args: []string{"Home.md"}})
		tm.WaitForFunc("the editor on Home.md", func(s *rig.Screen) bool {
			return s.CursorVisible && s.Contains("Ln 1, Col 1") && s.Contains("Start at")
		})
		return tm
	})
	within(t, 10*time.Second, "indexing the vault in the background", func() {
		tm.ExpectText(fmt.Sprintf("%d backlinks", notes/100))
	})
	within(t, time.Second, "typing once the vault is indexed", func() {
		tm.Type("typed ")
		tm.ExpectText("typed # Home")
	})
	tm.Press("ctrl+s")
	tm.ExpectTitle("Home.md — " + tm.Folder() + " — MDO")
	if got := readFile(t, filepath.Join(dir, "Home.md")); !strings.HasPrefix(got, "typed # Home\n") {
		t.Fatalf("saved note starts with %q", got[:min(len(got), 40)])
	}
	quit(t, tm)
}
