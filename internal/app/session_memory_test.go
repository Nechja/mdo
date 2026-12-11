package app

import (
	"reflect"
	"testing"
	"time"

	"mdoffice/internal/core/settings"
)

func TestSessionMemoryKeepsTheNewestWhenTwoWindowsSave(t *testing.T) {
	launch := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	var started settings.Session
	started.Remember("core", "recent_commands", []string{"view.zen"}, launch)
	started.Remember("export", "last_format", "export.html", launch)

	first, second := started, started
	first.Memory, second.Memory = append([]settings.Remembered(nil), started.Memory...), append([]settings.Remembered(nil), started.Memory...)
	first.Remember("core", "recent_commands", []string{"file.save-all", "view.zen"}, launch.Add(time.Minute))
	second.Remember("export", "last_format", "export.text", launch.Add(2*time.Minute))
	second.Remember("diagrams", "keys_hint_seen", true, launch.Add(2*time.Minute))

	disk := MergeSession(settings.Session{}, first, "/notes")
	disk = MergeSession(disk, second, "/notes")

	want := map[string]any{
		"core/recent_commands":    []string{"file.save-all", "view.zen"},
		"export/last_format":      "export.text",
		"diagrams/keys_hint_seen": true,
	}
	for _, r := range disk.Memory {
		if w, ok := want[r.Plugin+"/"+r.Key]; !ok || !reflect.DeepEqual(r.Value, w) {
			t.Errorf("%s/%s = %v, want %v", r.Plugin, r.Key, r.Value, w)
		}
	}
	if len(disk.Memory) != len(want) {
		t.Fatalf("memory holds %d entries, want %d: %v", len(disk.Memory), len(want), disk.Memory)
	}

	again := MergeSession(disk, second, "/notes")
	if v, _ := again.Recalled("core", "recent_commands"); !reflect.DeepEqual(v, []string{"file.save-all", "view.zen"}) {
		t.Fatalf("a window that never ran a command wiped the newer list: %v", v)
	}
}

func TestSessionMemoryEqualValueKeepsItsTime(t *testing.T) {
	at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	var s settings.Session
	if !s.Remember("mathlines", "sheet_hint_shown", true, at) {
		t.Fatal("a new value should count as a change")
	}
	if s.Remember("mathlines", "sheet_hint_shown", true, at.Add(time.Hour)) {
		t.Fatal("remembering the same value again should not count as a change")
	}
	if s.Memory[0].At != at {
		t.Fatalf("an unchanged value moved its time to %v", s.Memory[0].At)
	}
}
