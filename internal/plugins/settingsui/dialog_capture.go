package settingsui

import (
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
)

func (d *dialog) startCapture(add bool) {
	r := d.selectedRow()
	if r == nil || r.kind != rowKey {
		return
	}
	delete(d.notes, r.id())
	d.addBinding = add
	d.captureFirst = ""
	d.mode = modeCapture
	d.zone = zoneList
}

func (d *dialog) enhanced() bool {
	return d.h.EnhancedKeyboard()
}

func (d *dialog) captureKey(e plugin.KeyEvent) bool {
	r := d.selectedRow()
	if e.Key == "esc" || r == nil || r.kind != rowKey {
		d.mode, d.captureFirst = modeBrowse, ""
		return true
	}
	key := keys.Normalize(e.Key)
	if key == "" {
		return true
	}
	if d.captureFirst == "" {
		if e.Text != "" {
			d.notes[r.id()] = note{text: keys.Display(key) + " types text; hold Ctrl or Alt, or use a function key", level: noteError}
			return true
		}
		delete(d.notes, r.id())
		d.captureFirst = key
		return true
	}
	first := d.captureFirst
	d.captureFirst = ""
	if key == "enter" {
		d.captured(r, first)
		return true
	}
	d.captured(r, first+" "+key)
	return true
}

func (d *dialog) captured(r *row, key string) {
	set := d.bindings()
	self := r.command.ID
	if d.addBinding {
		self = ""
	}
	first, _, chord := strings.Cut(key, " ")
	if !chord {
		if other, sequence, found := set.chordStartedBy(key, self, set.scopes[r.command.ID]); found {
			d.notes[r.id()] = note{level: noteError,
				text: keys.Display(key) + " begins the chord " + keys.Display(sequence) + " (" + d.commandTitle(other) + ") and cannot be a key on its own"}
			return
		}
	} else if other, found := set.boundAlone(first, self, set.scopes[r.command.ID]); found {
		d.notes[r.id()] = note{level: noteError,
			text: keys.Display(first) + " already runs " + d.commandTitle(other) + " on its own, so a chord cannot start with it"}
		return
	}
	d.pending = pendingBinding{command: r.command.ID, key: key, add: d.addBinding, holders: set.holders(key, r.command.ID)}
	if len(d.pending.holders) > 0 {
		d.mode = modeConflict
		d.zone = zoneActions
		d.syncButtons()
		d.actions.SetFocused(0)
		return
	}
	d.commitBinding(false)
}

func (d *dialog) conflictKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "esc":
		d.cancelConflict()
	case "left", "right", "tab", "shift+tab", "enter", "space":
		d.actions.HandleKey(e)
	default:
		switch strings.ToLower(e.Text) {
		case "s":
			d.commitBinding(true)
		case "k":
			d.commitBinding(false)
		case "c":
			d.cancelConflict()
		}
	}
	return true
}

func (d *dialog) cancelConflict() {
	d.mode, d.zone = modeBrowse, zoneList
	if r := d.selectedRow(); r != nil {
		d.notes[r.id()] = note{text: "Nothing changed; " + keys.Display(d.pending.key) + " stays with " + d.commandTitle(d.pending.holders[0])}
	}
}

func (d *dialog) commitBinding(swap bool) {
	p := d.pending
	set := d.bindings()
	var change bindingChange
	replaced := ""
	if p.add {
		change = set.add(p.command, p.key)
	} else {
		change = set.rebind(p.command, p.key)
		if old := set.current[p.command]; len(old) > 0 {
			replaced = old[0]
		}
	}
	if swap {
		change = set.takeFrom(change, p.key, p.holders, replaced)
	}
	d.fail(d.h.UpdateSettings(func(s *settings.Settings) { set.apply(s.Keybindings, change) }))
	d.mode, d.zone = modeBrowse, zoneList
	text := keys.Display(p.key) + " now runs " + d.commandTitle(p.command) + "; " + reachability(p.key, d.enhanced())
	level := noteGood
	if len(p.holders) > 0 && !swap {
		text = keys.Display(p.key) + " is shared with " + d.commandTitle(p.holders[0]) + "; " + reachability(p.key, d.enhanced())
		level = noteWarn
	}
	if others := set.elsewhere(p.key, p.command); len(others) > 0 {
		text += "; " + d.commandTitle(others[0]) + " keeps it " + set.scopes[others[0]].where()
	}
	d.notes["key:"+p.command] = note{text: text, level: level}
}

func (d *dialog) removeBinding(r *row) {
	set := d.bindings()
	change := set.removeLast(r.command.ID)
	if len(change) == 0 {
		return
	}
	delete(d.notes, r.id())
	d.fail(d.h.UpdateSettings(func(s *settings.Settings) { set.apply(s.Keybindings, change) }))
}
