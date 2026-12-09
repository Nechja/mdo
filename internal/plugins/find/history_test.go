package find

import "testing"

func TestHistoryWalksBackAndReturnsToTheDraft(t *testing.T) {
	h := newHistory(3)
	for _, entry := range []string{"one", "two", "", "one", "three", "four"} {
		h.add(entry)
	}
	steps := []struct {
		older   bool
		current string
		want    string
		ok      bool
	}{
		{true, "draft", "four", true},
		{true, "four", "three", true},
		{true, "three", "one", true},
		{true, "one", "", false},
		{false, "one", "three", true},
		{false, "three", "four", true},
		{false, "four", "draft", true},
		{false, "draft", "", false},
	}
	for i, s := range steps {
		pick := h.newer
		if s.older {
			pick = h.older
		}
		if got, ok := pick(s.current); got != s.want || ok != s.ok {
			t.Fatalf("step %d: got %q %v, want %q %v", i, got, ok, s.want, s.ok)
		}
	}
}

func TestHistorySkipsTheEntryAlreadyInTheField(t *testing.T) {
	h := newHistory(10)
	h.add("alpha")
	h.add("beta")
	if got, ok := h.older("beta"); !ok || got != "alpha" {
		t.Fatalf("older from the newest entry gave %q %v", got, ok)
	}
}
