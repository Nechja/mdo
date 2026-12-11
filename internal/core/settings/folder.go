package settings

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/datefmt"
)

const FolderFile = ".mdo"

const (
	FolderNotes     = "notes.folder"
	FolderTemplates = "notes.templates_folder"
	FolderExports   = "notes.exports_folder"
	FolderDaily     = "daily.folder"
	FolderDailyDate = "daily.format"
	FolderDailyNote = "daily.template"
	FolderKind      = "folder.kind"
	FolderSpell     = "spell.check"
	FolderLanguage  = "export.language"
	FolderTitle     = "export.title"
)

type folderKey struct {
	name    string
	plugin  string
	option  string
	path    bool
	text    bool
	choices []string
}

var folderKeys = []folderKey{
	{name: FolderNotes, path: true},
	{name: FolderTemplates, path: true},
	{name: FolderExports, path: true},
	{name: FolderDaily, plugin: "daily", option: "folder", path: true},
	{name: FolderDailyDate, plugin: "daily", option: "format"},
	{name: FolderDailyNote, plugin: "daily", option: "template", path: true},
	{name: FolderKind, choices: FolderKinds},
	{name: FolderSpell, plugin: "spell", option: "check", choices: []string{"on", "off"}},
	{name: FolderLanguage, plugin: "export", option: "language", text: true},
	{name: FolderTitle, plugin: "export", option: "title", text: true},
}

func FolderKeys() []string {
	out := make([]string, len(folderKeys))
	for i, k := range folderKeys {
		out[i] = k.name
	}
	return out
}

func IsFolderKey(name string) bool {
	_, ok := lookupFolderKey(name)
	return ok
}

func FolderKeyFor(settingKey string) string {
	for _, k := range folderKeys {
		if k.plugin != "" && settingKey == "plugins."+k.plugin+"."+k.option || k.plugin == "" && settingKey == k.name {
			return k.name
		}
	}
	return ""
}

func IsFolderPathKey(name string) bool {
	k, ok := lookupFolderKey(name)
	return ok && k.path
}

func lookupFolderKey(name string) (folderKey, bool) {
	for _, k := range folderKeys {
		if k.name == name {
			return k, true
		}
	}
	return folderKey{}, false
}

type Folder map[string]string

func (k folderKey) get(s Settings) (string, bool) {
	switch k.name {
	case FolderNotes:
		return s.Notes.Folder, true
	case FolderTemplates:
		return s.Notes.TemplatesFolder, true
	case FolderExports:
		return s.Notes.ExportsFolder, true
	case FolderKind:
		return s.Notes.FolderKind, s.Notes.FolderKind != ""
	}
	v, ok := s.Plugins[k.plugin].Options[k.option].(string)
	return v, ok
}

func (k folderKey) set(s *Settings, v string, present bool) {
	switch k.name {
	case FolderNotes:
		s.Notes.Folder = v
		return
	case FolderTemplates:
		s.Notes.TemplatesFolder = v
		return
	case FolderExports:
		s.Notes.ExportsFolder = v
		return
	case FolderKind:
		s.Notes.FolderKind = v
		return
	}
	plugins := maps.Clone(s.Plugins)
	if plugins == nil {
		plugins = map[string]Plugin{}
	}
	entry, had := plugins[k.plugin]
	if !had {
		entry.Enabled = true
	}
	options := maps.Clone(entry.Options)
	if options == nil {
		options = map[string]any{}
	}
	if present {
		options[k.option] = v
	} else {
		delete(options, k.option)
	}
	entry.Options = options
	if len(options) == 0 {
		entry.Options = nil
	}
	if !had && entry.Options == nil {
		delete(plugins, k.plugin)
	} else {
		plugins[k.plugin] = entry
	}
	s.Plugins = plugins
}

func FolderOf(s Settings) Folder {
	out := Folder{}
	for _, k := range folderKeys {
		if v, ok := k.get(s); ok {
			out[k.name] = v
		}
	}
	return out
}

func (f Folder) Apply(s Settings) Settings {
	for _, k := range folderKeys {
		if v, ok := f[k.name]; ok {
			k.set(&s, v, true)
		}
	}
	return s
}

func RestoreFolder(s Settings, global Settings) Settings {
	for _, k := range folderKeys {
		v, ok := k.get(global)
		k.set(&s, v, ok)
	}
	return s
}

func SafeFolderPath(v string) (string, bool) {
	v = strings.TrimSpace(strings.ReplaceAll(v, "\\", "/"))
	if strings.HasPrefix(v, "/") || strings.HasPrefix(v, "~") || len(v) > 1 && v[1] == ':' {
		return "", false
	}
	v = strings.Trim(v, "/")
	for _, part := range strings.Split(v, "/") {
		if part == ".." {
			return "", false
		}
	}
	if v == "" {
		return "", true
	}
	return path.Clean(v), true
}

func ParseFolder(tree map[string]any) (Folder, []string) {
	out := Folder{}
	var notes []string
	for _, k := range folderKeys {
		section, name, _ := strings.Cut(k.name, ".")
		table, _ := tree[section].(map[string]any)
		raw, present := table[name]
		if !present {
			continue
		}
		v, ok := raw.(string)
		if !ok {
			notes = append(notes, fmt.Sprintf("%s should be text; ignoring it", k.name))
			continue
		}
		if k.choices != nil {
			if v = strings.ToLower(strings.TrimSpace(v)); v != "" && !slices.Contains(k.choices, v) {
				notes = append(notes, fmt.Sprintf("%s = %q should be one of %s; ignoring it", k.name, v, strings.Join(k.choices, ", ")))
				continue
			}
		} else if k.path {
			clean, safe := SafeFolderPath(v)
			if !safe {
				notes = append(notes, fmt.Sprintf("%s = %q must stay inside this folder; ignoring it", k.name, v))
				continue
			}
			v = clean
		} else if v = strings.TrimSpace(v); !k.text && (strings.ContainsAny(v, `/\`) || strings.Contains(v, "..")) {
			notes = append(notes, fmt.Sprintf("%s = %q is a path, not a date format; ignoring it", k.name, v))
			continue
		} else if !k.text && v != "" && !datefmt.Valid(v) {
			notes = append(notes, fmt.Sprintf("%s = %q is not a date format; ignoring it", k.name, v))
			continue
		}
		out[k.name] = v
	}
	return out, notes
}

func (f Folder) TOML() string {
	var b strings.Builder
	b.WriteString("# mdo settings for this folder: where new notes, daily notes, templates and exports go.\n")
	b.WriteString("# Only these folder settings are read from here; everything else stays in your own config.\n")
	section := ""
	for _, k := range folderKeys {
		v, ok := f[k.name]
		if !ok {
			continue
		}
		head, name, _ := strings.Cut(k.name, ".")
		if head != section {
			b.WriteString("\n[" + head + "]\n")
			section = head
		}
		b.WriteString(name + " = " + tomlString(v) + "\n")
	}
	return b.String()
}

func tomlString(v string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range v {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\u%04X", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
