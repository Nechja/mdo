package mdlink

import (
	"strings"
	"testing"
)

func TestInertAtCoversCodeMathAndComments(t *testing.T) {
	for _, tt := range []struct {
		line  string
		word  string
		inert bool
	}{
		{"plain compost here", "compost", false},
		{"in `compost` code", "compost", true},
		{"math $compost^2$ here", "compost", true},
		{"display $$compost$$ here", "compost", true},
		{"costs $5 and compost $10", "compost", false},
		{"a $ compost $ b", "compost", false},
		{`escaped \$compost$`, "compost", false},
		{"<!-- compost --> after", "compost", true},
		{"<!-- a --> compost", "compost", false},
		{"<!-- unterminated compost", "compost", true},
		{"%%compost%% x", "compost", true},
		{"%%a%% compost", "compost", false},
	} {
		pos := strings.Index(tt.line, tt.word)
		if got := InertAt(tt.line, pos); got != tt.inert {
			t.Errorf("InertAt(%q, %d) = %v, want %v", tt.line, pos, got, tt.inert)
		}
	}
}

func TestInertLinesCoverFencesAndCommentBlocks(t *testing.T) {
	text := "a\n```\nb\n```\nc\n<!--\nd\ne -->\nf\n"
	got := InertLines(text)
	for line, want := range []bool{false, true, true, true, false, false, true, true, false} {
		if got[line] != want {
			t.Errorf("line %d inert = %v, want %v", line, got[line], want)
		}
	}
}
