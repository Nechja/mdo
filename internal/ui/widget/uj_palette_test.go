package widget

import (
	"testing"

	"mdoffice/internal/plugin"
)

func TestPickerExactLabelBeatsKeywordPadding(t *testing.T) {
	items := []plugin.PickItem{
		{Label: "Git: Open Changes in Tab"},
		{Label: "Git: Open Changes", FilterText: "Git: Open Changes diff compare"},
		{Label: "Git: Compare Branches", Boost: 16},
	}
	for query, want := range map[string]string{
		"Git: Open Changes": "Git: Open Changes",
		"open changes":      "Git: Open Changes",
		"open chan":         "Git: Open Changes",
		"diff":              "Git: Open Changes",
	} {
		p := NewPicker(plugin.PickOptions{Items: items}, nil)
		typeInto(p, query)
		if item, _ := p.HighlightedItem(); item.Label != want {
			t.Errorf("%q ranks %s first, want %q", query, labels(p.List().Rows()), want)
		}
	}
}
