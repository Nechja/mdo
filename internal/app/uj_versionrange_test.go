package app

import (
	"testing"
	"time"

	"mdoffice/internal/adapters/history"
)

func TestUJCoalescedSavesKeepTheirStartAfterTheStoreReopens(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "river\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "wide ")
	f.w.Save(d)
	first := f.clock.now
	f.clock.now = f.clock.now.Add(20 * time.Second)
	insertAt(t, d, 0, 0, "very ")
	f.w.Save(d)
	last := f.clock.now

	reopened := NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: history.New(f.fs, "/state")})
	vs := reopened.Versions("/vault/a.md")
	if len(vs) == 0 || !vs[0].At.Equal(last) || !vs[0].Start().Equal(first) {
		t.Fatalf("after reopening, the newest version spans %v–%v, want %v–%v", vs[0].Start(), vs[0].At, first, last)
	}
	data, err := reopened.ReadVersion("/vault/a.md", vs[0])
	if err != nil || string(data) != "very wide river\n" {
		t.Fatalf("read %q %v", data, err)
	}
	if !vs[len(vs)-1].Start().Equal(vs[len(vs)-1].At) {
		t.Fatalf("a single save has no range: %+v", vs[len(vs)-1])
	}
}
