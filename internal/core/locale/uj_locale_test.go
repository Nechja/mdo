package locale

import "testing"

func TestUJLocaleParsesLanguageAndTerritory(t *testing.T) {
	for in, want := range map[string]Locale{
		"fr_FR.UTF-8":      {"fr", "FR"},
		"de_AT@euro":       {"de", "AT"},
		"pt-BR":            {"pt", "BR"},
		"nl":               {"nl", ""},
		"C.UTF-8":          {},
		"POSIX":            {},
		"es_ES.ISO-8859-1": {"es", "ES"},
	} {
		if got := Parse(in); got != want {
			t.Errorf("%q: got %+v want %+v", in, got, want)
		}
	}
	env := map[string]string{"LC_TIME": "it_IT.UTF-8", "LC_MESSAGES": "en_US.UTF-8", "LANG": "de_DE.UTF-8"}
	if got := FromEnv(func(k string) string { return env[k] }, "LC_TIME"); got.Language != "it" {
		t.Fatalf("time locale: %+v", got)
	}
	if got := FromEnv(func(k string) string { return env[k] }, "LC_PAPER"); got.Language != "de" {
		t.Fatalf("fallback to LANG: %+v", got)
	}
}
