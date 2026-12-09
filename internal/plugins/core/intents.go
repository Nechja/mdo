package core

import (
	"slices"
	"strings"
	"unicode"
)

const (
	intentBonus     = 512
	intentStep      = 16
	intentMinPrefix = 4
)

var (
	templateIntent    = []string{"file.new-from-template", "file.save-as-template"}
	spellIntent       = []string{"spell.check", "spell.toggle", "spell.language"}
	compareIntent     = []string{"compare.saved", "compare.previous", "compare.note", "git.compare-branch"}
	changesIntent     = []string{"compare.saved", "compare.previous", "git.compare-branch"}
	spreadsheetIntent = []string{"mathlines.new-document"}
	versionIntent     = []string{"compare.previous", "compare.saved"}
	backupIntent      = []string{"git.back-up-now", "git.setup-backup", "git.auto-commit-now", "compare.previous", "git.turn-off-backup"}
	exportIntent      = []string{"deck.export", "deck.export-pdf", "deck.export-html", "export.open", "export.pdf", "export.html", "export.text"}
	pdfIntent         = []string{"deck.export-pdf", "export.pdf"}
)

var paletteIntents = map[string][]string{
	"template":    templateIntent,
	"templates":   templateIntent,
	"memo":        templateIntent[:1],
	"letter":      templateIntent[:1],
	"invoice":     templateIntent[:1],
	"spell":       spellIntent,
	"spelling":    spellIntent,
	"compare":     compareIntent,
	"changes":     changesIntent,
	"budget":      spreadsheetIntent,
	"spreadsheet": spreadsheetIntent,
	"sheet":       spreadsheetIntent,
	"table":       {"mathlines.new-document", "mdedit.insert-table"},
	"version":     versionIntent,
	"versions":    versionIntent,
	"history":     versionIntent,
	"backup":      backupIntent,
	"back up":     backupIntent,
	"export":      exportIntent,
	"pdf":         pdfIntent,
	"print":       pdfIntent,
	"search":      {"links.search"},
}

func intendedCommands(query string, titles []string) []string {
	query = strings.Join(strings.Fields(strings.ToLower(query)), " ")
	if ids, ok := paletteIntents[query]; ok {
		return ids
	}
	if len(query) < intentMinPrefix || slices.ContainsFunc(titles, func(title string) bool { return hasWord(title, query) }) {
		return nil
	}
	var words []string
	for word := range paletteIntents {
		if strings.HasPrefix(word, query) {
			words = append(words, word)
		}
	}
	if len(words) == 0 {
		return nil
	}
	slices.Sort(words)
	return paletteIntents[words[0]]
}

func hasWord(title, word string) bool {
	return slices.Contains(strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), word)
}
