package rules

import (
	"reflect"
	"testing"
)

func TestCommandNamesAfterAPeriodAreNotSentenceStarts(t *testing.T) {
	for _, text := range []string{
		"Done. npm will install the rest.",
		"Wait for it. git then asks for a password.",
		"Run it. ls shows the files.",
		"Stop. kubectl needs a context first.",
	} {
		if got := check(t, text); len(got) != 0 {
			t.Errorf("%q: flagged %v", text, got)
		}
	}
	want := []found{{"make", "Make"}}
	if got := check(t, "Done. make sure it runs."); !reflect.DeepEqual(got, want) {
		t.Errorf("an ordinary lowercase word is no longer flagged: %v", got)
	}
}

func TestSpacesAfterASentence(t *testing.T) {
	if got := check(t, "First sentence.  Second sentence.  Third?  Yes."); len(got) != 0 {
		t.Errorf("two spaces after a sentence are a typing convention, flagged %v", got)
	}
	want := []found{{"   ", " "}, {"    ", " "}}
	if got := check(t, "First sentence.   Second one!    Third."); !reflect.DeepEqual(got, want) {
		t.Errorf("three or more spaces after a sentence: got %v, want %v", got, want)
	}
}
