package links_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const largeVaultNotes = 3000

func largeVault(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	for i := range largeVaultNotes {
		var b strings.Builder
		fmt.Fprintf(&b, "# Note %04d\n\nLinks to [[note-%04d]] and [[note-%04d]]. #batch%d\n\n", i, (i+1)%largeVaultNotes, (i*7+3)%largeVaultNotes, i%10)
		for line := range 40 {
			fmt.Fprintf(&b, "Paragraph %d of note %d mentions the hub and filler words about gardens.\n", line, i)
		}
		if i%500 == 0 {
			b.WriteString("\nA rare zebrafinch sighting.\n")
		}
		harness.WriteFile(t, filepath.Join(dir, fmt.Sprintf("area-%02d", i%30), fmt.Sprintf("note-%04d.md", i)), b.String())
	}
	harness.WriteFile(t, filepath.Join(dir, "Hub.md"), "# Hub\n\nStart at [[note-0000]] or [[note-2999]].\n")
	return dir
}

func within(t testing.TB, what string, limit time.Duration, act func()) {
	t.Helper()
	started := time.Now()
	act()
	if took := time.Since(started); took > limit {
		t.Errorf("%s took %v, want under %v", what, took, limit)
	}
}

func TestLargeVaultStaysResponsive(t *testing.T) {
	t.Parallel()
	dir := largeVault(t)
	tm := start(t, harness.Launch{Dir: dir, Empty: true, Config: bare(darkTheme), Args: []string{".", "Hub.md"}})
	tm.WaitFor("# Hub")
	tm.WaitFor("0 backlinks", 30*time.Second)
	tm.Press("ctrl+end")
	within(t, "typing while the index is live", 2*time.Second, func() {
		tm.Type("Typing stays instant with [[note-0042]] around.")
		tm.WaitFor("Typing stays instant with [[note-0042]] around.")
	})
	tm.Press("ctrl+t")
	tm.WaitFor("RECENT NOTES")
	within(t, "a rare full-text search", 3*time.Second, func() {
		tm.Type("zebrafinch")
		tm.WaitFor("6 lines in 6 notes")
	})
	within(t, "a search that matches every note", 3*time.Second, func() {
		tm.Press("ctrl+a", "backspace")
		tm.Type("gardens filler")
		tm.WaitFor("lines in 60+ notes")
		tm.WaitFor("+36 more lines")
	})
	within(t, "moving through results", 2*time.Second, func() {
		tm.Press("down", "down", "down", "pgdown")
		tm.Press("ctrl+a", "backspace")
		tm.Type("@note-1234")
		tm.WaitFor("Note 1234")
	})
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	tm.WaitFor("# Note 1234")
	tm.WaitFor("2 backlinks")
	within(t, "the backlinks panel", 3*time.Second, func() {
		tm.Press("alt+b")
		tm.WaitFor("LINKED MENTIONS")
		tm.WaitFor("Note 1233")
		tm.WaitGone("Searching your notes")
	})
	tm.ClickText("# Note 1234")
	tm.Press("ctrl+end")
	within(t, "link completion", 2*time.Second, func() {
		tm.Type("[[note-2718")
		tm.WaitFor("Note 2718")
		tm.Press("enter")
		tm.WaitFor("[[note-2718]]")
	})
	within(t, "the local graph", 2*time.Second, func() {
		tm.Press("alt+r")
		tm.WaitFor("LINKS TO 3")
	})
	tm.Press("esc")
	tm.WaitGone("Local Graph")
}

func TestFiftyThousandLineNoteStaysInstant(t *testing.T) {
	t.Parallel()
	dir := linksVault(t)
	var b strings.Builder
	b.WriteString("# Ledger\n\n")
	for i := range 50000 {
		fmt.Fprintf(&b, "Entry %d feeds the [[Compost]] and the [[Bin %d]] #todo\n", i, i%7)
	}
	harness.WriteFile(t, filepath.Join(dir, "Ledger.md"), b.String())
	tm := start(t, harness.Launch{Dir: dir, Config: bare(darkTheme), Args: []string{".", "Ledger.md"}})
	tm.WaitFor("# Ledger")
	tm.WaitFor("0 backlinks", 30*time.Second)
	broken := colorOf(themeNamed(darkTheme).Style(theme.MDWikilinkBroken).FG)
	within(t, "jumping to the end and typing", 3*time.Second, func() {
		tm.Press("ctrl+end")
		tm.WaitFor("Entry 49999 feeds")
		tm.Type("Fresh [[Garden]] and [[Nowhere At All]] here")
		tm.WaitFor("Fresh [[Garden]] and [[Nowhere At All]] here")
		waitCell(tm, "[[Nowhere At All]]", 3, "broken", func(c rig.Cell) bool { return c.Fg == broken })
		waitCell(tm, "Fresh [[Garden]]", 9, "resolved", func(c rig.Cell) bool { return c.Fg != broken && !c.Underlined() })
	})
	within(t, "following a link from the last line", 3*time.Second, func() {
		tm.Press("home", "right", "right", "right", "right", "right", "right", "right", "right", "right")
		tm.Press("ctrl+]")
		tm.WaitFor("Tomatoes need")
		tm.Press("alt+,")
		tm.WaitFor("Fresh [[Garden]]")
	})
}
