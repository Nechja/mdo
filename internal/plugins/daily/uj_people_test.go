package daily

import (
	"slices"
	"testing"
)

func TestUJPeopleMentionsTreatLinksAndAtNamesAlike(t *testing.T) {
	for text, want := range map[string][]string{
		"send draft to [[Ann]]":                 {"Ann"},
		"call @Ann about rent":                  {"Ann"},
		"ask [[people/Bob Smith|Bob]] and @ann": {"Bob Smith", "ann"},
		"mail me@example.com":                   nil,
		"[[Ann]] and @Ann":                      {"Ann"},
	} {
		if got := mentions(text); !slices.Equal(got, want) {
			t.Errorf("mentions(%q) = %q, want %q", text, got, want)
		}
	}
}
