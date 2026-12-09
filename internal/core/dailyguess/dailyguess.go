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

var Formats = []string{"YYYY-MM-DD", "DD-MM-YYYY", "MM-DD-YYYY", "YYYY_MM_DD", "DD.MM.YYYY", "YYYY.MM.DD", "DD_MM_YYYY", "YYYYMMDD"}

type Guess struct {
	Folder string
	Format string
	Count  int
}

func Find(files []string) (Guess, bool) {
	counts := map[[2]string]int{}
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
			if Matches(name, format) {
				counts[[2]string{dir, format}]++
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
	return best, best.Count >= MinNotes
}

func Matches(name, format string) bool {
	_, err := time.Parse(datefmt.Layout(format), name)
	return err == nil
}

func hidden(dir string) bool {
	for _, part := range strings.Split(dir, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}
