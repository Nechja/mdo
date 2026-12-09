package spell

import (
	"slices"
	"testing"
)

func TestQA5EverydayEdgeTokens(t *testing.T) {
	c := newChecker(t, EnUS)
	cases := []struct {
		text string
		want []string
	}{
		{"I’m sure you’re right, it’s five o’clock and y’all agree", nil},
		{"don’t won’t can’t shouldn’t", nil},
		{"Bob’s and James’ bowls and the dogs’ bowls", nil},
		{"wrod’s and Wrod's", []string{"wrod", "Wrod"}},
		{"rock’n’roll, rock'n'roll and fish ’n’ chips, fish'n'chips", nil},
		{"rock’n and cat'd and rokc'n'roll", []string{"rock’n", "cat'd", "rokc'n'roll"}},
		{"'hello' and ‘quoted’ words", nil},
		{"1st 2nd 3rd 4th 11th 12th 13th 21st 22nd 101st 111th 112th 1990s", nil},
		{"21th 2st 3nd", []string{"21th", "2st", "3nd"}},
		{"1,000 3.14 -5 50% $20 €5 4x4 v1.2.3 0x1F", nil},
		{"TEH QUIKC NASA GPUs", nil},
		{"well-knwn speling-bee self-esteem twenty-one state-of-the-art", []string{"knwn", "speling"}},
		{"mail jane+tag@exmaple.co.uk or j.doe-x@exmaple.org today", nil},
		{"see https://exmaple.com/pathh. Then exmaple.com/pth and www.exmaple.com.", nil},
		{"/home/usr/fle.md and ./a/bb and C:\\Prgram\\x", nil},
		{"C++ and a+b and thne", []string{"thne"}},
		{"naïve café résumé façade fiancée", nil},
		{"résumme", []string{"résumme"}},
	}
	for _, tt := range cases {
		var got []string
		for _, m := range c.CheckLine(tt.text, nil) {
			if tt.text[m.Start:m.End] != m.Word {
				t.Errorf("%q: range %d..%d is not %q", tt.text, m.Start, m.End, m.Word)
			}
			got = append(got, m.Word)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("CheckLine(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestQA5StraightAndCurlyApostrophesAgree(t *testing.T) {
	c := newChecker(t, EnUS)
	for _, pair := range [][2]string{{"don't", "don’t"}, {"it's", "it’s"}, {"dogs'", "dogs’"}, {"teh's", "teh’s"}, {"o'clock", "o’clock"}} {
		if c.Check(pair[0]) != c.Check(pair[1]) {
			t.Errorf("%q and %q disagree", pair[0], pair[1])
		}
	}
}
