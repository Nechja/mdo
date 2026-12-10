package e2e

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestUJKeepBothClearsTheConflictBannerAndRepeatsNothing(t *testing.T) {
	t.Parallel()
	text := "# Scène\n\n« Sortez. » Odile claqua la porte. « Jamais ! » hurla Jeanne. Le vent tomba.\n"
	dir := vaultWith(t, map[string]string{"scene.md": text})
	file := filepath.Join(dir, "scene.md")
	tm := start(t, launch{dir: dir, args: []string{"scene.md"}, config: autosaveOff, cols: 200, rows: 30})
	tm.WaitFor("Odile claqua la porte.")
	tm.Press("down", "down", "home")
	for range len([]rune("« Sortez. » Odile claqua la porte")) {
		tm.Press("right")
	}
	tm.Type(" bruyamment")
	tm.WaitFor("porte bruyamment")
	writeFile(t, file, strings.Replace(text, "claqua la porte", "ferma la porte", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("File changed on disk", slowWait)
	tm.WaitGone("waiting until you stop typing")
	tm.ClickText("Merge Both")
	tm.WaitFor("a keep both")
	tm.Press("a")
	tm.WaitFor("no changes")
	tm.WaitGone("You and someone else changed")
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	tm.ExpectNoText("You and someone else changed")
	tm.ExpectNoText("Resolve")
	s := tm.WaitFor("Odile ferma la porte.")
	if strings.Count(s.Text(), "Jamais") != 1 || strings.Count(s.Text(), "Sortez") != 1 || !s.Contains("Odile claqua la porte bruyamment.") {
		t.Fatalf("keep both repeated unchanged sentences:\n%s", s.Text())
	}
	quitDiscardingAll(t, tm)
}
