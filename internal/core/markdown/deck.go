package markdown

import "strings"

const deckSlides = 3

func ClearlyDeck(lines []string, slides []Slide, presented bool) bool {
	if presented || DeckOptIn(lines) {
		return true
	}
	if len(slides) < deckSlides {
		return false
	}
	for _, s := range slides {
		if s.Title == "" {
			return false
		}
	}
	return true
}

func DeckOptIn(lines []string) bool {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return false
	}
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || trimmed == "..." {
			return false
		}
		if line != strings.TrimLeft(line, " \t") {
			continue
		}
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "deck", "marp":
			switch strings.ToLower(strings.Trim(strings.TrimSpace(value), `"'`)) {
			case "false", "no", "off":
			default:
				return true
			}
		}
	}
	return false
}
