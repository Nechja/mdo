package vault

import (
	"context"
	"testing"

	"mdoffice/internal/adapters/memfs"
)

func TestUnlinkedMentionsSkipTagsMathAndComments(t *testing.T) {
	v := New(memfs.FromMap(map[string]string{
		"Compost.md": "# Compost\n",
		"a.md":       "#compost and $compost$ and <!-- compost --> and %%compost%%\n<!--\ncompost\n-->\nreal compost here\n",
	}), "")
	if err := v.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := v.UnlinkedMentions("Compost.md")
	if len(got) != 1 || got[0].Line != 4 || got[0].Start != 5 {
		t.Fatalf("mentions = %+v, want only the one in prose on line 4", got)
	}
}
