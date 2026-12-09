package widget

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func WrapText(s string, width int) []string {
	width = max(1, width)
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	var lines []string
	for _, paragraph := range strings.Split(s, "\n") {
		lines = append(lines, wrapParagraph(paragraph, width)...)
	}
	return lines
}

type wrapper struct {
	width int
	lines []string
	line  strings.Builder
	lineW int
	gapW  int
}

func wrapParagraph(s string, width int) []string {
	w := &wrapper{width: width}
	wordStart, wordW := -1, 0
	endWord := func(end int) {
		if wordStart >= 0 {
			w.addWord(s[wordStart:end], wordW)
			wordStart, wordW = -1, 0
		}
	}
	buffer.EachCluster(s, func(start, end, cw int) bool {
		switch {
		case isSpaceCluster(s[start:end]):
			endWord(start)
			w.gapW++
		case cw >= 2:
			endWord(start)
			w.addWord(s[start:end], cw)
		default:
			if wordStart < 0 {
				wordStart = start
			}
			wordW += cw
		}
		return true
	})
	endWord(len(s))
	if w.lineW > 0 || len(w.lines) == 0 {
		w.flush()
	}
	return w.lines
}

func isSpaceCluster(cluster string) bool {
	r, _ := utf8.DecodeRuneInString(cluster)
	return unicode.IsSpace(r)
}

func (w *wrapper) flush() {
	w.lines = append(w.lines, w.line.String())
	w.line.Reset()
	w.lineW, w.gapW = 0, 0
}

func (w *wrapper) addWord(word string, wordW int) {
	if w.lineW > 0 && w.lineW+w.gapW+wordW > w.width {
		w.flush()
	}
	if w.gapW+wordW > w.width {
		w.gapW = 0
	}
	if w.gapW > 0 {
		w.line.WriteString(strings.Repeat(" ", w.gapW))
		w.lineW += w.gapW
		w.gapW = 0
	}
	if wordW <= w.width-w.lineW {
		w.line.WriteString(word)
		w.lineW += wordW
		return
	}
	pieces := pathPieces(word)
	if len(pieces) == 1 {
		w.breakWord(word)
		return
	}
	for _, piece := range pieces {
		pw := draw.TextWidth(piece)
		if w.lineW > 0 && w.lineW+pw > w.width {
			w.flush()
		}
		if pw <= w.width-w.lineW {
			w.line.WriteString(piece)
			w.lineW += pw
			continue
		}
		w.breakWord(piece)
	}
}

func (w *wrapper) breakWord(word string) {
	buffer.EachCluster(word, func(start, end, cw int) bool {
		if w.lineW > 0 && w.lineW+cw > w.width {
			w.flush()
		}
		w.line.WriteString(word[start:end])
		w.lineW += cw
		return true
	})
}

func pathPieces(word string) []string {
	var pieces []string
	for len(word) > 0 {
		i := strings.IndexAny(word, "/\\")
		if i < 0 || i == len(word)-1 {
			pieces = append(pieces, word)
			break
		}
		pieces = append(pieces, word[:i+1])
		word = word[i+1:]
	}
	return pieces
}

func endWithEllipsis(s string, width int, ellipsis string) string {
	budget := width - draw.TextWidth(ellipsis)
	cut, used := 0, 0
	buffer.EachCluster(s, func(_, end, cw int) bool {
		if used+cw > budget {
			return false
		}
		used += cw
		cut = end
		return true
	})
	return strings.TrimRight(s[:cut], " ") + ellipsis
}

func clampLines(lines []string, maxLines, width int, ellipsis string) []string {
	if len(lines) <= maxLines {
		return lines
	}
	if maxLines <= 0 {
		return nil
	}
	out := append([]string(nil), lines[:maxLines]...)
	out[maxLines-1] = endWithEllipsis(out[maxLines-1], width, ellipsis)
	return out
}

func widestLine(lines []string) int {
	w := 0
	for _, line := range lines {
		w = max(w, draw.TextWidth(line))
	}
	return w
}

func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return s[:i]
	}
	return s
}

func stripControl(s string, tabsToSpaces bool) string {
	clean := func(r rune) rune {
		switch {
		case r == '\t' && tabsToSpaces:
			return ' '
		case unicode.IsControl(r), r == utf8.RuneError:
			return -1
		}
		return r
	}
	return strings.Map(clean, s)
}

func singleLine(s string) string { return stripControl(firstLine(s), true) }

func hasCommandModifier(key string) bool {
	for _, prefix := range []string{"ctrl+", "alt+", "meta+", "super+", "hyper+"} {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func typedText(e plugin.KeyEvent) string {
	if e.Text == "" || hasCommandModifier(e.Key) {
		return ""
	}
	return stripControl(e.Text, false)
}

func typedLetter(e plugin.KeyEvent) (rune, bool) {
	text := typedText(e)
	r, size := utf8.DecodeRuneInString(text)
	if text == "" || size != len(text) || !(unicode.IsLetter(r) || unicode.IsDigit(r)) {
		return 0, false
	}
	return unicode.ToLower(r), true
}

func mnemonicOf(title string) (rune, bool) {
	for _, r := range title {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r), true
		}
	}
	return 0, false
}

func hasMnemonic(title string, letter rune) bool {
	r, ok := mnemonicOf(title)
	return ok && r == unicode.ToLower(letter)
}

func withFG(c draw.Canvas, role theme.Role, base draw.Style) draw.Style {
	st := base.Without(draw.Bold)
	if fg := c.Style(role).FG; fg.Set {
		st.FG = fg
	}
	return st
}

func mutedOn(c draw.Canvas, base draw.Style) draw.Style {
	return withFG(c, theme.TextMuted, base)
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return min(hi, max(lo, v))
}

func drawHighlighted(c draw.Canvas, x, y, maxWidth int, s string, positions []int, base, match draw.Style) int {
	if maxWidth <= 0 {
		return 0
	}
	ellipsis, budget := "", maxWidth
	if draw.TextWidth(s) > maxWidth {
		ellipsis = c.Icon(icons.Ellipsis)
		budget = maxWidth - draw.TextWidth(ellipsis)
		s = strings.TrimRight(draw.Truncate(s, budget, ""), " \t")
	}
	positions = sortedPositions(positions)
	used, next := 0, 0
	buffer.EachCluster(s, func(start, end, cw int) bool {
		if used+cw > budget {
			return false
		}
		for next < len(positions) && positions[next] < start {
			next++
		}
		st := base
		if next < len(positions) && positions[next] < end {
			st = match
		}
		c.TextMax(x+used, y, cw, s[start:end], st)
		used += cw
		return true
	})
	if ellipsis != "" {
		used += c.TextMax(x+used, y, maxWidth-used, ellipsis, base)
	}
	return used
}

func sortedPositions(positions []int) []int {
	if slices.IsSorted(positions) {
		return positions
	}
	sorted := slices.Clone(positions)
	slices.Sort(sorted)
	return sorted
}
