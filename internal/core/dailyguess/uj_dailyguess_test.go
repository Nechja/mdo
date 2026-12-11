package dailyguess

import (
	"fmt"
	"testing"
	"time"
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

func TestUJSetupOneNoteIsEnoughWhenItsReadingIsClear(t *testing.T) {
	if g, ok := Find([]string{"2026-12-01.md", "notes.md"}, noLocale); !ok || g.Folder != "" || g.Format != "YYYY-MM-DD" || g.Count != 1 {
		t.Fatalf("one year-first note was not a guess: %+v, %v", g, ok)
	}
	if g, ok := Find([]string{"Log/25.06.2026.md"}, noLocale); !ok || g.Format != "DD.MM.YYYY" {
		t.Fatalf("one note past the 12th was not a guess: %+v, %v", g, ok)
	}
	if g, ok := Find([]string{"Log/05.06.2026.md"}, noLocale); ok {
		t.Fatalf("one ambiguous note with no language became a guess: %+v", g)
	}
	if g, ok := Find([]string{"Log/05.06.2026.md"}, locale(map[string]string{"LANG": "de_DE.UTF-8"})); !ok || g.Format != "DD.MM.YYYY" {
		t.Fatalf("one note read in the locale's order was not a guess: %+v, %v", g, ok)
	}
	if g, ok := Find([]string{"Log/05.06.2026.md"}, locale(map[string]string{"LANG": "en_US.UTF-8"})); ok {
		t.Fatalf("one day-first note was guessed in a month-first locale: %+v", g)
	}
	if g, ok := Find([]string{"Log/05-06-2026.md"}, locale(map[string]string{"LANG": "en_US.UTF-8"})); !ok || g.Format != "MM-DD-YYYY" {
		t.Fatalf("one note read in the US order was not a guess: %+v, %v", g, ok)
	}
	if g, ok := Find([]string{"notes.md", "2026 plan.md"}, noLocale); ok {
		t.Fatalf("undated notes became a guess: %+v", g)
	}
}

func TestUJSetupFindsMonthWordNamesInTheLocaleLanguageAndEnglish(t *testing.T) {
	for _, tc := range []struct {
		env    string
		files  []string
		folder string
		format string
	}{
		{"es_MX.UTF-8", []string{"Diario/8 dic 2026.md", "Recetas/pan.md"}, "Diario", "D MMM YYYY"},
		{"es_ES.UTF-8", []string{"bitácora/7 diciembre 2026.md", "bitácora/8 diciembre 2026.md"}, "bitácora", "D MMMM YYYY"},
		{"de_DE.UTF-8", []string{"Tagebuch/8. Dezember 2026.md", "Tagebuch/1. Mai 2026.md"}, "Tagebuch", "D. MMMM YYYY"},
		{"es_MX.UTF-8", []string{"log/Dec 8 2026.md", "log/Nov 30 2026.md"}, "log", "MMM D YYYY"},
		{"en_GB.UTF-8", []string{"Days/8 December 2026.md"}, "Days", "D MMMM YYYY"},
		{"fr_FR.UTF-8", []string{"Journal/8 déc. 2026.md", "Journal/30 nov. 2026.md"}, "Journal", "D MMM YYYY"},
	} {
		g, ok := Find(tc.files, locale(map[string]string{"LANG": tc.env}))
		if !ok || g.Folder != tc.folder || g.Format != tc.format {
			t.Errorf("%s %v: Find = %+v, %v", tc.env, tc.files, g, ok)
		}
	}
	if g, ok := Find([]string{"Tagebuch/8. Dezember 2026.md"}, locale(map[string]string{"LANG": "es_MX.UTF-8"})); ok {
		t.Errorf("German month names were read in a Spanish locale: %+v", g)
	}
}

func TestUJDayOfReadsAnyDailyName(t *testing.T) {
	es := locale(map[string]string{"LANG": "es_MX.UTF-8"})
	us := locale(map[string]string{"LANG": "en_US.UTF-8"})
	for _, tc := range []struct {
		name   string
		getenv func(string) string
		month  time.Month
		day    int
	}{
		{"9 dic 2026", es, time.December, 9},
		{"Dec 9 2026", es, time.December, 9},
		{"2026-12-09", es, time.December, 9},
		{"09-12-2026", es, time.December, 9},
		{"09-12-2026", us, time.September, 12},
		{"25-06-2026", us, time.June, 25},
	} {
		day, _, ok := DayOf(tc.name, tc.getenv)
		if !ok || day.Month() != tc.month || day.Day() != tc.day {
			t.Errorf("%q = %v, %v", tc.name, day, ok)
		}
	}
	if _, _, ok := DayOf("budget", es); ok {
		t.Error("budget read as a day")
	}
}
