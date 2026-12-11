package settingsui

import (
	"strings"
	"testing"
)

func TestSearchMatchesHiddenKeywordsWithoutProse(t *testing.T) {
	d := &dialog{pages: []page{{title: pageFolder}, {title: pageGrammar}}}
	rowFor := func(key string) *row {
		f := fieldByKey(t, key)
		r := &row{kind: rowField, label: f.label, help: f.help, keywords: f.keywords, field: f}
		if f.page == pageGrammar {
			r.page = 1
		}
		return r
	}
	for _, key := range []string{historyEnabledKey, "grammar.provider", "grammar.base_url"} {
		r := rowFor(key)
		if strings.Contains(strings.ToLower(r.help), "privacy") {
			t.Errorf("%s help carries the search word: %q", key, r.help)
		}
		for _, query := range [][]string{{"privacy"}, {"local", "data"}} {
			if !d.matches(r, query) {
				t.Errorf("%v does not find %s", query, key)
			}
		}
	}
	plain := rowFor("editor.tab_width")
	for _, query := range [][]string{{"privacy"}, {"local", "data"}} {
		if d.matches(plain, query) {
			t.Errorf("%v finds %s", query, plain.field.key)
		}
	}
	if !d.matches(rowFor(historyEnabledKey), []string{"versions"}) || !d.matches(rowFor("grammar.provider"), []string{"server"}) {
		t.Error("history and AI keywords are not searched")
	}
}
