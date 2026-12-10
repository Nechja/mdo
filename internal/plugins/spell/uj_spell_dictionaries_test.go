package spell

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/buffer"
	corespell "mdoffice/internal/core/spell"
)

func TestUJSpellFindsTheClosestSystemDictionaryForTheLanguage(t *testing.T) {
	aff := "SET UTF-8\nSFX S Y 1\nSFX S 0 s .\n"
	fsys := memfs.FromMap(map[string]string{
		"/a/nl_BE.aff": aff, "/a/nl_BE.dic": "1\nfiets/S\n",
		"/b/es.aff": aff, "/b/es.dic": "1\ncasa/S\n",
		"/b/es_MX.aff": aff, "/b/es_MX.dic": "1\ncarro/S\n",
		"/c/it_IT.aff": "SET UTF-8\nFLAG mystery\n", "/c/it_IT.dic": "1\nlibro\n",
	})
	if found, err := loadSystemDictionary(fsys, []string{"/missing", "/a"}, "nl_NL"); err != nil || found.file != "/a/nl_BE.dic" {
		t.Fatalf("Dutch: %+v %v", found, err)
	}
	if found, err := loadSystemDictionary(fsys, []string{"/b"}, "es_ES"); err != nil || found.file != "/b/es.dic" {
		t.Fatalf("Spanish: %+v %v", found, err)
	}
	c, err := corespell.New("es_ES")
	if err != nil || c.Wait() != nil {
		t.Fatal(err)
	}
	if got := c.CheckLine("casas carros", nil); len(got) != 1 || got[0].Word != "carros" {
		t.Fatalf("Spanish words flagged: %+v", got)
	}
	_, err = loadSystemDictionary(fsys, []string{"/c"}, "it_IT")
	if err == nil || !strings.Contains(err.Error(), "it_IT.dic") || !strings.Contains(err.Error(), "can't read") {
		t.Fatalf("Italian refusal: %v", err)
	}
	if _, err := loadSystemDictionary(fsys, []string{"/a", "/b"}, "pt_PT"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Portuguese: %v", err)
	}
}

func TestUJSpellNoteFrontMatterSwitches(t *testing.T) {
	for text, want := range map[string]map[string]string{
		"---\ntitle: Brief\nspellcheck: false\nlang: \"de\"\n---\nHallo\n": {"title": "Brief", "spellcheck": "false", "lang": "de"},
		"---\nSpelling: off\n  lang: nl\n---\n":                            {"spelling": "off"},
		"---\nspellcheck: false\n":                                         {},
		"# Titel\nspellcheck: false\n":                                     {},
	} {
		b := buffer.NewFromBytes([]byte(text), buffer.Options{})
		got := frontMatter(b)
		if len(got) != len(want) {
			t.Errorf("%q: %v", text, got)
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%q: %s = %q, want %q", text, k, got[k], v)
			}
		}
	}
	for _, v := range []string{"false", "No", "OFF"} {
		if !switchedOff(v) {
			t.Errorf("%q should switch spelling off", v)
		}
	}
	if switchedOff("true") || switchedOff("") {
		t.Error("only an explicit no switches spelling off")
	}
}
