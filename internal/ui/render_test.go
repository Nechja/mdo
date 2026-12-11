package ui

import (
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

func TestMonochromeMarksEveryHighlightInEveryTheme(t *testing.T) {
	for _, th := range theme.Builtins() {
		surfaces, highlights := highlightBackgrounds(th)
		var _ []draw.Color = surfaces
		marks := monochromeMarks(th, highlights)
		for _, role := range append(append([]theme.Role(nil), reversedHighlightRoles...), underlinedHighlightRoles...) {
			bg := draw.FromThemeColor(th.Style(role).BG)
			if _, ok := marks[bg]; !ok {
				t.Errorf("%s: %v background %v is a plain surface colour, so it has no mark without colour", th.ID, role, bg)
			}
		}
		match := marks[draw.FromThemeColor(th.Style(theme.FindMatch).BG)]
		active := marks[draw.FromThemeColor(th.Style(theme.FindMatchActive).BG)]
		if match.Underline == draw.UnderlineNone || match.Attr&draw.Reverse != 0 {
			t.Errorf("%s: find matches are marked %+v, want underline without reverse", th.ID, match)
		}
		if active.Attr&draw.Reverse == 0 {
			t.Errorf("%s: the active find match is marked %+v, want reverse", th.ID, active)
		}
	}
}
