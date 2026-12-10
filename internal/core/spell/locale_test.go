package spell

import "testing"

func TestTheSpellingLanguageFollowsTheMostSpecificLocaleVariable(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want Language
	}{
		{map[string]string{"LANG": "en_GB.UTF-8"}, EnGB},
		{map[string]string{"LANG": "en_US.UTF-8"}, EnUS},
		{map[string]string{"LANG": "en_AU.utf8"}, EnGB},
		{map[string]string{"LANG": "en-gb"}, EnGB},
		{map[string]string{"LANG": "en_CA.UTF-8"}, En},
		{map[string]string{"LANG": "de_DE.UTF-8"}, Language("de_DE")},
		{map[string]string{"LANG": "C.UTF-8"}, En},
		{map[string]string{"LANG": "POSIX"}, En},
		{map[string]string{}, En},
		{map[string]string{"LANG": "en_US.UTF-8", "LC_ALL": "en_GB.UTF-8"}, EnGB},
		{map[string]string{"LANG": "en_GB.UTF-8", "LC_MESSAGES": "en_US.UTF-8"}, EnUS},
		{map[string]string{"LANG": "en_GB.UTF-8", "LC_ALL": "C"}, En},
		{map[string]string{"LANG": "en_IE.UTF-8@euro"}, EnGB},
	}
	for _, c := range cases {
		if got := LocaleLanguage(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%v: got %s, want %s", c.env, got, c.want)
		}
	}
}

func TestTheCommonEnglishDictionaryAcceptsBothSpellingsWhileEachVariantFlagsTheOther(t *testing.T) {
	text := "The colours and colors of my favourite organize."
	count := func(lang Language) int {
		c, err := New(lang)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Wait(); err != nil {
			t.Fatal(err)
		}
		return len(c.CheckLine(text, nil))
	}
	if n := count(En); n != 0 {
		t.Errorf("English (US and UK) flagged %d words", n)
	}
	if n := count(EnGB); n != 2 {
		t.Errorf("English (UK) flagged %d words, want colors and organize", n)
	}
	if n := count(EnUS); n != 2 {
		t.Errorf("English (US) flagged %d words, want colours and favourite", n)
	}
}
