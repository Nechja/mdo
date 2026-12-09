package spell

import (
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

func newChecker(t testing.TB, lang Language) *Checker {
	t.Helper()
	c, err := New(lang)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Wait(); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCheckCaseRules(t *testing.T) {
	c := newChecker(t, EnUS)
	c.SetOptions(Options{})
	tests := []struct {
		word string
		want bool
	}{
		{"house", true},
		{"House", true},
		{"HOUSE", true},
		{"hOuse", false},
		{"HOuse", false},
		{"housE", false},
		{"Paris", true},
		{"PARIS", true},
		{"paris", false},
		{"pARis", false},
		{"NASA", true},
		{"nasa", false},
		{"Nasa", false},
		{"McDonald", true},
		{"MCDONALD", true},
		{"Mcdonald", false},
		{"mcdonald", false},
		{"I'm", true},
		{"i'm", false},
		{"teh", false},
		{"Teh", false},
		{"TEH", false},

		{"don't", true},
		{"Don't", true},
		{"DON'T", true},
		{"don\u2019t", true},
		{"dont't", false},
		{"Anna's", true},
		{"anna's", false},
		{"ANNA'S", true},
		{"Anna\u2019s", true},
		{"dog's", true},
		{"dogs'", true},
		{"dogz'", false},
		{"teh's", false},
		{"'house'", true},

		{"well-known", true},
		{"Well-Known", true},
		{"well-knwon", false},
		{"twenty-one", true},
		{"non-trivial", true},
		{"co-author", true},
		{"author-co", false},
		{"x-ray", true},

		{"café", true},
		{"Café", true},
		{"CAFÉ", true},
		{"cafe\u0301", true},
		{"cafè", false},
		{"東京", true},
		{"привет", true},

		{"1st", true},
		{"22nd", true},
		{"113th", true},
		{"11th", true},
		{"22th", false},
		{"1nd", false},
		{"11st", false},
		{"2024", true},
		{"mp3", false},
		{"é", false},
		{"snake_case", false},
		{"camelCase", false},
		{"", true},
		{"--", true},
	}
	for _, tt := range tests {
		if got := c.Check(tt.word); got != tt.want {
			t.Errorf("strict Check(%q) = %v, want %v", tt.word, got, tt.want)
		}
	}
}

func TestCheckIgnoreOptions(t *testing.T) {
	c := newChecker(t, EnUS)
	tests := []struct {
		word string
		want bool
	}{
		{"XKCD", true},
		{"TEH", true},
		{"Teh", false},
		{"mp3", true},
		{"x86", true},
		{"22th", false},
		{"é", true},
		{"snake_case", true},
		{"_private", true},
		{"camelCase", true},
		{"PascalCase", true},
		{"parseHTTPResponse", true},
		{"HTTPServer", true},
		{"iPhone", true},

		{"pARis", false},
		{"hELLO", false},
		{"THe", false},
		{"teH", false},
		{"wOrld", false},
	}
	for _, tt := range tests {
		if got := c.Check(tt.word); got != tt.want {
			t.Errorf("default Check(%q) = %v, want %v", tt.word, got, tt.want)
		}
	}

	c.SetOptions(Options{IgnoreAllCaps: true})
	if !c.Check("XKCD") || c.Check("mp3") || c.Check("camelCase") || c.Check("é") {
		t.Error("options are not independent: only all-caps should be ignored")
	}
}

func TestCheckLine(t *testing.T) {
	c := newChecker(t, EnUS)
	tests := []struct {
		text string
		want []string
	}{
		{"The quick brown fox.", nil},
		{"The quikc brown fxo.", []string{"quikc", "fxo"}},
		{"Wait... what? Yes!", nil},
		{"\"Quoted\" (parenthesised) [bracketed] wrds", []string{"parenthesised", "wrds"}},
		{"It's the dogs' bowl; don\u2019t touch Anna\u2019s.", nil},
		{"'single quoted' and \u2018curly quoted\u2019 txt", []string{"txt"}},
		{"a well-known mispelled-word here", []string{"mispelled"}},
		{"em—dash and other–dash and double--hyphen", nil},
		{"non-trivial co-author re-read", nil},
		{"and/or his/her", nil},
		{"teh/or", []string{"teh"}},

		{"see https://exmaple.com/pathh?qery=valu&x=y for more", nil},
		{"[linky](https://exmaple.com/a_(b)) trailing wrod", []string{"linky", "wrod"}},
		{"<http://exmaple.com>, thne", []string{"thne"}},
		{"visit www.exmaple.com/pathh?qery=valu now", nil},
		{"mail jdoe@exmaple.com or mailto:jdoe@exmaple.com", nil},
		{"thanks @jdoee and @some-usr!", nil},
		{"open src/mainn.go, ./relatve/pth, ../upp, ~/hme/dir and /usrr/lcal", nil},
		{"C:\\Usrs\\nme is a path", nil},
		{"edit confg.yaml or .gitignre or README.md", nil},
		{"e.g. this, i.e. that, etc.", nil},
		{"colors #ffaacc #FFF #12345678 but #nothex", []string{"nothex"}},
		{"call std::vectr or pkg::fnc", nil},

		{"snake_case_nme camelCaseNme XMLHttpReqest v2 x86_64 3rd", nil},
		{"_emphasised_ and __bolded__ and *starred* wrds", []string{"emphasised", "bolded", "wrds"}},
		{"the 22th of May", []string{"22th"}},
		{"naïve café résumé façade", nil},
		{"résumme fàcadde", []string{"résumme", "fàcadde"}},
		{"日本語のテキスト and Ελληνικά with typpo", []string{"typpo"}},
		{"emoji 👍🏽 next to wrd👍", []string{"wrd"}},
		{"tab\tseparated\twrds", []string{"wrds"}},
		{"", nil},
	}
	for _, tt := range tests {
		var got []string
		for _, m := range c.CheckLine(tt.text, nil) {
			if tt.text[m.Start:m.End] != m.Word {
				t.Errorf("CheckLine(%q): range [%d,%d) is %q, not the reported %q", tt.text, m.Start, m.End, tt.text[m.Start:m.End], m.Word)
			}
			got = append(got, m.Word)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("CheckLine(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestCheckLineByteOffsets(t *testing.T) {
	c := newChecker(t, EnUS)
	text := "café ünïcödé wrd"
	got := c.CheckLine(text, nil)
	want := []Misspelling{
		{Start: 6, End: 17, Word: "ünïcödé"},
		{Start: 18, End: 21, Word: "wrd"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCheckLineSkipRanges(t *testing.T) {
	c := newChecker(t, EnUS)
	text := "aaaq `bbbq` cccq [[dddq eeeq]] fffq"
	at := func(s string) Range {
		i := strings.Index(text, s)
		return Range{i, i + len(s)}
	}
	words := func(skip ...Range) string {
		var out []string
		for _, m := range c.CheckLine(text, skip) {
			out = append(out, m.Word)
		}
		return strings.Join(out, " ")
	}
	if got := words(); got != "aaaq bbbq cccq dddq eeeq fffq" {
		t.Fatalf("baseline: %q", got)
	}
	if got := words(at("`bbbq`"), at("[[dddq eeeq]]")); got != "aaaq cccq fffq" {
		t.Errorf("sorted ranges: %q", got)
	}

	clip := Range{at("cccq").Start + 2, at("cccq").Start + 3}
	if got := words(at("[[dddq eeeq]]"), clip, at("dddq"), at("`bbbq`")); got != "aaaq fffq" {
		t.Errorf("unsorted overlapping ranges: %q", got)
	}

	if got := words(Range{0, at("fffq").Start}); got != "fffq" {
		t.Errorf("adjacent range: %q", got)
	}
}

func TestLanguageVariants(t *testing.T) {
	us, gb := newChecker(t, EnUS), newChecker(t, EnGB)
	for _, w := range []string{"color", "center", "organize", "traveled", "analyze"} {
		if !us.Check(w) {
			t.Errorf("en_US rejects %q", w)
		}
	}
	for _, w := range []string{"colour", "centre", "travelled", "analyse"} {
		if !gb.Check(w) {
			t.Errorf("en_GB rejects %q", w)
		}
	}
	for _, w := range []string{"colour", "centre", "analyse"} {
		if us.Check(w) {
			t.Errorf("en_US accepts %q", w)
		}
	}
	for _, w := range []string{"color", "center", "analyze"} {
		if gb.Check(w) {
			t.Errorf("en_GB accepts %q", w)
		}
	}
	if got := us.Suggest("colour", 1); !slices.Equal(got, []string{"color"}) {
		t.Errorf("en_US Suggest(colour) = %q", got)
	}
	if got := gb.Suggest("color", 1); !slices.Equal(got, []string{"colour"}) {
		t.Errorf("en_GB Suggest(color) = %q", got)
	}

	us.AddWord("mdoffice")
	if err := us.SetLanguage(EnGB); err != nil {
		t.Fatal(err)
	}
	if !us.Check("colour") || us.Check("color") || !us.Check("mdoffice") {
		t.Error("SetLanguage did not switch dictionaries while keeping user words")
	}
	if _, err := New("xx_XX"); err == nil {
		t.Error("New accepted an unknown language")
	}
	if err := us.SetLanguage("xx_XX"); err == nil || us.Language() != EnGB {
		t.Error("SetLanguage with an unknown language must fail and change nothing")
	}
}

func TestUserDictionary(t *testing.T) {
	c := newChecker(t, EnUS)
	c.SetOptions(Options{})

	if !c.AddWord("kubectl") || c.AddWord("kubectl") {
		t.Error("AddWord should report true once, then false for a duplicate")
	}
	for _, w := range []string{"kubectl", "Kubectl", "KUBECTL", "kubectl's"} {
		if !c.Check(w) {
			t.Errorf("lowercase user word should accept %q", w)
		}
	}
	if c.Check("kubeCtl") {
		t.Error("lowercase user word should not accept stray capitals")
	}

	c.AddWord("Nechja")
	c.AddWord("macOS")
	for w, want := range map[string]bool{
		"Nechja": true, "NECHJA": true, "nechja": false, "Nechja's": true,
		"macOS": true, "MACOS": true, "macos": false, "Macos": false,
	} {
		if got := c.Check(w); got != want {
			t.Errorf("Check(%q) = %v, want %v", w, got, want)
		}
	}

	c.AddWord("nechja")
	if !c.Check("nechja") {
		t.Error("adding the lowercase form should accept it")
	}
	if !c.RemoveWord("nechja") || c.RemoveWord("nechja") {
		t.Error("RemoveWord should report true once")
	}
	if c.Check("nechja") || !c.Check("Nechja") {
		t.Error("removing the lowercase form must leave the proper noun intact")
	}
	if c.RemoveWord("NECHJA") {
		t.Error("RemoveWord must be case-sensitive")
	}
	if c.RemoveWord("house") || !c.Check("house") {
		t.Error("built-in words cannot be removed")
	}

	c.AddWord("  ")
	c.AddWord("it\u2019ll-do")
	want := []string{"Nechja", "it'll-do", "kubectl", "macOS"}
	if got := c.Words(); !slices.Equal(got, want) {
		t.Errorf("Words() = %q, want %q", got, want)
	}

	c2 := newChecker(t, EnUS)
	c2.AddWord("stale")
	c2.AddWord("zzyzx")
	c2.Load(c.Words())
	if !slices.Equal(c2.Words(), want) || !c2.Check("Nechja") || c2.Check("nechja") || c2.Check("zzyzx") {
		t.Errorf("Load did not replace the dictionary faithfully: %q", c2.Words())
	}

	if got := c.Suggest("kubectll", 1); !slices.Equal(got, []string{"kubectl"}) {
		t.Errorf("user words should be suggested, got %q", got)
	}
	if got := c.Suggest("nechja", 1); !slices.Equal(got, []string{"Nechja"}) {
		t.Errorf("user proper noun should be suggested for its lowercase form, got %q", got)
	}
}

func TestIgnore(t *testing.T) {
	c := newChecker(t, EnUS)
	c.Ignore("frobnicate")
	if !c.Check("frobnicate") || !c.Check("Frobnicate") {
		t.Error("ignored word still flagged")
	}
	if len(c.CheckLine("we frobnicate the frobnicator", nil)) != 1 {
		t.Error("ignore should cover that word only")
	}
	if len(c.Words()) != 0 {
		t.Error("ignored words must not be persisted")
	}
	if got := c.Suggest("frobnicat", 3); slices.Contains(got, "frobnicate") {
		t.Error("ignored words are not vouched for and should not be suggested")
	}
	c.ClearIgnored()
	if c.Check("frobnicate") {
		t.Error("ClearIgnored did not clear")
	}
}

func TestRevisionTracksResultChanges(t *testing.T) {
	c := newChecker(t, EnUS)
	last := c.Revision()
	changed := func() bool {
		r := c.Revision()
		defer func() { last = r }()
		return r != last
	}
	steps := []struct {
		name string
		do   func()
		want bool
	}{
		{"add", func() { c.AddWord("zzyzx") }, true},
		{"add duplicate", func() { c.AddWord("zzyzx") }, false},
		{"check", func() { c.Check("zzyzx"); c.Suggest("teh", 3) }, false},
		{"remove", func() { c.RemoveWord("zzyzx") }, true},
		{"remove absent", func() { c.RemoveWord("zzyzx") }, false},
		{"ignore", func() { c.Ignore("zzyzx") }, true},
		{"clear", func() { c.ClearIgnored() }, true},
		{"same options", func() { c.SetOptions(DefaultOptions()) }, false},
		{"new options", func() { c.SetOptions(Options{}) }, true},
		{"same language", func() { c.SetLanguage(EnUS) }, false},
		{"new language", func() { c.SetLanguage(EnGB) }, true},
		{"load", func() { c.Load(nil) }, true},
	}
	for _, s := range steps {
		s.do()
		if got := changed(); got != s.want {
			t.Errorf("%s: revision changed = %v, want %v", s.name, got, s.want)
		}
	}
}

func TestConcurrentUse(t *testing.T) {

	c, err := New(EnGB)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				if !c.Check("house") || c.Check("hosue") {
					t.Error("built-in result changed under concurrency")
					return
				}
				c.Check("zzyzx")
				c.CheckLine("teh zzyzx Nechja is here", []Range{{0, 3}})
				c.Suggest("zzyzy", 3)
				c.Words()
				c.Ready()
			}
		}()
	}
	for i := 0; i < 300; i++ {
		c.AddWord("zzyzx")
		c.AddWord("Nechja")
		c.Ignore("qwfp")
		c.RemoveWord("zzyzx")
		c.Load([]string{"alpha", "zzyzx"})
		c.ClearIgnored()
		c.SetOptions(Options{IgnoreAllCaps: i%2 == 0})
		if i%50 == 0 {
			c.SetLanguage([]Language{EnUS, EnGB}[i/50%2])
		}
	}
	close(stop)
	wg.Wait()
}

func TestDataInvariants(t *testing.T) {

	for _, lang := range Languages() {
		c := newChecker(t, lang)
		d := c.handle.Load().get()
		ranked := 0
		for _, l := range d.lists {
			for i, w := range l.orig {
				if strings.ContainsAny(w, "- \t\r_") || w != normalize(w) {
					t.Fatalf("%s: entry %d is not a plain normalized word", lang, i)
				}
				if l.rank[i] != noRank {
					ranked++
				}
			}
		}
		if ranked < 5000 {
			t.Errorf("%s: only %d words carry a frequency rank", lang, ranked)
		}
	}
}
