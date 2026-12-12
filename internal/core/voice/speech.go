package voice

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	DefaultSummaryChars = 4000
	SummaryInstructions = "You are a concise voice assistant telling the user out loud what is on their mdoffice screen. " +
		"In one or two short spoken sentences, say what is open and what matters right now: active document, errors, prompts, or key content. " +
		"Be terse and plain, no flourishes, no markdown, no code blocks, no lists."
)

var (
	ansiPattern     = regexp.MustCompile(`\x1b(?:\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)
	markdownCleaner = strings.NewReplacer("**", "", "__", "", "~~", "", "`", "", "#", "")
)

func CleanForSpeech(text string) string {
	text = ansiPattern.ReplaceAllString(text, "")
	text = markdownCleaner.Replace(text)
	var lines []string
	for line := range strings.Lines(text) {
		cleaned := strings.TrimSpace(collapseSpaces(strings.Map(speakableRune, line)))
		if strings.IndexFunc(cleaned, isAlnum) >= 0 {
			lines = append(lines, cleaned)
		}
	}
	return strings.Join(lines, "\n")
}

func BuildScreenSummaryInput(screenText string, maxChars int) string {
	if maxChars <= 0 {
		maxChars = DefaultSummaryChars
	}
	text := CleanForSpeech(screenText)
	if len(text) <= maxChars {
		return text
	}
	text = text[len(text)-maxChars:]
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[i+1:]
	}
	return strings.TrimSpace(text)
}

func speakableRune(r rune) rune {
	switch {
	case r == '\n' || r == '\r':
		return -1
	case unicode.IsSpace(r):
		return ' '
	case r >= 0x2500 && r <= 0x259F:
		return ' '
	case r <= unicode.MaxASCII && unicode.IsPrint(r):
		return r
	case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsPunct(r):
		return r
	default:
		return -1
	}
}

func collapseSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if r == ' ' {
			if !prevSpace {
				b.WriteByte(' ')
			}
			prevSpace = true
			continue
		}
		prevSpace = false
		b.WriteRune(r)
	}
	return b.String()
}

func isAlnum(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}
