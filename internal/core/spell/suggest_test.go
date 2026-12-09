package spell

import (
	"slices"
	"strings"
	"testing"
)

func TestSuggestFirst(t *testing.T) {
	c := newChecker(t, EnUS)
	tests := [][2]string{
		{"teh", "the"},
		{"hte", "the"},
		{"recieve", "receive"},
		{"definately", "definitely"},
		{"seperate", "separate"},
		{"wich", "which"},
		{"alot", "a lot"},
		{"thankyou", "thank you"},
		{"atleast", "at least"},
		{"infact", "in fact"},
		{"eachother", "each other"},
		{"occured", "occurred"},
		{"untill", "until"},
		{"wierd", "weird"},
		{"accomodate", "accommodate"},
		{"neccessary", "necessary"},
		{"begining", "beginning"},
		{"beleive", "believe"},
		{"calender", "calendar"},
		{"goverment", "government"},
		{"enviroment", "environment"},
		{"freind", "friend"},
		{"thier", "their"},
		{"adress", "address"},
		{"arguement", "argument"},
		{"buisness", "business"},
		{"comming", "coming"},
		{"diffrent", "different"},
		{"embarass", "embarrass"},
		{"existance", "existence"},
		{"foriegn", "foreign"},
		{"immediatly", "immediately"},
		{"independant", "independent"},
		{"knowlege", "knowledge"},
		{"mispell", "misspell"},
		{"noticable", "noticeable"},
		{"occassion", "occasion"},
		{"persistant", "persistent"},
		{"posession", "possession"},
		{"realy", "really"},
		{"refered", "referred"},
		{"succesful", "successful"},
		{"suprise", "surprise"},
		{"truely", "truly"},
		{"writting", "writing"},
		{"acheive", "achieve"},
		{"accross", "across"},
		{"tommorow", "tomorrow"},
		{"publically", "publicly"},
		{"becuase", "because"},
		{"taht", "that"},
		{"woudl", "would"},
		{"langauge", "language"},
		{"grammer", "grammar"},
		{"libary", "library"},
		{"peice", "piece"},
		{"neice", "niece"},
		{"febuary", "February"},
		{"wendsday", "Wednesday"},
		{"paris", "Paris"},
		{"dont", "don't"},
		{"doesnt", "doesn't"},
		{"im", "I'm"},
		{"thats", "that's"},
		{"22th", "22nd"},
		{"teh's", "the's"},
		{"well-knwon", "well-known"},
	}
	for _, tt := range tests {
		got := c.Suggest(tt[0], 3)
		if len(got) == 0 || got[0] != tt[1] {
			t.Errorf("Suggest(%q) = %q, want %q first", tt[0], got, tt[1])
		}
	}
}

func TestSuggestTopThree(t *testing.T) {
	c := newChecker(t, EnUS)
	tests := [][2]string{

		{"basicly", "basically"},
		{"probly", "probably"},
		{"happend", "happened"},
		{"helo", "hello"},
		{"sieze", "seize"},
		{"tounge", "tongue"},
		{"rember", "remember"},
		{"wether", "whether"},
		{"wether", "weather"},
		{"momento", "memento"},
		{"pasttime", "pastime"},
		{"underate", "underrate"},
		{"wich", "witch"},
	}
	for _, tt := range tests {
		if got := c.Suggest(tt[0], 3); !slices.Contains(got, tt[1]) {
			t.Errorf("Suggest(%q) = %q, want %q in the top three", tt[0], got, tt[1])
		}
	}

	got := c.Suggest("wich", 10)
	which, wick := slices.Index(got, "which"), slices.Index(got, "wick")
	if which != 0 || wick <= which {
		t.Errorf("Suggest(wich) = %q: want the common word first and well ahead of the rare one", got)
	}
}

func TestSuggestDistanceTiers(t *testing.T) {
	c := newChecker(t, EnUS)
	in := []rune("wich")
	var sc scratch
	seenTwo := false
	for _, s := range c.Suggest("wich", 40) {
		d := sc.distance(in, []rune(strings.ToLower(s)), 2)
		if d == 2 {
			seenTwo = true
		} else if seenTwo && d == 1 {
			t.Fatalf("one-edit suggestion %q is ranked after a two-edit one", s)
		}
	}
	if !seenTwo {
		t.Error("expected two-edit suggestions once one-edit ones run out")
	}

	for _, s := range c.Suggest("teh", 40) {
		if d := sc.distance([]rune("teh"), []rune(strings.ToLower(s)), 2); d > 1 {
			t.Errorf("short word got a two-edit suggestion %q", s)
		}
	}
}

func TestDistance(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"teh", "the", 1},
		{"abc", "abc", 0},
		{"abc", "abcd", 1},
		{"abcd", "abd", 1},
		{"abc", "axc", 1},
		{"abcd", "badc", 2},
		{"ca", "abc", 3},
		{"café", "cafe", 1},
		{"", "ab", 2},
		{"kitten", "sitting", 3},
	}
	var sc scratch
	for _, tt := range tests {
		for _, p := range [][2]string{{tt.a, tt.b}, {tt.b, tt.a}} {
			got := sc.distance([]rune(p[0]), []rune(p[1]), 2)
			if tt.want <= 2 && got != tt.want || tt.want > 2 && got <= 2 {
				t.Errorf("distance(%q, %q) = %d, want %d", p[0], p[1], got, tt.want)
			}
		}
	}
}

func TestSuggestPreservesCapitalization(t *testing.T) {
	c := newChecker(t, EnUS)
	tests := [][2]string{
		{"Recieve", "Receive"},
		{"RECIEVE", "RECEIVE"},
		{"TEH", "THE"},
		{"Teh", "The"},
		{"Alot", "A lot"},
		{"ALOT", "A LOT"},
		{"Dont", "Don't"},
		{"Febuary", "February"},
		{"febuary", "February"},
		{"FEBUARY", "FEBRUARY"},
		{"Freind's", "Friend's"},
		{"Im", "I'm"},
	}
	for _, tt := range tests {
		got := c.Suggest(tt[0], 3)
		if len(got) == 0 || got[0] != tt[1] {
			t.Errorf("Suggest(%q) = %q, want %q first", tt[0], got, tt[1])
		}
	}
}

func TestSuggestEdges(t *testing.T) {
	c := newChecker(t, EnUS)
	for _, w := range []string{"house", "House", "Paris", "don't", "well-known", "22nd", "", "q"} {
		if got := c.Suggest(w, 5); got != nil {
			t.Errorf("Suggest(%q) = %q, want nothing", w, got)
		}
	}
	if got := c.Suggest("teh", 0); got != nil {
		t.Errorf("n=0 returned %q", got)
	}
	got := c.Suggest("wich", 5)
	if len(got) != 5 {
		t.Fatalf("want exactly n suggestions when plenty exist, got %q", got)
	}
	for i, s := range got {
		if slices.Contains(got[:i], s) {
			t.Errorf("duplicate suggestion %q in %q", s, got)
		}
		if s != "wich" && !c.Check(s) {
			t.Errorf("suggestion %q is itself misspelled", s)
		}
	}
}
