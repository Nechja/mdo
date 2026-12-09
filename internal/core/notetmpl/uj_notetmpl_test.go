package notetmpl

import (
	"testing"
	"time"
)

func TestUJFillHandlesFormatsCursorAndExtras(t *testing.T) {
	now := time.Date(2026, time.March, 4, 9, 7, 0, 0, time.UTC)
	v := Values{Title: "Fractions", Now: now, DateFormat: "2006-01-02", Extra: map[string]string{"open_tasks": "- [ ] a\n"}}
	got, cursor := Fill("# {{title}} Lesson\n{{date}} {{time}} {{date:dddd D MMMM}} {{time:HH.mm}} {{date:Jan 2}}\n{{cursor}}\n{{open_tasks}}{{unknown}}", v)
	want := "# Fractions Lesson\n2026-03-04 09:07 Wednesday 4 March 09.07 Mar 4\n\n- [ ] a\n{{unknown}}"
	if got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	if got[cursor:cursor+1] != "\n" || got[:cursor] != "# Fractions Lesson\n2026-03-04 09:07 Wednesday 4 March 09.07 Mar 4\n" {
		t.Fatalf("cursor at %d", cursor)
	}
	if !Uses("# {{ title }}", "title") || Uses("{{date}}", "title") {
		t.Fatal("Uses")
	}
}
