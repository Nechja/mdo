package spell

import (
	"mdoffice/internal/core/markdown"
	corespell "mdoffice/internal/core/spell"
)

func Flagged(checker *corespell.Checker, lines []string) [][]corespell.Misspelling {
	st := &docState{}
	return st.sweepLines(lines, markdown.LanguageMarkdown, nil, 0, checker).issues
}
