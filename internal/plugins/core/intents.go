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
	writingIntent     = []string{"file.new-from-template", "file.new"}
	spellIntent       = []string{"spell.check", "spell.toggle", "spell.language"}
	compareIntent     = []string{"compare.saved", "compare.previous", "compare.note", "git.compare-branch"}
	changesIntent     = []string{"compare.saved", "compare.previous", "git.compare-branch"}
	spreadsheetIntent = []string{"mathlines.new-document"}
	versionIntent     = []string{"compare.previous", "compare.saved"}
	restoreIntent     = []string{"compare.previous", "files.restore"}
	backupIntent      = []string{"git.back-up-now", "git.setup-backup", "git.auto-commit-now", "compare.previous", "git.turn-off-backup"}
	exportIntent      = []string{"export.open", "deck.export-pdf", "deck.export-html", "export.pdf", "export.html", "export.text"}
	slidesIntent      = []string{"deck.new-presentation-from-document", "deck.present"}
	pdfIntent         = []string{"export.pdf", "deck.export-pdf"}
	sortIntent        = []string{"mathlines.sort-ascending", "mathlines.sort-descending", "mdedit.table-sort-ascending", "mdedit.table-sort-descending"}
	totalIntent       = []string{"mathlines.insert-total-row", "mathlines.extend-total", "mathlines.new-document"}
	peopleIntent      = []string{"daily.tasks-by-person", "links.open-tasks"}
	taskIntent        = []string{"mdedit.toggle-task", "mdedit.task-list", "daily.carry-over", "daily.tasks-by-person"}
	conflictIntent    = []string{"git.conflict-resolve", "git.conflict-both", "git.conflict-current", "git.conflict-incoming", "git.commit-merge", "git.abort-merge"}
	mergingIntent     = []string{"git.conflict-both", "git.abort-merge", "git.commit-merge", "git.conflict-resolve"}
	dateFormatIntent  = []string{settingCommandPrefix + "date_format"}
)

var paletteIntents = map[string][]string{
	"template":       templateIntent,
	"templates":      templateIntent,
	"memo":           writingIntent,
	"letter":         writingIntent,
	"invoice":        templateIntent[:1],
	"agenda":         templateIntent[:1],
	"meeting":        templateIntent[:1],
	"minutes":        templateIntent[:1],
	"spell":          spellIntent,
	"spelling":       spellIntent,
	"compare":        compareIntent,
	"changes":        changesIntent,
	"budget":         spreadsheetIntent,
	"spreadsheet":    spreadsheetIntent,
	"sheet":          spreadsheetIntent,
	"table":          {"mathlines.new-document", "mdedit.insert-table"},
	"new row":        {"mdedit.table-row-below", "mathlines.insert-row-below"},
	"version":        versionIntent,
	"versions":       versionIntent,
	"history":        versionIntent,
	"older draft":    versionIntent,
	"last week":      versionIntent,
	"undo merge":     {"compare.previous", "editor.undo"},
	"undo delete":    restoreIntent,
	"restore":        restoreIntent,
	"backup":         backupIntent,
	"back up":        backupIntent,
	"export":         exportIntent,
	"pdf":            pdfIntent,
	"print":          pdfIntent,
	"search":         {"links.search"},
	"notes":          {"links.search", "file.new"},
	"exports folder": {"export.open-folder"},
	"title page":     {"export.compile"},
	"thesis":         {"export.compile"},
	"speaker notes":  {"deck.slide-element"},
	"slides":         slidesIntent,
	"deck":           slidesIntent,
	"timer":          {"deck.talk-length"},
	"sort":           sortIntent,
	"total":          totalIntent,
	"extend":         {"mathlines.extend-total"},
	"sum":            totalIntent,
	"people":         peopleIntent,
	"person":         peopleIntent,
	"who":            peopleIntent,
	"todo":           taskIntent,
	"todos":          taskIntent,
	"merge":          {"compare.note"},
	"conflict":       conflictIntent,
	"conflicts":      conflictIntent,
	"date format":    dateFormatIntent,
	"date formats":   dateFormatIntent,
}

var developerIntents = map[string][]string{
	"changes": append([]string{"git.open-changes"}, changesIntent...),
	"history": append([]string{"git.file-history", "git.log"}, versionIntent...),
	"log":     {"git.log", "git.file-history"},
	"search":  {"code.find-in-project", "code.search-project"},
}

type paletteContext struct {
	developer   bool
	merging     bool
	noTemplates bool
}

func (c paletteContext) intents(word string) ([]string, bool) {
	switch {
	case word == "merge" && c.merging:
		return mergingIntent, true
	case (word == "memo" || word == "letter") && c.noTemplates:
		return []string{"file.new", "file.new-from-template"}, true
	}
	if ids, ok := developerIntents[word]; ok && c.developer {
		return ids, true
	}
	ids, ok := paletteIntents[word]
	return ids, ok
}

func (c paletteContext) intendedCommands(query string, titles []string) []string {
	query = strings.Join(strings.Fields(strings.ToLower(query)), " ")
	if ids, ok := c.intents(query); ok {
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
	ids, _ := c.intents(words[0])
	return ids
}

func hasWord(title, word string) bool {
	return slices.Contains(strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), word)
}

func wordStarts(text string, terms []string) bool {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, term := range terms {
		if !slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, term) }) {
			return false
		}
	}
	return true
}
