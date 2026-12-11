package config

import (
	"reflect"
	"testing"
	"time"

	"mdoffice/internal/core/settings"
)

func TestSessionMemoryRoundTrips(t *testing.T) {
	s := newStore(t)
	at := time.Date(2026, 5, 2, 8, 30, 0, 0, time.UTC)
	var sess settings.Session
	sess.Remember("core", "recent_commands", []string{"view.zen", "file.save-all"}, at)
	sess.Remember("diagrams", "keys_hint_seen", true, at)
	sess.Remember("export", "compile_order", map[string]any{"Book/parts": []string{"one.md", "two.md"}, "Essays": []string{"a.md"}}, at)
	if err := s.SaveSession(sess); err != nil {
		t.Fatal(err)
	}
	back, warnings := s.LoadSession()
	if len(warnings) > 0 {
		t.Fatal(warnings)
	}
	want := map[string]any{
		"core/recent_commands":    []any{"view.zen", "file.save-all"},
		"diagrams/keys_hint_seen": true,
		"export/compile_order":    map[string]any{"Book/parts": []any{"one.md", "two.md"}, "Essays": []any{"a.md"}},
	}
	if len(back.Memory) != len(want) {
		t.Fatalf("memory came back with %d entries: %v", len(back.Memory), back.Memory)
	}
	for _, r := range back.Memory {
		if w := want[r.Plugin+"/"+r.Key]; !reflect.DeepEqual(r.Value, w) {
			t.Errorf("%s/%s came back as %#v, want %#v", r.Plugin, r.Key, r.Value, w)
		}
		if !r.At.Equal(at) {
			t.Errorf("%s/%s lost its time: %v", r.Plugin, r.Key, r.At)
		}
	}
}
