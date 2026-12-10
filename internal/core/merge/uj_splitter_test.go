package merge

import (
	"slices"
	"strings"
	"testing"
)

func TestUJSentencesSplitOnlyAtRealSentenceEnds(t *testing.T) {
	for _, tc := range []struct {
		line string
		want []string
	}{
		{"It rained on Tuesday. We stayed in.", []string{"It rained on Tuesday.", " We stayed in."}},
		{"Dr. Smith came. Mr. Jones left.", []string{"Dr. Smith came.", " Mr. Jones left."}},
		{"Mrs. Patel and Prof. Okafor met St. Clare.", []string{"Mrs. Patel and Prof. Okafor met St. Clare."}},
		{"We met J. R. R. Tolkien once. He smiled.", []string{"We met J. R. R. Tolkien once.", " He smiled."}},
		{"It cost 3.50 today. Prices rose 2.5 percent.", []string{"It cost 3.50 today.", " Prices rose 2.5 percent."}},
		{"Wait... Then it rained. Well.. Maybe not.", []string{"Wait... Then it rained.", " Well.. Maybe not."}},
		{"Bring tools, e.g. Hammers. And nails.", []string{"Bring tools, e.g. Hammers.", " And nails."}},
		{"She moved to the U.S. Army base. It was hot.", []string{"She moved to the U.S. Army base.", " It was hot."}},
		{"Stop! Who goes there? Nobody.", []string{"Stop!", " Who goes there?", " Nobody."}},
		{"he said no. then left. Fine.", []string{"he said no. then left.", " Fine."}},
		{`She said "Go home." Then she left.`, []string{`She said "Go home."`, " Then she left."}},
		{"It ended (finally.) Next day came.", []string{"It ended (finally.)", " Next day came."}},
		{"Chapter 4. The end.", []string{"Chapter 4.", " The end."}},
		{"Ends with a dot.", []string{"Ends with a dot."}},
		{"Résumé sent. Él respondió. Ça va.", []string{"Résumé sent.", " Él respondió.", " Ça va."}},
	} {
		got := Sentences(tc.line)
		if strings.Join(got, "") != tc.line || !slices.Equal(got, tc.want) {
			t.Errorf("%q:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}
}

func TestUJEditsInsideOneAbbreviatedSentenceConflict(t *testing.T) {
	base := []string{"Dr. Smith saw the patient on Monday."}
	r := Three(base, []string{"Dr. Smyth saw the patient on Monday."}, []string{"Dr. Smith saw the patient on Friday."}, true)
	if r.Conflicts != 1 {
		t.Fatalf("one sentence edited twice merged: %+v", r)
	}
}
