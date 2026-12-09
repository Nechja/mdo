package links_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const (
	qa2Probe = "zqxjzqxjzqxjzqxjzqxj"
	qa2Quiet = 200 * time.Millisecond
)

func qa2ProbeVault(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	for i := range largeVaultNotes {
		var b strings.Builder
		fmt.Fprintf(&b, "# Filler %04d\n\n", i)
		for line := range 30 {
			fmt.Fprintf(&b, "Paragraph %d of filler %d mentions the hub and other words about gardens.\n", line, i)
		}
		harness.WriteFile(t, filepath.Join(dir, fmt.Sprintf("area-%02d", i%30), fmt.Sprintf("filler-%04d.md", i)), b.String())
	}
	for i := 1; i <= len(qa2Probe); i++ {
		harness.WriteFile(t, filepath.Join(dir, "probe", fmt.Sprintf("p%02d.md", i)), fmt.Sprintf("# P%02d\n\nthe probe %s here\n", i, qa2Probe[:i]))
	}
	harness.WriteFile(t, filepath.Join(dir, "Hub.md"), "# Hub\n\nStart here.\n")
	return dir
}

var qa2Summary = regexp.MustCompile(`(\d+) lines? in (\d+) notes?`)

func TestQA2FinderNeverShowsOlderResultsAfterNewerOnesWhileTypingFast(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Dir: qa2ProbeVault(t), Empty: true, Config: bare(darkTheme), Args: []string{".", "Hub.md"}})
	tm.WaitFor("# Hub")
	for round, split := range []int{len(qa2Probe), 3, 11} {
		tm.Press("ctrl+t")
		tm.WaitFor("RECENT NOTES")
		shown := []int{}
		record := func(s *rig.Screen) int {
			m := qa2Summary.FindStringSubmatch(s.Text())
			if m == nil {
				return 0
			}
			notes, _ := strconv.Atoi(m[2])
			prefix := len(qa2Probe) + 1 - notes
			if len(shown) == 0 || shown[len(shown)-1] != prefix {
				shown = append(shown, prefix)
			}
			return prefix
		}
		tm.Type(qa2Probe[:split])
		if split < len(qa2Probe) {
			tm.WaitForFunc("results for some prefix", func(s *rig.Screen) bool { return record(s) > 0 })
			tm.Type(qa2Probe[split:])
		}
		final := tm.WaitForFunc("the results for the whole probe", func(s *rig.Screen) bool {
			return record(s) == len(qa2Probe) && s.Contains("⌕ "+qa2Probe)
		})
		for i := 1; i < len(shown); i++ {
			if shown[i] < shown[i-1] {
				t.Fatalf("round %d: results went back from the %d-letter prefix to the %d-letter one (shown in order: %v)", round, shown[i-1], shown[i], shown)
			}
		}
		if !final.Contains("the probe "+qa2Probe+" here") || final.Contains("P19") {
			t.Fatalf("round %d: the final list does not match the final query:\n%s", round, final.Text())
		}
		tm.Press("esc")
		tm.WaitGone("Find Anything")
	}
}

func TestQA2FinderPreviewKeepsWideCharactersWholeAndColumnsAligned(t *testing.T) {
	t.Parallel()
	cjk := strings.Repeat("一二", 40)
	dir := vaultWith(t, map[string]string{"Wide.md": "# Wide\n\n" + cjk + " kumquat\n" + "x" + cjk + " kumquat\n"})
	tm := garden(t, harness.Launch{Dir: dir, Cols: 100, Rows: 24, Config: bare("paper")})
	finderOpen(t, tm)
	tm.Type("kumquat")
	s := tm.WaitFor("2 lines in 1 note")
	divider, _ := find(t, s, "┬")
	var at []int
	for _, hit := range s.FindAll(" kumquat") {
		if hit.X > divider {
			at = append(at, hit.X)
		}
	}
	if len(at) != 2 || at[1]-at[0] != 1 {
		t.Fatalf("the second line is one cell longer, so its marker must sit one column further right; preview markers at %v:\n%s", at, s.Text())
	}
	for _, hit := range s.FindAll("…") {
		if hit.X > divider && hit.X+1 < 100 {
			if next := s.Cell(hit.X+1, hit.Y).Content; next != "" && next != " " && next != "一" && next != "二" {
				t.Fatalf("unexpected cell %q after the scroll marker on row %d", next, hit.Y)
			}
		}
	}
}

func TestQA2FinderOpenedWhileTheVaultIsIndexingFillsInWithoutRetyping(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Dir: qa2ProbeVault(t), Empty: true, Config: bare(darkTheme), Args: []string{".", "Hub.md"}})
	tm.WaitFor("# Hub")
	tm.Press("ctrl+t")
	s := tm.WaitFor("Find Anything")
	if s.Contains("No notes in this folder yet") {
		t.Fatalf("a vault that is still being read is not empty:\n%s", s.Text())
	}
	tm.WaitForFunc("the recent notes once the index is ready", func(s *rig.Screen) bool {
		if s.Contains("No notes in this folder yet") {
			t.Fatalf("a vault that is still being read is not empty:\n%s", s.Text())
		}
		return s.Contains("RECENT NOTES") && s.Contains("▪ Hub")
	}, 30*time.Second)
	tm.Type("p07")
	tm.WaitFor("P07")
}

func TestQA2FinderEscOrAClickOutsideLeavesTheEditorExactlyAsItWas(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"esc", "click"} {
		tm := openNote(t, harness.Launch{Cols: 100, Rows: 24, Config: bare("lesbian-light")}, "Long.md", "Long")
		tm.Press("ctrl+g")
		tm.WaitFor("Go to Line")
		tm.Type("120:3")
		tm.Press("enter")
		tm.WaitGone("Go to Line")
		tm.Press("shift+down", "shift+end")
		tm.WaitFor("2 lines, 107 chars selected")
		tm.Wheel(30, 8, 2)
		before := tm.WaitStable(qa2Quiet)
		tm.Press("ctrl+t")
		tm.WaitFor("RECENT NOTES")
		tm.Type("section")
		s := tm.WaitFor("16 lines in 1 note")
		tm.Press("down", "down", "alt+down")
		x, y := find(t, s, "## Section 1")
		tm.Wheel(x, y, 1)
		if how == "esc" {
			tm.Press("esc")
		} else {
			tm.Click(0, 22)
		}
		tm.WaitGone("Find Anything")
		after := tm.WaitStable(qa2Quiet)
		if after.Text() != before.Text() || after.Cursor != before.Cursor {
			t.Fatalf("%s: the editor changed under the finder\nbefore:\n%s\nafter:\n%s", how, before.Text(), after.Text())
		}
		tm.Type("!")
		tm.WaitFor("120 Li!")
		tm.Close()
	}
}
