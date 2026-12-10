package spell

import (
	"errors"
	"strings"
	"testing"
)

func loaded(t *testing.T, lang Language, aff, dic string) *Checker {
	t.Helper()
	if err := LoadHunspell(lang, []byte(aff), []byte(dic)); err != nil {
		t.Fatalf("%s: %v", lang, err)
	}
	c, err := New(lang)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Wait(); err != nil {
		t.Fatal(err)
	}
	return c
}

func flagged(c *Checker, line string) []string {
	var out []string
	for _, m := range c.CheckLine(line, nil) {
		out = append(out, m.Word)
	}
	return out
}

func expectFlags(t *testing.T, c *Checker, line string, want ...string) {
	t.Helper()
	if got := flagged(c, line); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("%q: flagged %q, want %q", line, got, want)
	}
}

func TestUJSpellHunspellSuffixesPrefixesAndCrossProducts(t *testing.T) {
	aff := "SET UTF-8\nTRY esianrtolcdugmphbyfvkwz\n\nSFX S Y 2\nSFX S 0 s [^s]\nSFX S 0 es s\n\nSFX E Y 1\nSFX E er é er\n\nPFX R Y 1\nPFX R 0 re .\n"
	dic := "5\nmaison/S\ncommencer/ER\nbas/S\nParis\nété\n"
	c := loaded(t, "zz_FR", aff, dic)
	expectFlags(t, c, "Les maisons de Paris sont commencées en été.", "Les", "de", "sont", "commencées", "en")
	expectFlags(t, c, "maison basses commencé recommencé recommencer", "basses")
	expectFlags(t, c, "paris Maisons MAISONS", "paris")
}

func TestUJSpellHunspellReadsLatin1LongNumericAndAliasedFlags(t *testing.T) {
	latin := []byte("SET ISO8859-1\nSFX N Y 1\nSFX N 0 n .\n")
	dic := []byte("2\nstra\xdfe/N\nM\xe4dchen\n")
	if err := LoadHunspell("zz_DE", latin, dic); err != nil {
		t.Fatal(err)
	}
	c, _ := New("zz_DE")
	_ = c.Wait()
	expectFlags(t, c, "Straßen Mädchen Madchen", "Madchen")

	long := "SET UTF-8\nFLAG long\nSFX Aa Y 1\nSFX Aa 0 s .\n"
	cl := loaded(t, "zz_ES", long, "2\ncasa/Aa\nperro/AaBb\n")
	expectFlags(t, cl, "casas perros gatos", "gatos")

	num := "SET UTF-8\nFLAG num\nSFX 101 Y 1\nSFX 101 0 en .\n"
	cn := loaded(t, "zz_NL", num, "2\nboek/101\nhuis/7,101\n")
	expectFlags(t, cn, "boeken huisen boekjes", "boekjes")

	alias := "SET UTF-8\nAF 2\nAF S\nAF SP\nSFX S Y 1\nSFX S 0 s .\nPFX P Y 1\nPFX P 0 un .\n"
	ca := loaded(t, "zz_EN", alias, "2\nknot/2\ntie/1\n")
	expectFlags(t, ca, "knots unknot unknots ties untie", "untie")
}

func TestUJSpellHunspellRefusesFormatsItCannotRead(t *testing.T) {
	for _, aff := range []string{"SET KOI8-R\n", "SET UTF-8\nFLAG weird\n", "SET UTF-8\nCOMPLEXPREFIXES\n"} {
		if err := LoadHunspell("zz_XX", []byte(aff), []byte("1\nslovo\n")); err == nil {
			t.Errorf("%q loaded", aff)
		}
	}
	if err := LoadHunspell("zz_XX", []byte("SET UTF-8\n"), []byte("0\n")); err == nil {
		t.Error("empty dictionary loaded")
	}
	if HasDictionary("zz_XX") {
		t.Error("a refused dictionary counts as present")
	}
	if _, err := New("it_IT"); !errors.Is(err, ErrNoDictionary) {
		t.Errorf("missing language: %v", err)
	}
}

func TestUJSpellLocaleNamesTheLanguageInsteadOfClaimingEnglish(t *testing.T) {
	for locale, want := range map[string]string{
		"fr_FR.UTF-8": "French", "de_AT.UTF-8": "German", "es_MX": "Spanish", "nl_BE.UTF-8@euro": "Dutch",
		"en_GB.UTF-8": "English (UK)", "C.UTF-8": "English (US and UK)",
	} {
		lang := LocaleLanguage(func(k string) string {
			if k == "LANG" {
				return locale
			}
			return ""
		})
		if got := LanguageName(lang); got != want {
			t.Errorf("%s: %q, want %q", locale, got, want)
		}
		if lang.English() != strings.HasPrefix(want, "English") {
			t.Errorf("%s: English() = %v", locale, lang.English())
		}
	}
}

func TestUJSpellHunspellIgnoresAByteOrderMark(t *testing.T) {
	bom := "\xef\xbb\xbf"
	c := loaded(t, "zz_PT", bom+"SET UTF-8\nSFX S Y 1\nSFX S 0 s .\n", bom+"1\ncriança/S\n")
	expectFlags(t, c, "crianças criancas", "criancas")
}
