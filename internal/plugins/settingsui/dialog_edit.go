package settingsui

import (
	"slices"
	"strings"

	"mdoffice/internal/plugin"
)

func (d *dialog) openDropdown(f *field) {
	options := d.optionsFor(f)
	at := slices.IndexFunc(options, func(o option) bool { return o.Value == d.fieldValue(f).(string) })
	d.drop = dropdown{options: options, selected: max(at, 0)}
	d.settleDrop(d.drop.selected, 1)
	d.drop.offset = max(0, d.drop.selected-1)
	d.mode = modeDropdown
}

func (d *dialog) settleDrop(at, step int) {
	n := len(d.drop.options)
	at = max(0, min(n-1, at))
	for range n {
		if !d.drop.options[at].Header {
			d.drop.selected = at
			return
		}
		at = (at + step + n) % n
	}
}

func (d *dialog) dropdownKey(e plugin.KeyEvent) bool {
	n := len(d.drop.options)
	switch e.Key {
	case "up":
		d.settleDrop((d.drop.selected-1+n)%n, -1)
	case "down":
		d.settleDrop((d.drop.selected+1)%n, 1)
	case "pgup":
		d.settleDrop(max(0, d.drop.selected-5), -1)
	case "pgdown":
		d.settleDrop(min(n-1, d.drop.selected+5), 1)
	case "home":
		d.settleDrop(0, 1)
	case "end":
		d.settleDrop(n-1, -1)
	case "enter", "space":
		d.chooseOption(d.drop.selected)
	case "esc", "tab", "left":
		d.mode = modeBrowse
	}
	return true
}

func (d *dialog) chooseOption(i int) {
	d.mode = modeBrowse
	r := d.selectedRow()
	if r == nil || r.kind != rowField || i < 0 || i >= len(d.drop.options) || d.drop.options[i].Header {
		return
	}
	d.applyField(r.field, d.drop.options[i].Value)
}

func (d *dialog) startEdit(f *field) {
	d.editor.SetValue(f.format(d.fieldValue(f)))
	d.editor.SelectAll()
	d.editProblem, d.candidates = "", nil
	delete(d.notes, f.key)
	d.mode = modeEdit
}

func (d *dialog) editKey(e plugin.KeyEvent) bool {
	r := d.selectedRow()
	if r == nil || r.kind != rowField {
		d.mode = modeBrowse
		return true
	}
	switch e.Key {
	case "esc":
		d.mode = modeBrowse
	case "enter":
		d.commitEdit()
	case "tab":
		if r.field.path && r.field.key != "vault.root" {
			d.completePath(r.field)
		} else {
			d.commitEdit()
		}
	case "up", "down", "pgup", "pgdown":
		if d.commitEdit() {
			page := max(1, d.listH-1)
			d.moveSelection(map[string]int{"up": -1, "down": 1, "pgup": -page, "pgdown": page}[e.Key])
		}
	default:
		d.candidates, d.editProblem = nil, ""
		d.editor.HandleKey(e)
	}
	return true
}

func (d *dialog) commitEdit() bool {
	r := d.selectedRow()
	if r == nil || r.kind != rowField {
		d.mode = modeBrowse
		return true
	}
	value, problem := r.field.parse(d.editor.Value())
	if preview := r.field.option.Preview; problem == "" && preview != nil {
		if text, valid := preview(d.editor.Value()); !valid {
			problem = text
		}
	}
	if problem != "" {
		d.editProblem = problem
		return false
	}
	d.mode = modeBrowse
	d.applyField(r.field, value)
	return true
}

func (d *dialog) completePath(f *field) {
	value := d.editor.Value()
	dir, base := "", value
	if i := strings.LastIndex(value, "/"); i >= 0 {
		dir, base = value[:i+1], value[i+1:]
	}
	entries, err := d.h.ListDir(strings.TrimSuffix(dir, "/"))
	if err != nil {
		d.candidates = nil
		return
	}
	var found []string
	for _, entry := range entries {
		if !strings.HasPrefix(strings.ToLower(entry.Name), strings.ToLower(base)) {
			continue
		}
		switch {
		case entry.IsDir && f.key == "notes.folder":
			found = append(found, dir+entry.Name)
		case entry.IsDir:
			found = append(found, dir+entry.Name+"/")
		case f.key != "notes.folder":
			found = append(found, dir+entry.Name)
		}
	}
	d.candidates = nil
	switch len(found) {
	case 0:
	case 1:
		d.editor.SetValue(found[0])
	default:
		if prefix := sharedPrefix(found); len(prefix) > len(value) {
			d.editor.SetValue(prefix)
		}
		d.candidates = found
	}
}

func sharedPrefix(values []string) string {
	prefix := values[0]
	for _, v := range values[1:] {
		n := 0
		for n < len(prefix) && n < len(v) && prefix[n] == v[n] {
			n++
		}
		prefix = prefix[:n]
	}
	return prefix
}
