package spell

import "testing"

func BenchmarkLoad(b *testing.B) {
	spec := registry[EnUS]
	b.ReportAllocs()
	for b.Loop() {

		freqText, err := readData(spec.freq)
		if err != nil {
			b.Fatal(err)
		}
		var freq []string
		eachLine(freqText, func(l string) { freq = append(freq, l) })
		for _, stem := range spec.lists {
			text, err := readData(stem)
			if err != nil {
				b.Fatal(err)
			}
			buildList(text, freq)
		}
	}
}

func BenchmarkCheck(b *testing.B) {
	c := newChecker(b, EnUS)
	c.AddWord("mdoffice")
	for _, bc := range []struct{ name, word string }{
		{"lower", "necessary"},
		{"capitalized", "Necessary"},
		{"unicode", "café"},
		{"possessive", "Anna's"},
		{"hyphenated", "well-known"},
		{"misspelled", "neccessary"},
		{"user", "mdoffice"},
	} {
		b.Run(bc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				c.Check(bc.word)
			}
		})
	}
}

func BenchmarkCheckLine(b *testing.B) {
	c := newChecker(b, EnUS)
	line := "The quick brown fox jumps over the lazy dog, and it's a well-known sentance (see https://example.com/pangram) used by typographers."
	b.SetBytes(int64(len(line)))
	b.ReportAllocs()
	for b.Loop() {
		c.CheckLine(line, nil)
	}
}

func BenchmarkSuggest(b *testing.B) {
	c := newChecker(b, EnUS)
	for _, w := range []string{"teh", "wich", "recieve", "definately", "maintainance"} {
		b.Run(w, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				c.Suggest(w, 5)
			}
		})
	}
}
