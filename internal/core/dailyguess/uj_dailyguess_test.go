package dailyguess

import (
	"fmt"
	"testing"
)

func TestUJSetupFindsAnExistingFolderOfDailyNotes(t *testing.T) {
	var files []string
	for day := 1; day <= 30; day++ {
		files = append(files, fmt.Sprintf("Daily/%02d-11-2026.md", day))
	}
	files = append(files, "journal/2026-12-01.md", "Projects/garden.md", ".trash/2026-01-01.md", ".trash/2026-01-02.md", ".trash/2026-01-03.md", ".trash/2026-01-04.md")
	g, ok := Find(files)
	if !ok || g != (Guess{Folder: "Daily", Format: "DD-MM-YYYY", Count: 30}) {
		t.Fatalf("Find = %+v, %v", g, ok)
	}
}

func TestUJSetupAmbiguousDayMonthPrefersDayFirst(t *testing.T) {
	g, ok := Find([]string{"Log/01-02-2026.md", "Log/03-04-2026.md", "Log/05-06-2026.md"})
	if !ok || g.Format != "DD-MM-YYYY" || g.Folder != "Log" {
		t.Fatalf("Find = %+v, %v", g, ok)
	}
	g, ok = Find([]string{"Log/01-13-2026.md", "Log/03-14-2026.md", "Log/05-06-2026.md"})
	if !ok || g.Format != "MM-DD-YYYY" {
		t.Fatalf("month-first notes were not recognised: %+v, %v", g, ok)
	}
}

func TestUJSetupTooFewDatedNotesAreNotAGuess(t *testing.T) {
	if g, ok := Find([]string{"2026-12-01.md", "2026-12-02.md", "notes.md"}); ok {
		t.Fatalf("two notes became a guess: %+v", g)
	}
	if g, ok := Find([]string{"2026-12-01.md", "2026-12-02.md", "2026-12-03.md"}); !ok || g.Folder != "" {
		t.Fatalf("notes at the top were missed: %+v", g)
	}
}
