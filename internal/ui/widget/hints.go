package widget

import (
	"strings"

	"mdoffice/internal/ui/draw"
)

const hintSeparator = " · "

func HintLines(hints []string, width, maxLines int) []string {
	var lines []string
	var line []string
	for _, hint := range hints {
		joined := strings.Join(append(line, hint), hintSeparator)
		if len(line) > 0 && draw.TextWidth(joined) > width {
			lines = append(lines, strings.Join(line, hintSeparator))
			line = nil
			if len(lines) == maxLines {
				return lines
			}
		}
		if len(line) == 0 && draw.TextWidth(hint) > width {
			continue
		}
		line = append(line, hint)
	}
	if len(line) > 0 && len(lines) < maxLines {
		lines = append(lines, strings.Join(line, hintSeparator))
	}
	return lines
}
