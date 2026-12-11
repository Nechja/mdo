package history

import (
	"path/filepath"
	"testing"

	"mdoffice/internal/adapters/osfs"
	corehistory "mdoffice/internal/core/history"
)

func TestMovingHistoryOntoAVersionOfTheSameNameKeepsBoth(t *testing.T) {
	state := t.TempDir()
	s := New(osfs.New(state), filepath.ToSlash(state))
	same := "1767225600000000000-saved-0a1b2c3d4e5f6071"
	writes := []struct{ key, name, text string }{
		{"from", same, "moved note\n"},
		{"from", "1767225600000000001-saved-1111111111111111", "occupies the next stamp\n"},
		{"to", same, "note already there\n"},
		{"to", "1767225600000000001-saved-2222222222222222", "also already there\n"},
		{"from", "1767225700000000000.1767225650000000000-before-editing-3333333333333333", "ranged\n"},
	}
	for _, w := range writes {
		if err := s.Write(w.key, w.name, []byte(w.text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Move("from", "to"); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.List("from"); len(left) != 0 {
		t.Errorf("versions left under the old key: %v", left)
	}
	stored, err := s.List("to")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, v := range stored {
		if _, ok := corehistory.Parse(v.Name, v.Size); !ok {
			t.Errorf("version %s no longer parses", v.Name)
		}
		data, err := s.Read("to", v.Name)
		if err != nil {
			t.Fatal(err)
		}
		got[string(data)]++
	}
	for _, w := range writes {
		if got[w.text] != 1 {
			t.Errorf("%q is kept %d times under the new key", w.text, got[w.text])
		}
	}
	if len(stored) != len(writes) {
		t.Errorf("%d versions under the new key, want %d", len(stored), len(writes))
	}
	if data, _ := s.Read("to", same); string(data) != "note already there\n" {
		t.Errorf("the version already there now holds %q", data)
	}
}

func TestMovingHistoryOntoAnotherNoteMergesTheVersions(t *testing.T) {
	state := t.TempDir()
	s := New(osfs.New(state), filepath.ToSlash(state))
	if err := s.Write("from", "v2", []byte("moved\n")); err != nil {
		t.Fatal(err)
	}
	if err := s.Write("to", "v1", []byte("there\n")); err != nil {
		t.Fatal(err)
	}
	if err := s.Move("from", "to"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"v1": "there\n", "v2": "moved\n"} {
		got, err := s.Read("to", name)
		if err != nil || string(got) != want {
			t.Errorf("to/%s holds %q (%v), want %q", name, got, err, want)
		}
	}
}
