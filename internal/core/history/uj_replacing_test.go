package history

import (
	"strings"
	"testing"
	"time"
)

func TestUJReplaceVersionsSayWhatWasReplaced(t *testing.T) {
	v := NewVersion(time.Now(), BeforeReplacing("Jon", "John"), []byte("x"))
	parsed, ok := Parse(v.ID, 1)
	if !ok || parsed.Reason.Note() != "before replacing “Jon” with “John”" {
		t.Fatalf("got %+v %q", parsed, parsed.Reason.Note())
	}
	long := BeforeReplacing(strings.Repeat("é", 40), "b")
	if len(string(long)) > 120 || !strings.Contains(long.Note(), "…") {
		t.Fatalf("long reason %q %q", long, long.Note())
	}
}

func TestUJBeforePulledNamesTheTeammate(t *testing.T) {
	if got := BeforePulled("Tomás").Note(); got != "before Tomás’s changes (pulled)" {
		t.Fatalf("note %q", got)
	}
	if got := Reason("before-pulled.zz").Note(); got != "saved" {
		t.Fatalf("broken reason %q", got)
	}
}
