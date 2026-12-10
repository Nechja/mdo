package dailyguess

import (
	"fmt"
	"testing"
)

func locale(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

var noLocale = locale(nil)

func TestUJSetupFindsAnExistingFolderOfDailyNotes(t *testing.T) {
	var files []string
	for day := 1; day <= 30; day++ {
		files = append(files, fmt.Sprintf("Daily/%02d-11-2026.md", day))
	}
	files = append(files, "journal/2026-12-01.md", "Projects/garden.md", ".trash/2026-01-01.md", ".trash/2026-01-02.md", ".trash/2026-01-03.md", ".trash/2026-01-04.md")
	g, ok := Find(files, locale(map[string]string{"LANG": "en_US.UTF-8"}))
	if !ok || g != (Guess{Folder: "Daily", Format: "DD-MM-YYYY", Count: 30}) {
		t.Fatalf("Find = %+v, %v", g, ok)
	}
}

func TestUJSetupAmbiguousDayMonthFollowsTheLocaleAndOffersTheOther(t *testing.T) {
	ambiguous := []string{"Log/12-01-2026.md", "Log/12-02-2026.md", "Log/12-03-2026.md", "Log/12-04-2026.md"}
	cases := []struct {
		env         map[string]string
		want, other string
	}{
		{map[string]string{"LANG": "en_US.UTF-8"}, "MM-DD-YYYY", "DD-MM-YYYY"},
		{map[string]string{"LANG": "en_GB.UTF-8"}, "DD-MM-YYYY", "MM-DD-YYYY"},
		{map[string]string{"LANG": "de_DE.UTF-8"}, "DD-MM-YYYY", "MM-DD-YYYY"},
		{map[string]string{"LANG": "en_GB.UTF-8", "LC_TIME": "en_US.UTF-8"}, "MM-DD-YYYY", "DD-MM-YYYY"},
		{map[string]string{"LC_ALL": "fr_FR.UTF-8", "LC_TIME": "en_US.UTF-8"}, "DD-MM-YYYY", "MM-DD-YYYY"},
		{map[string]string{"LANG": "C.UTF-8"}, "DD-MM-YYYY", "MM-DD-YYYY"},
		{nil, "DD-MM-YYYY", "MM-DD-YYYY"},
	}
	for _, c := range cases {
		g, ok := Find(ambiguous, locale(c.env))
		if !ok || g.Folder != "Log" || g.Format != c.want || g.Other != c.other || g.Count != 4 {
			t.Errorf("%v: Find = %+v, %v; want %s with %s offered", c.env, g, ok, c.want, c.other)
		}
	}
}

func TestUJSetupOneUnambiguousNoteSettlesTheOrder(t *testing.T) {
	us := locale(map[string]string{"LANG": "en_US.UTF-8"})
	g, ok := Find([]string{"Log/01-02-2026.md", "Log/03-04-2026.md", "Log/25-06-2026.md"}, us)
	if !ok || g.Format != "DD-MM-YYYY" || g.Other != "" {
		t.Fatalf("a 25th of June should settle day-first even in a US locale: %+v, %v", g, ok)
	}
	g, ok = Find([]string{"Log/01-13-2026.md", "Log/03-14-2026.md", "Log/05-06-2026.md"}, noLocale)
	if !ok || g.Format != "MM-DD-YYYY" || g.Other != "" {
		t.Fatalf("month-first notes were not recognised: %+v, %v", g, ok)
	}
	g, ok = Find([]string{"2026-12-01.md", "2026-12-02.md", "2026-12-03.md"}, us)
	if !ok || g.Format != "YYYY-MM-DD" || g.Other != "" {
		t.Fatalf("year-first notes are never ambiguous: %+v, %v", g, ok)
	}
}

func TestUJSetupTooFewDatedNotesAreNotAGuess(t *testing.T) {
	if g, ok := Find([]string{"2026-12-01.md", "2026-12-02.md", "notes.md"}, noLocale); ok {
		t.Fatalf("two notes became a guess: %+v", g)
	}
	if g, ok := Find([]string{"2026-12-01.md", "2026-12-02.md", "2026-12-03.md"}, noLocale); !ok || g.Folder != "" {
		t.Fatalf("notes at the top were missed: %+v", g)
	}
}
