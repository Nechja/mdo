package widget

import (
	"testing"

	"mdoffice/internal/plugin"
)

func proNavKeys() NavKeys {
	return NavKeys{
		Up:       []string{"up", "alt+k"},
		Down:     []string{"down", "alt+j"},
		Left:     []string{"left", "alt+h"},
		Right:    []string{"right", "alt+l"},
		PageUp:   []string{"pgup", "ctrl+u"},
		PageDown: []string{"pgdown", "ctrl+d"},
		Home:     []string{"ctrl+home"},
		End:      []string{"ctrl+end", "alt+shift+g"},
	}
}

func wizardNavKeys() NavKeys {
	return NavKeys{
		Up:       []string{"ctrl+p", "up"},
		Down:     []string{"ctrl+n", "down"},
		Left:     []string{"ctrl+b", "left"},
		Right:    []string{"ctrl+f", "right"},
		PageUp:   []string{"alt+v", "pgup"},
		PageDown: []string{"ctrl+v", "pgdown"},
		Home:     []string{"alt+<", "ctrl+home"},
		End:      []string{"alt+>", "ctrl+end"},
	}
}

func TestListPresetNavKeys(t *testing.T) {
	rows := []Row{{Label: "one"}, {Label: "two"}, {Label: "three"}, {Label: "four"}}

	cases := []struct {
		name string
		nav  NavKeys
		down string
		up   string
		end  string
		home string
	}{
		{"pro", proNavKeys(), "alt+j", "alt+k", "alt+shift+g", "ctrl+home"},
		{"wizard", wizardNavKeys(), "ctrl+n", "ctrl+p", "alt+>", "alt+<"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := NewList()
			l.SetRows(rows)
			l.SetNavKeys(tc.nav)

			if !l.HandleKey(plugin.KeyEvent{Key: tc.down}) || l.Selected() != 1 {
				t.Fatalf("down %q: selected=%d, want 1", tc.down, l.Selected())
			}
			if !l.HandleKey(plugin.KeyEvent{Key: tc.up}) || l.Selected() != 0 {
				t.Fatalf("up %q: selected=%d, want 0", tc.up, l.Selected())
			}
			if !l.HandleKey(plugin.KeyEvent{Key: tc.end}) || l.Selected() != 3 {
				t.Fatalf("end %q: selected=%d, want 3", tc.end, l.Selected())
			}
			if !l.HandleKey(plugin.KeyEvent{Key: tc.home}) || l.Selected() != 0 {
				t.Fatalf("home %q: selected=%d, want 0", tc.home, l.Selected())
			}
			if !l.HandleKey(plugin.KeyEvent{Key: "down"}) || l.Selected() != 1 {
				t.Fatalf("standard down: selected=%d, want 1", l.Selected())
			}
		})
	}
}

func TestPickerPresetNavKeys(t *testing.T) {
	items := []plugin.PickItem{
		{Label: "alpha"},
		{Label: "beta"},
		{Label: "gamma"},
	}

	t.Run("pro", func(t *testing.T) {
		var accepted string
		p := NewPicker(plugin.PickOptions{
			Items:    items,
			OnAccept: func(it plugin.PickItem) { accepted = it.Label },
		}, nil)
		p.SetNavKeys(proNavKeys())

		p.HandleKey(plugin.KeyEvent{Key: "alt+j"})
		p.HandleKey(plugin.KeyEvent{Key: "alt+j"})
		p.HandleKey(plugin.KeyEvent{Key: "alt+k"})
		p.HandleKey(plugin.KeyEvent{Key: "enter"})
		if accepted != "beta" {
			t.Fatalf("accepted=%q, want beta", accepted)
		}
	})

	t.Run("wizard", func(t *testing.T) {
		var accepted string
		p := NewPicker(plugin.PickOptions{
			Items:    items,
			OnAccept: func(it plugin.PickItem) { accepted = it.Label },
		}, nil)
		p.SetNavKeys(wizardNavKeys())

		p.HandleKey(plugin.KeyEvent{Key: "ctrl+n"})
		p.HandleKey(plugin.KeyEvent{Key: "ctrl+n"})
		p.HandleKey(plugin.KeyEvent{Key: "ctrl+p"})
		p.HandleKey(plugin.KeyEvent{Key: "enter"})
		if accepted != "beta" {
			t.Fatalf("accepted=%q, want beta", accepted)
		}
	})

	t.Run("picker_action_precedence", func(t *testing.T) {
		actionRan := false
		p := NewPicker(plugin.PickOptions{
			Items: items,
			Keys: []plugin.PickKey{
				{Key: "ctrl+d", Stay: true, Run: func(plugin.PickItem) { actionRan = true }},
			},
		}, nil)
		p.SetNavKeys(proNavKeys())

		p.HandleKey(plugin.KeyEvent{Key: "ctrl+d"})
		if !actionRan {
			t.Fatal("expected picker key action on ctrl+d to run before preset page-down")
		}
	})
}

func TestMenuAndMenuBarPresetNavKeys(t *testing.T) {
	subEntries := func() []MenuEntry {
		return []MenuEntry{
			{Title: "Sub One", Enabled: true},
			{Title: "Sub Two", Enabled: true},
		}
	}
	entries := func(title string) []MenuEntry {
		return []MenuEntry{
			{Title: title + " A", Enabled: true},
			{Title: title + " Sub", Enabled: true, Submenu: subEntries},
			{Title: title + " C", Enabled: true},
		}
	}

	cases := []struct {
		name  string
		nav   NavKeys
		down  string
		up    string
		right string
		left  string
	}{
		{"pro", proNavKeys(), "alt+j", "alt+k", "alt+l", "alt+h"},
		{"wizard", wizardNavKeys(), "ctrl+n", "ctrl+p", "ctrl+f", "ctrl+b"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bar := NewMenuBar()
			bar.SetMenus([]string{"File", "Edit"}, entries)
			bar.SetNavKeys(tc.nav)
			bar.Open(0)

			bar.HandleKey(plugin.KeyEvent{Key: tc.down})
			if got := bar.Menu().SelectedPath(); len(got) != 1 || got[0] != 1 {
				t.Fatalf("after %q: path=%v, want [1]", tc.down, got)
			}
			bar.HandleKey(plugin.KeyEvent{Key: tc.right})
			if bar.Menu().Depth() != 2 {
				t.Fatalf("after %q on submenu: depth=%d, want 2", tc.right, bar.Menu().Depth())
			}
			bar.HandleKey(plugin.KeyEvent{Key: tc.left})
			if bar.Menu().Depth() != 1 {
				t.Fatalf("after %q in submenu: depth=%d, want 1", tc.left, bar.Menu().Depth())
			}
			bar.HandleKey(plugin.KeyEvent{Key: tc.up})
			if got := bar.Menu().SelectedPath(); len(got) != 1 || got[0] != 0 {
				t.Fatalf("after %q: path=%v, want [0]", tc.up, got)
			}
			bar.HandleKey(plugin.KeyEvent{Key: tc.right})
			if bar.OpenIndex() != 1 {
				t.Fatalf("after %q on non-submenu: OpenIndex=%d, want 1", tc.right, bar.OpenIndex())
			}
			bar.HandleKey(plugin.KeyEvent{Key: tc.left})
			if bar.OpenIndex() != 0 {
				t.Fatalf("after %q at root: OpenIndex=%d, want 0", tc.left, bar.OpenIndex())
			}
		})
	}
}
