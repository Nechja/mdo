package deck

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/ports"
)

const (
	maxDeckScan     = 400
	maxDeckScanSize = 256 << 10
	deckFolderMin   = 2
)

var slidesWords = map[string]string{
	"en": "slides", "de": "Folien", "fr": "diapositives", "es": "diapositivas", "it": "diapositive", "pt": "slides", "nl": "slides",
}

var deckFolderNames = []string{
	"decks", "deck", "slides", "presentations", "talks",
	"folien", "präsentationen", "vorträge", "diapositivas", "presentaciones", "charlas",
	"diapositives", "présentations", "diapos", "presentazioni", "diapositive", "presentaties", "apresentações",
}

type deckScan struct {
	decks  []string
	folder string
}

func scanDecks(src ports.FS, root string, files []string, skip string) deckScan {
	var found deckScan
	counts := map[string]int{}
	folders := map[string]bool{}
	if entries, err := src.ReadDir(root); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				folders[filepath.Join(root, e.Name())] = true
			}
		}
	}
	read := 0
	for _, file := range files {
		if !filepath.IsAbs(file) {
			file = filepath.Join(root, file)
		}
		for dir := filepath.Dir(file); len(dir) > len(root); dir = filepath.Dir(dir) {
			folders[dir] = true
		}
		if file == skip || !vault.IsNote(file) || read >= maxDeckScan {
			continue
		}
		if info, err := src.Stat(file); err != nil || info.Size() > maxDeckScanSize {
			continue
		}
		data, err := src.ReadFile(file)
		if err != nil {
			continue
		}
		read++
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		if markdown.ClearlyDeck(lines, markdown.Slides(markdown.Lines(lines)), false) {
			found.decks = append(found.decks, file)
			counts[filepath.Dir(file)]++
		}
	}
	slices.Sort(found.decks)
	found.folder = namedDeckFolder(root, folders)
	if found.folder == "" {
		found.folder = busiestFolder(counts)
	}
	return found
}

func namedDeckFolder(root string, folders map[string]bool) string {
	var named []string
	for dir := range folders {
		if slices.Contains(deckFolderNames, strings.ToLower(filepath.Base(dir))) && !hiddenUnder(root, dir) {
			named = append(named, dir)
		}
	}
	slices.SortFunc(named, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, string(filepath.Separator)), strings.Count(b, string(filepath.Separator))), strings.Compare(a, b))
	})
	if len(named) == 0 {
		return ""
	}
	return named[0]
}

func hiddenUnder(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return true
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

func busiestFolder(counts map[string]int) string {
	best, most := "", deckFolderMin-1
	for dir, n := range counts {
		if n > most || n == most && best != "" && dir < best {
			best, most = dir, n
		}
	}
	return best
}
