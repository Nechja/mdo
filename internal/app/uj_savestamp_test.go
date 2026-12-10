package app

import (
	"testing"
	"time"

	corehistory "mdoffice/internal/core/history"
)

func savedVersions(vs []corehistory.Version) []corehistory.Version {
	var out []corehistory.Version
	for _, v := range vs {
		if v.Reason == corehistory.Saved {
			out = append(out, v)
		}
	}
	return out
}

func TestUJQuickSavesKeepOneVersionStampedAtTheLastSave(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "river\n"})
	d := f.open("/vault/a.md")
	first := f.clock.now
	for i, word := range []string{"wide ", "slow ", "cold "} {
		f.clock.now = first.Add(time.Duration(i) * 20 * time.Second)
		insertAt(t, d, 0, 0, word)
		if err := f.w.Save(d); err != nil {
			t.Fatal(err)
		}
	}
	saves := savedVersions(f.w.Versions("/vault/a.md"))
	if len(saves) != 1 || !saves[0].At.Equal(f.clock.now) {
		t.Fatalf("want one save at %v, got %+v", f.clock.now, saves)
	}
	f.clock.now = first.Add(70 * time.Second)
	insertAt(t, d, 0, 0, "deep ")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	if saves := savedVersions(f.w.Versions("/vault/a.md")); len(saves) != 2 {
		t.Fatalf("a minute of saves grew into one version: %+v", saves)
	}
}
