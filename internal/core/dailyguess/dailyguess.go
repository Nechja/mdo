package dailyguess

import (
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/datefmt"
)

const MinNotes = 3

var Formats = []string{"YYYY-MM-DD", "DD-MM-YYYY", "MM-DD-YYYY", "YYYY_MM_DD", "DD.MM.YYYY", "YYYY.MM.DD", "DD_MM_YYYY", "YYYYMMDD",
	"D MMM YYYY", "D MMMM YYYY", "D. MMMM YYYY", "D. MMM YYYY", "DD MMM YYYY", "D [de] MMMM [de] YYYY",
	"MMM D YYYY", "MMMM D YYYY", "MMM D, YYYY", "MMMM D, YYYY"}

type Guess struct {
	Folder string
	Format string
	Other  string
	Count  int
}

func Find(files []string, getenv func(string) string) (Guess, bool) {
	language := datefmt.Language(getenv)
	counts := map[[2]string]int{}
	clear := map[[2]string]bool{}
	for _, file := range files {
		if !strings.HasSuffix(strings.ToLower(file), ".md") {
			continue
		}
		dir, name := path.Split(file)
		dir = strings.TrimSuffix(dir, "/")
		if hidden(dir) {
			continue
		}
		name = name[:len(name)-len(".md")]
		for _, format := range Formats {
			if MatchesIn(name, format, language) {
				counts[[2]string{dir, format}]++
				if swapped := swapDayMonth(format); swapped == format || strings.HasPrefix(format, "YYYY") || !MatchesIn(name, swapped, language) {
					clear[[2]string{dir, format}] = true
				}
			}
		}
	}
	dirs := map[string]bool{}
	for key := range counts {
		dirs[key[0]] = true
	}
	ordered := slices.Sorted(maps.Keys(dirs))
	var best Guess
	for _, format := range Formats {
		for _, dir := range ordered {
			if n := counts[[2]string{dir, format}]; n > best.Count {
				best = Guess{Folder: dir, Format: format, Count: n}
			}
		}
	}
	if twin := dayMonthSwapped(best.Format); twin != best.Format && counts[[2]string{best.Folder, twin}] == best.Count {
		best.Other = twin
		if MonthFirst(getenv) != strings.HasPrefix(best.Format, "MM") {
			best.Format, best.Other = twin, best.Format
		}
	}
	inLocaleOrder := language != "" && strings.HasPrefix(best.Format, "MM") == MonthFirst(getenv)
	return best, best.Count >= MinNotes || best.Count > 0 && (clear[[2]string{best.Folder, best.Format}] || inLocaleOrder)
}

func DayOf(name string, getenv func(string) string) (time.Time, string, bool) {
	language := datefmt.Language(getenv)
	monthFirst := MonthFirst(getenv)
	for _, format := range Formats {
		day, ok := datefmt.ParseIn(name, format, language, time.Local)
		if !ok {
			continue
		}
		if twin := dayMonthSwapped(format); twin != format && strings.HasPrefix(format, "MM") != monthFirst && MatchesIn(name, twin, language) {
			continue
		}
		return day, format, true
	}
	return time.Time{}, "", false
}

func swapDayMonth(format string) string {
	return strings.NewReplacer("DD", "MM", "MM", "DD").Replace(format)
}

func dayMonthSwapped(format string) string {
	swapped := swapDayMonth(format)
	if slices.Contains(Formats, swapped) {
		return swapped
	}
	return format
}

var monthFirstRegions = []string{"US", "PH", "FM", "MH", "PW"}

func MonthFirst(getenv func(string) string) bool {
	for _, key := range []string{"LC_ALL", "LC_TIME", "LANG"} {
		if value := getenv(key); value != "" {
			name, _, _ := strings.Cut(value, ".")
			name, _, _ = strings.Cut(name, "@")
			_, region, _ := strings.Cut(name, "_")
			return slices.Contains(monthFirstRegions, strings.ToUpper(region))
		}
	}
	return false
}

func Matches(name, format string) bool { return MatchesIn(name, format, "") }

func MatchesIn(name, format, language string) bool {
	_, ok := datefmt.ParseIn(name, format, language, time.UTC)
	return ok
}

func hidden(dir string) bool {
	for _, part := range strings.Split(dir, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}
