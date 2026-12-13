package config

import (
	"bytes"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

type entry struct{ key, comment string }

type section struct {
	name, comment string
	entries       []entry
}

var layout = []section{
	{"", "", []entry{
		{"version", "Schema version of this file. Leave it alone; mdo uses it to migrate\nold configs."},
		{"theme", "Color theme. The default is gothic-girlz-dark; gothic-girlz-light is its\nlight twin. These come as -dark and -light too: cyberpunk-tokyo, cat-cafe,\ngeocities, lemon-deamon, vikingers, ohcanada, nobark, kerrigan, synabun,\nzorbogorbo, gittish-hubbles, mac-guy, dadfuture, omgpixels, aquateam, mmmm,\nnot-for-moths, lizard-mage, stawburrymalk, girl-from-arazona; classic:\nsolarized, gruvbox, nord, dracula, monokai, one, rose-pine, everforest;\naccessibility: high-contrast-warm, okabe-ito, red-green-safe, tritanopia-safe,\nlow-glare, monochrome; and every pride flag: rainbow, progress, trans,\nbisexual, pansexual, lesbian, nonbinary, asexual, aromantic, genderfluid,\ngenderqueer, intersex, agender.\nAlso: midnight, paper, high-contrast, high-contrast-light.\nAnimated: neon-glow-dark, aurora-pulse-dark, ember-glow-dark,\nbioluminescence-dark, dragon-fire-dark, bugs-dark, rgbhell-dark,\nspilled-beer-dark, here-come-the-cats-dark.\nYour own go in themes/*.toml."},
		{"date_format", "How dates look in Insert Date, {{date}} and daily-note headings.\nExamples: \"YYYY-MM-DD\", \"DD/MM/YYYY\", \"dddd D MMMM YYYY\"."},
	}},
	{"editor", "", []entry{
		{"tab_width", "Width of a tab stop, 1-16."},
		{"soft_tabs", "Insert spaces when Tab is pressed."},
		{"soft_wrap", "Wrap long lines on screen (the file is not changed)."},
		{"wrap_column", "Wrap at this column; 0 wraps at the window edge."},
		{"line_numbers", ""},
		{"highlight_current_line", ""},
		{"show_whitespace", "Draw markers for spaces and tabs."},
		{"mouse", "Click, drag-select, scroll, and click menus and tabs."},
		{"scroll_speed", "Lines per mouse-wheel notch, 1-20."},
	}},
	{"autosave", "", []entry{
		{"mode", "\"off\", \"after-delay\" (save once typing pauses) or\n\"on-focus-change\" (save when switching tabs or leaving the window)."},
		{"delay_ms", "Pause before an after-delay save, in milliseconds."},
	}},
	{"sidebar", "", []entry{
		{"visible", ""},
		{"width", "Width in cells, 12-80."},
	}},
	{"ui", "", []entry{
		{"icons", "\"nerd\" (needs a Nerd Font), \"unicode\" or \"ascii\"."},
		{"reduced_motion", "Turn off animations."},
		{"cursor_shape", "\"bar\", \"block\" or \"underline\"."},
		{"cursor_blink", ""},
		{"right_panel_width", "Width of the right panel in cells, 12-120."},
		{"bottom_panel_height", "Height of the bottom panel in rows, 3-60."},
	}},
	{"spell", "Spellcheck. Words you add are kept in dictionary.txt next to this file.", []entry{
		{"enabled", ""},
		{"language", "\"auto\" (follows LANG), \"en\" (US and UK), \"en_US\" or \"en_GB\"."},
	}},
	{"grammar", "Grammar checking, offline rules or a language model you run yourself.", []entry{
		{"enabled", ""},
		{"provider", "\"off\", \"rules\" (built in, offline) or \"openai-compatible\"\n(Ollama, LM Studio, llama.cpp, or any server speaking that API)."},
		{"base_url", "API endpoint for openai-compatible. The default is a local Ollama."},
		{"model", ""},
		{"api_key", "Hosted services only. File is owner-only."},
		{"timeout_seconds", ""},
		{"check_on_save", "Run a grammar check every time a document is saved."},
	}},
	{"vault", "", []entry{
		{"root", "Folder of notes opened when mdo starts without a path."},
		{"ignore", "Glob patterns (relative to the vault) left out of the note index."},
		{"follow_outside_symlinks", "Index folders linked from outside the vault. Writes stay inside the vault."},
		{"show_hidden", "Files and folders whose names start with a dot: \"auto\" shows them in code\nprojects and hides them in notes folders, \"show\" or \"hide\" everywhere.\n.git and ignored folders always stay hidden."},
	}},
	{"notes", "", []entry{
		{"folder", "Where new notes are created, relative to the vault. Empty = vault root."},
		{"template", "A note whose content new notes start from, relative to the vault."},
	}},
}

const (
	configHeader = `# mdo settings.
#
# Edit this by hand whenever you like. mdo rewrites the file when you
# change a setting inside the app: your values and any keys it does not
# recognise are kept, comments you add yourself are not.
`
	keybindingsHelp = `# Override keys per command: command id = list of keys. An empty list
# unbinds the command.
#
# [keybindings]
# "file.save" = ["ctrl+s"]
# "view.command-palette" = ["ctrl+shift+p", "f1"]
`
	pluginsHelp = `# Per-plugin settings. "enabled" switches the plugin; everything else in
# its table is passed to the plugin as is.
#
# [plugins.wordcount]
# enabled = true
`
)

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func tomlValue(v any) (string, error) {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(map[string]any{"v": v}); err != nil {
		return "", err
	}
	s := strings.TrimRight(buf.String(), "\n")
	rest, ok := strings.CutPrefix(s, "v = ")
	if !ok || strings.Contains(rest, "\n") {
		return "", fmt.Errorf("value %v does not fit on one line", v)
	}
	return rest, nil
}

func keyString(k string) (string, error) {
	if bareKey.MatchString(k) {
		return k, nil
	}
	return tomlValue(k)
}

func tableArray(v any) ([]map[string]any, bool) {
	switch x := v.(type) {
	case []map[string]any:
		return x, len(x) > 0
	case []any:
		if len(x) == 0 {
			return nil, false
		}
		out := make([]map[string]any, len(x))
		for i, e := range x {
			m, ok := e.(map[string]any)
			if !ok {
				return nil, false
			}
			out[i] = m
		}
		return out, true
	}
	return nil, false
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type renderer struct {
	b   strings.Builder
	err error
}

func (r *renderer) fail(err error) {
	if r.err == nil && err != nil {
		r.err = err
	}
}

func (r *renderer) comment(text string) {
	if text == "" {
		return
	}
	for _, line := range strings.Split(text, "\n") {
		r.b.WriteString("# " + line + "\n")
	}
}

func (r *renderer) scalar(key string, v any) {
	k, err := keyString(key)
	r.fail(err)
	val, err := tomlValue(v)
	r.fail(err)
	r.b.WriteString(k + " = " + val + "\n")
}

func (r *renderer) path(parts []string) string {
	quoted := make([]string, len(parts))
	for i, p := range parts {
		k, err := keyString(p)
		r.fail(err)
		quoted[i] = k
	}
	return strings.Join(quoted, ".")
}

func isScalar(v any) bool {
	if _, ok := v.(map[string]any); ok {
		return false
	}
	_, ok := tableArray(v)
	return !ok
}

func (r *renderer) table(path []string, m map[string]any, header bool, done map[string]bool) {
	keys := sortedKeys(m)
	hasScalar := false
	for _, k := range keys {
		if isScalar(m[k]) && !done[k] {
			hasScalar = true
		}
	}
	if header && (hasScalar || len(m) == 0) {
		r.b.WriteString("\n[" + r.path(path) + "]\n")
	}
	for _, k := range keys {
		if isScalar(m[k]) && !done[k] {
			r.scalar(k, m[k])
		}
	}
	for _, k := range keys {
		sub := append(append([]string(nil), path...), k)
		if t, ok := m[k].(map[string]any); ok {
			r.table(sub, t, true, nil)
		} else if list, ok := tableArray(m[k]); ok {
			for _, t := range list {
				r.b.WriteString("\n[[" + r.path(sub) + "]]\n")
				r.table(sub, t, false, nil)
			}
		}
	}
}

func prune(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		if t, ok := v.(map[string]any); ok {
			if t = prune(t); len(t) == 0 {
				continue
			}
			v = t
		}
		out[k] = v
	}
	return out
}

func plainEncode(tree map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(tree); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderConfig(tree map[string]any) ([]byte, error) {
	plain, err := plainEncode(prune(tree))
	if err != nil {
		return nil, err
	}
	canon := map[string]any{}
	if _, err := toml.Decode(string(plain), &canon); err != nil {
		return nil, err
	}
	r := &renderer{}
	r.b.WriteString(configHeader)
	done := map[string]bool{}
	r.renderRootScalars(canon, done)
	r.renderSections(canon, done)
	r.renderSpecialTables(canon, done)
	r.renderUnknown(canon, done)
	if r.err == nil {
		back := map[string]any{}
		if _, err := toml.Decode(r.b.String(), &back); err == nil && reflect.DeepEqual(back, canon) {
			return []byte(r.b.String()), nil
		}
	}
	return plain, nil
}

func (r *renderer) renderRootScalars(canon map[string]any, done map[string]bool) {
	for _, e := range layout[0].entries {
		if v, ok := canon[e.key]; ok && isScalar(v) {
			r.b.WriteString("\n")
			r.comment(e.comment)
			r.scalar(e.key, v)
			done[e.key] = true
		}
	}
	extra := false
	for _, k := range sortedKeys(canon) {
		if !done[k] && isScalar(canon[k]) {
			if !extra {
				r.b.WriteString("\n")
				extra = true
			}
			r.scalar(k, canon[k])
			done[k] = true
		}
	}
}

func (r *renderer) renderSections(canon map[string]any, done map[string]bool) {
	for _, sec := range layout[1:] {
		m, ok := canon[sec.name].(map[string]any)
		if !ok {
			continue
		}
		done[sec.name] = true
		r.b.WriteString("\n")
		r.comment(sec.comment)
		r.b.WriteString("[" + sec.name + "]\n")
		written := map[string]bool{}
		for _, e := range sec.entries {
			if v, ok := m[e.key]; ok && isScalar(v) {
				r.comment(e.comment)
				r.scalar(e.key, v)
				written[e.key] = true
			}
		}
		r.table([]string{sec.name}, m, false, written)
	}
}

func (r *renderer) renderSpecialTables(canon map[string]any, done map[string]bool) {
	for _, special := range []struct{ key, help string }{{"keybindings", keybindingsHelp}, {"plugins", pluginsHelp}} {
		r.b.WriteString("\n" + special.help)
		if m, ok := canon[special.key].(map[string]any); ok {
			r.table([]string{special.key}, m, true, nil)
			done[special.key] = true
		}
	}
}

func (r *renderer) renderUnknown(canon map[string]any, done map[string]bool) {
	rest := map[string]any{}
	for k, v := range canon {
		if !done[k] {
			rest[k] = v
		}
	}
	if len(rest) > 0 {
		r.b.WriteString("\n# Settings this version of mdo does not know; kept as they were.\n")
		r.table(nil, rest, false, nil)
	}
}
