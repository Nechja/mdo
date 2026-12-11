package spell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func loadedFromDisk(t *testing.T, lang Language, aff, dic string) *Checker {
	t.Helper()
	dir := t.TempDir()
	affFile, dicFile := filepath.Join(dir, string(lang)+".aff"), filepath.Join(dir, string(lang)+".dic")
	if err := os.WriteFile(affFile, []byte(aff), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dicFile, []byte(dic), 0o600); err != nil {
		t.Fatal(err)
	}
	affData, err := os.ReadFile(affFile)
	if err != nil {
		t.Fatal(err)
	}
	dicData, err := os.ReadFile(dicFile)
	if err != nil {
		t.Fatal(err)
	}
	return loaded(t, lang, string(affData), string(dicData))
}

func TestUJSpellHunspellCompoundFlagJoinsWords(t *testing.T) {
	aff := "SET UTF-8\nCOMPOUNDFLAG Z\nCOMPOUNDMIN 3\nONLYINCOMPOUND O\nSFX N Y 1\nSFX N 0 en .\n"
	dic := "6\nHaus/Z\nTür/ZN\nSchlüssel/Z\nAuto\nab/Z\nfugen/OZ\n"
	c := loadedFromDisk(t, "zz_DE_compound", aff, dic)
	expectFlags(t, c, "Haustür Haustüren Hausschlüssel Haustürschlüssel")
	expectFlags(t, c, "Autotür Hausab fugen Hausfugen Hausfugentür", "Autotür", "Hausab", "fugen")
}

func TestUJSpellHunspellCompoundBeginAndEndFlags(t *testing.T) {
	aff := "SET UTF-8\nCOMPOUNDBEGIN B\nCOMPOUNDMIDDLE M\nCOMPOUNDEND E\n"
	dic := "3\nbrot/B\nback/BM\nofen/E\n"
	c := loadedFromDisk(t, "zz_DE_ends", aff, dic)
	expectFlags(t, c, "brotofen brotbackofen backofen ofenbrot ofenback", "ofenbrot", "ofenback")
}

func TestUJSpellHunspellCompoundRules(t *testing.T) {
	aff := "SET UTF-8\nONLYINCOMPOUND x\nCOMPOUNDMIN 2\nCOMPOUNDRULE 2\nCOMPOUNDRULE ab*c\nCOMPOUNDRULE ad?\n"
	dic := "5\nsonne/a\nblumen/b\nfeld/c\nweg/dx\nwiese/b\n"
	c := loadedFromDisk(t, "zz_DE_rules", aff, dic)
	expectFlags(t, c, "sonnefeld sonneblumenfeld sonneblumenwiesefeld sonneweg")
	expectFlags(t, c, "weg sonneblumen feldsonne sonnewegweg", "weg", "sonneblumen", "feldsonne", "sonnewegweg")

	long := "SET UTF-8\nFLAG long\nCOMPOUNDMIN 2\nCOMPOUNDRULE 1\nCOMPOUNDRULE (Aa)(Bb)*(Cc)\n"
	cl := loadedFromDisk(t, "zz_XX_rules", long, "3\nkopf/Aa\nmitte/Bb\nende/Cc\n")
	expectFlags(t, cl, "kopfende kopfmittemitteende endekopf", "endekopf")
}

func TestUJSpellHunspellAbbreviationsKeepTheirPeriod(t *testing.T) {
	aff := "SET UTF-8\n"
	dic := "3\nusw.\nDr.\nhaus\n"
	c := loadedFromDisk(t, "zz_DE_abbr", aff, dic)
	expectFlags(t, c, "Haus usw. und Dr. Haus", "und")
	expectFlags(t, c, "usw ohne Punkt", "usw", "ohne", "Punkt")
}

func TestUJSpellHunspellNeverSuggestsTheSameWord(t *testing.T) {
	aff := "SET UTF-8\nCOMPOUNDFLAG Z\nONLYINCOMPOUND O\n"
	dic := "4\nhaus/Z\nfugen/O\nfuge\nbaum\n"
	c := loadedFromDisk(t, "zz_DE_same", aff, dic)
	for _, word := range []string{"fugen", "Fugen", "usw", "haus-fugen"} {
		for _, s := range c.Suggest(word, 8) {
			if s == word || normalize(s) == normalize(word) {
				t.Errorf("%q suggested itself", word)
			}
		}
	}
}

func TestUJSpellEverydayEnglishWordsOnlyForEnglishDictionaries(t *testing.T) {
	words := strings.Fields(everydayWords)
	if len(words) == 0 {
		t.Fatal("no everyday words")
	}
	word := words[0]
	aff := "SET UTF-8\n"
	de := loadedFromDisk(t, "zz_DE_everyday", aff, "1\nhaus\n")
	if !slices.Contains(flagged(de, word), word) {
		t.Error("a German dictionary accepted an English everyday word")
	}
	en := loadedFromDisk(t, "en_ZZ", aff, "1\nhouse\n")
	if len(flagged(en, word)) != 0 {
		t.Error("an English dictionary flagged an everyday word")
	}
}
