package config

import (
	"regexp"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

func TestThemeCommentNamesEveryBuiltinFamily(t *testing.T) {
	out, err := renderConfig(map[string]any{"theme": theme.DefaultID})
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	for _, word := range regexp.MustCompile(`[a-z][a-z-]*[a-z]`).FindAllString(string(out), -1) {
		named[word] = true
	}
	for _, th := range theme.Builtins() {
		family := strings.TrimSuffix(strings.TrimSuffix(th.Family, "-dark"), "-light")
		if !named[family] && !named[th.ID] {
			t.Errorf("the generated theme comment never names %s", th.ID)
		}
	}
}
