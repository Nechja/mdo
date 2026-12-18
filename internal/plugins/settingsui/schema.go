package settingsui

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/history"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const (
	pageAppearance = "Appearance"
	pageEditor     = "Editor"
	pageFiles      = "Files & Autosave"
	pageSpelling   = "Spelling"
	pageGrammar    = "Grammar/AI"
	pageVoice      = "Voice"
	pageFolder     = "This Folder"
	pageKeyboard   = "Keyboard"
	pagePlugins    = "Plugins"
)

var pageOrder = []string{pageAppearance, pageEditor, pageFiles, pageSpelling, pageGrammar, pageVoice, pageFolder, pageKeyboard, pagePlugins}

type fieldKind int

const (
	fieldBool fieldKind = iota
	fieldInt
	fieldString
	fieldList
)

type option struct {
	Value  string
	Label  string
	Header bool
}

func choices(options []option) []option {
	out := make([]option, 0, len(options))
	for _, o := range options {
		if !o.Header {
			out = append(out, o)
		}
	}
	return out
}

type meta struct {
	key       string
	page      string
	label     string
	help      string
	keywords  []string
	options   []option
	min, max  int
	step      int
	offBelow  bool
	zeroLabel string
	path      bool
	secret    bool
	restart   bool
}

type field struct {
	meta
	index []int
	kind  fieldKind

	owner      string
	option     plugin.OptionSpec
	ownerOnOff bool
}

const themeKey = "theme"

var (
	aiDataKeywords      = []string{"local data", "privacy", "server"}
	historyDataKeywords = []string{"privacy", "local data", "versions", "space"}
)

var known = []meta{
	{key: themeKey, page: pageAppearance, label: "Colour theme", help: "Saved immediately. F8 previews the next theme for this session."},
	{key: "ui.icons", page: pageAppearance, label: "Icon set", help: "Nerd Font needs a patched font; ASCII works everywhere.",
		options: []option{{Value: settings.IconsUnicode, Label: "Unicode"}, {Value: settings.IconsNerd, Label: "Nerd Font"}, {Value: settings.IconsASCII, Label: "ASCII"}}},
	{key: "ui.density", page: pageAppearance, label: "UI density",
		help:     "Spacing for menus, tabs, and dialogs.",
		keywords: []string{"spacing", "padding", "bigus monitor", "cozy", "compact", "so smol"},
		options: []option{
			{Value: settings.DensityBigusMonitor, Label: settings.DensityLabel(settings.DensityBigusMonitor)},
			{Value: settings.DensityCozy, Label: settings.DensityLabel(settings.DensityCozy)},
			{Value: settings.DensityCompact, Label: settings.DensityLabel(settings.DensityCompact)},
			{Value: settings.DensitySoSmol, Label: settings.DensityLabel(settings.DensitySoSmol)},
		}},
	{key: "ui.cursor_shape", page: pageAppearance, label: "Cursor shape",
		help:    "Editor cursor style.",
		options: []option{{Value: settings.CursorBar, Label: "Bar"}, {Value: settings.CursorBlock, Label: "Block"}, {Value: settings.CursorUnderline, Label: "Underline"}}},
	{key: "ui.cursor_blink", page: pageAppearance, label: "Blinking cursor", help: "Blink the editor cursor."},
	{key: "ui.reduced_motion", page: pageAppearance, label: "Reduced motion", help: "Turn off UI and theme animations."},
	{key: "sidebar.visible", page: pageAppearance, label: "Show sidebar", help: "Show the file tree sidebar."},
	{key: "sidebar.width", page: pageAppearance, label: "Sidebar width", help: "Left sidebar width in columns.", min: 12, max: 80, step: 1},
	{key: "ui.zen_width", page: pageAppearance, label: "Zen width", help: "Zen mode text width (Auto: 75% of window, 80–140 cols).", min: 40, max: 400, step: 4, offBelow: true, zeroLabel: "Auto"},
	{key: "ui.right_panel_width", page: pageAppearance, label: "Right panel width", help: "Right panel width in columns.", min: 12, max: 120, step: 1},
	{key: "ui.bottom_panel_height", page: pageAppearance, label: "Bottom panel height", help: "Bottom panel height in rows.", min: 3, max: 60, step: 1},
	{key: "ui.transparent_background", page: pageAppearance, label: "Transparent background",
		help: "Use terminal background behind editor and sidebar; menus and dialogs stay solid."},

	{key: "keymap", page: pageKeyboard, label: "Keymap preset",
		help:     "Shortcut preset. Custom keybindings still win.",
		keywords: []string{"keymap", "preset", "vim", "vscode", "vs code", "emacs", "shortcuts", "mdo basic", "the pro", "pretty cool", "the wizard"},
		options: []option{
			{Value: settings.KeymapMDOBasic, Label: settings.KeymapLabel(settings.KeymapMDOBasic)},
			{Value: settings.KeymapThePro, Label: settings.KeymapLabel(settings.KeymapThePro)},
			{Value: settings.KeymapPrettyCool, Label: settings.KeymapLabel(settings.KeymapPrettyCool)},
			{Value: settings.KeymapTheWizard, Label: settings.KeymapLabel(settings.KeymapTheWizard)},
		}},

	{key: "editor.tab_width", page: pageEditor, label: "Tab width", help: "Columns per indentation level.", min: 1, max: 16, step: 1},
	{key: "editor.soft_tabs", page: pageEditor, label: "Indent with spaces", help: "Insert spaces instead of tabs."},
	{key: "editor.soft_wrap", page: pageEditor, label: "Word wrap", help: "Wrap long lines."},
	{key: "editor.wrap_column", page: pageEditor, label: "Wrap column", help: "Wrap column (0 = window edge).", min: 20, max: 400, step: 5, offBelow: true},
	{key: "editor.line_numbers", page: pageEditor, label: "Line numbers", help: "Show gutter line numbers."},
	{key: "editor.highlight_current_line", page: pageEditor, label: "Highlight current line", help: "Highlight the active line."},
	{key: "editor.show_whitespace", page: pageEditor, label: "Show whitespace", help: "Render spaces and tabs."},
	{key: "editor.mouse", page: pageEditor, label: "Mouse support", help: "Enable mouse click, drag, and scroll."},
	{key: "editor.scroll_speed", page: pageEditor, label: "Scroll speed", help: "Lines per wheel notch.", min: 1, max: 20, step: 1},
	{key: "date_format", page: pageEditor, label: "Date format", help: "Format for Insert Date, {{date}}, and daily headings (e.g. YYYY-MM-DD, DD/MM/YYYY)."},

	{key: "autosave.mode", page: pageFiles, label: "Autosave", help: "Save modified files automatically.",
		options: []option{{Value: settings.AutosaveOff, Label: "Off"}, {Value: settings.AutosaveAfterDelay, Label: "After a delay"}, {Value: settings.AutosaveFocusChange, Label: "On focus change"}}},
	{key: "autosave.delay_ms", page: pageFiles, label: "Autosave delay (ms)", help: "Idle milliseconds before autosave.", min: 250, max: 600000, step: 250},

	{key: "spell.enabled", page: pageSpelling, label: "Check spelling", help: "Underline misspelled words as you type."},
	{key: "spell.language", page: pageSpelling, label: "Language", help: "Spellcheck dictionary language."},

	{key: "grammar.enabled", page: pageGrammar, label: "Check grammar", help: "Check prose grammar."},
	{key: "grammar.provider", page: pageGrammar, label: "Provider", help: "Built-in rules run offline; servers may be local (Ollama, LM Studio) or remote.", keywords: aiDataKeywords,
		options: []option{{Value: settings.GrammarOff, Label: "Off"}, {Value: settings.GrammarRules, Label: "Built-in rules"}, {Value: settings.GrammarOpenAI, Label: "OpenAI-compatible"}}},
	{key: "grammar.base_url", page: pageGrammar, label: "Base URL", help: "OpenAI-compatible server URL.", keywords: aiDataKeywords},
	{key: "grammar.model", page: pageGrammar, label: "Model", help: "Model name."},
	{key: "grammar.api_key", page: pageGrammar, label: "API key", help: "Optional API key (stored in config).", secret: true},
	{key: "grammar.timeout_seconds", page: pageGrammar, label: "Timeout (seconds)", help: "Request timeout in seconds (+2m while a model loads).", min: 1, max: 600, step: 5},
	{key: "grammar.check_on_save", page: pageGrammar, label: "Check on save", help: "Check the full document on save."},

	{key: "voice.stt_base_url", page: pageVoice, label: "Transcription URL", help: "OpenAI-compatible /v1 or whisper.cpp server for voice dictation.", keywords: []string{"voice", "vtt", "stt", "whisper", "dictation"}},
	{key: "voice.stt_model", page: pageVoice, label: "Transcription model", help: "Model name sent for dictation.", keywords: []string{"voice", "vtt", "stt", "whisper"}},
	{key: "voice.stt_api_key", page: pageVoice, label: "Transcription API key", help: "Optional API key for dictation.", secret: true},
	{key: "voice.stt_device", page: pageVoice, label: "Microphone device", help: "Audio capture device (empty uses system default).", keywords: []string{"mic", "audio", "alsa", "dshow"}},
	{key: "voice.stt_language", page: pageVoice, label: "Dictation language", help: "ISO language code such as en (empty auto-detects)."},
	{key: "voice.tts_backend", page: pageVoice, label: "Speech engine", help: "Text-to-speech backend for reading aloud.", keywords: []string{"tts", "speech", "piper", "espeak", "say"},
		options: []option{
			{Value: settings.TTSBackendAuto, Label: "Auto"},
			{Value: settings.TTSBackendPiper, Label: "Piper"},
			{Value: settings.TTSBackendEspeak, Label: "espeak-ng"},
			{Value: settings.TTSBackendSpdSay, Label: "spd-say"},
			{Value: settings.TTSBackendSay, Label: "macOS say"},
		}},
	{key: "voice.piper_dir", page: pageVoice, label: "Piper voices folder", help: "Folder containing Piper .onnx voice models.", path: true},
	{key: "voice.tts_voice", page: pageVoice, label: "Speech voice", help: "Voice name for Piper or system TTS."},
	{key: "voice.summary_base_url", page: pageVoice, label: "Summary URL", help: "Server for screen summary (empty uses Grammar URL).", keywords: []string{"summary", "screen", "ai"}},
	{key: "voice.summary_model", page: pageVoice, label: "Summary model", help: "Model for screen summary (empty uses Grammar model)."},
	{key: "voice.summary_api_key", page: pageVoice, label: "Summary API key", help: "Optional API key for screen summary.", secret: true},
	{key: "voice.show_dictate_button", page: pageVoice, label: "Show dictation button", help: "Keep a clickable dictation button visible in the status bar.", keywords: []string{"voice", "dictate", "mic", "button", "status"}},

	{key: "vault.root", page: pageFolder, label: "Start folder", help: "Folder opened when starting mdo from home (applies on restart).", path: true, restart: true},
	{key: "vault.ignore", page: pageFolder, label: "Folders and files to skip", help: "Comma-separated glob patterns excluded from search, links, and tree (e.g. drafts/, *.tmp, archive/**)."},
	{key: "vault.follow_outside_symlinks", page: pageFolder, label: "Include linked folders from elsewhere", help: "Follow symlinks to external folders (read-only outside this folder)."},
	{key: "notes.folder", page: pageFolder, label: "Folder for new notes", help: "Default folder for new notes (empty = root). Tab completes.", path: true},
	{key: "notes.template", page: pageFolder, label: "Note template", help: "Template for notes created from missing links and New from Template. Tab completes.", path: true},
	{key: "notes.templates_folder", page: pageFolder, label: "Templates folder", help: "Folder for New from Template (empty = templates/). Excluded from search and links. Tab completes.", path: true},
	{key: "notes.exports_folder", page: pageFolder, label: "Exports folder", help: "Export output folder (empty = exports/). Excluded from Quick Open and backups. Tab completes.", path: true},
	{key: "history.enabled", page: pageFolder, label: "Keep version history in every folder", help: "Save earlier copies outside the folder (" + history.Summary() + "). Existing copies stay until cleared.", keywords: historyDataKeywords},
}

var sectionPages = map[string]string{
	"editor": pageEditor, "autosave": pageFiles, "sidebar": pageAppearance, "ui": pageAppearance,
	"spell": pageSpelling, "grammar": pageGrammar, "voice": pageVoice, "vault": pageFolder, "notes": pageFolder, "history": pageFolder,
}

var skippedKeys = []string{"version"}

func humanize(tag string) string {
	words := strings.ReplaceAll(tag, "_", " ")
	if words == "" {
		return tag
	}
	return strings.ToUpper(words[:1]) + words[1:]
}

func discoverFields() []*field {
	var found []*field
	var walk func(t reflect.Type, prefix string, index []int)
	walk = func(t reflect.Type, prefix string, index []int) {
		for i := 0; i < t.NumField(); i++ {
			sf := t.Field(i)
			tag := strings.Split(sf.Tag.Get("toml"), ",")[0]
			if tag == "" || tag == "-" {
				continue
			}
			key := tag
			if prefix != "" {
				key = prefix + "." + tag
			}
			at := append(slices.Clone(index), i)
			var kind fieldKind
			switch {
			case sf.Type.Kind() == reflect.Struct:
				walk(sf.Type, key, at)
				continue
			case sf.Type.Kind() == reflect.Bool:
				kind = fieldBool
			case sf.Type.Kind() == reflect.Int:
				kind = fieldInt
			case sf.Type.Kind() == reflect.String:
				kind = fieldString
			case sf.Type.Kind() == reflect.Slice && sf.Type.Elem().Kind() == reflect.String:
				kind = fieldList
			default:
				continue
			}
			if slices.Contains(skippedKeys, key) {
				continue
			}
			found = append(found, &field{meta: metaFor(key, tag, kind), index: at, kind: kind})
		}
	}
	walk(reflect.TypeOf(settings.Settings{}), "", nil)
	rank := func(f *field) int {
		for i, m := range known {
			if m.key == f.key {
				return i
			}
		}
		return len(known)
	}
	slices.SortStableFunc(found, func(a, b *field) int { return rank(a) - rank(b) })
	return found
}

func metaFor(key, tag string, kind fieldKind) meta {
	for _, m := range known {
		if m.key == key {
			return m
		}
	}
	section, _, nested := strings.Cut(key, ".")
	m := meta{key: key, label: humanize(tag), help: "Saved in your settings file as " + key + ".", page: pageEditor}
	if page, ok := sectionPages[section]; ok && nested {
		m.page = page
	}
	if kind == fieldInt {
		m.min, m.max, m.step = 0, 1<<30, 1
	}
	return m
}

func (f *field) get(s settings.Settings) any {
	if f.owner != "" {
		return f.optionValue(s)
	}
	return reflect.ValueOf(&s).Elem().FieldByIndex(f.index).Interface()
}

func (f *field) defaultValue() any {
	if f.owner != "" {
		return f.coerce(f.option.Default, f.zero())
	}
	return f.get(settings.Default())
}

func (f *field) zero() any {
	switch f.kind {
	case fieldBool:
		return false
	case fieldInt:
		return 0
	case fieldList:
		return []string(nil)
	}
	return ""
}

func (f *field) coerce(v, fallback any) any {
	switch f.kind {
	case fieldBool:
		if on, ok := v.(bool); ok {
			return on
		}
	case fieldInt:
		switch n := v.(type) {
		case int:
			return n
		case int64:
			return int(n)
		case float64:
			return int(n)
		}
	case fieldString:
		if text, ok := v.(string); ok {
			return text
		}
	case fieldList:
		switch list := v.(type) {
		case []string:
			return slices.Clone(list)
		case []any:
			out := make([]string, 0, len(list))
			for _, item := range list {
				if text, ok := item.(string); ok {
					out = append(out, text)
				}
			}
			return out
		}
	}
	return fallback
}

func (f *field) optionValue(s settings.Settings) any {
	fallback := f.defaultValue()
	stored, ok := s.Plugins[f.owner].Options[f.option.Key]
	if !ok {
		return fallback
	}
	return f.coerce(stored, fallback)
}

func (f *field) set(s *settings.Settings, v any) {
	if f.owner != "" {
		f.setOption(s, v)
		return
	}
	target := reflect.ValueOf(s).Elem().FieldByIndex(f.index)
	if list, ok := v.([]string); ok {
		v = slices.Clone(list)
	}
	target.Set(reflect.ValueOf(v))
}

func (f *field) setOption(s *settings.Settings, v any) {
	if s.Plugins == nil {
		s.Plugins = map[string]settings.Plugin{}
	}
	entry, ok := s.Plugins[f.owner]
	if !ok {
		entry = settings.Plugin{Enabled: f.ownerOnOff}
	}
	options := map[string]any{}
	for k, stored := range entry.Options {
		options[k] = stored
	}
	if n, isInt := v.(int); isInt && f.max > f.min {
		v = min(f.max, max(f.min, n))
	}
	if reflect.DeepEqual(normalizeEmpty(v), normalizeEmpty(f.defaultValue())) {
		delete(options, f.option.Key)
	} else if list, isList := v.([]string); isList {
		stored := make([]any, len(list))
		for i, item := range list {
			stored[i] = item
		}
		options[f.option.Key] = stored
	} else {
		options[f.option.Key] = v
	}
	entry.Options = options
	if len(options) == 0 {
		entry.Options = nil
	}
	s.Plugins[f.owner] = entry
}

func (f *field) rangeNote(v any) string {
	n, isInt := v.(int)
	if f.owner == "" || !isInt || f.max <= f.min || (n >= f.min && n <= f.max) {
		return ""
	}
	return fmt.Sprintf("%s = %d is out of range %d..%d; using %d", f.key, n, f.min, f.max, min(f.max, max(f.min, n)))
}

func (f *field) isDefault(s settings.Settings) bool {
	return reflect.DeepEqual(normalizeEmpty(f.get(s)), normalizeEmpty(f.defaultValue()))
}

func optionField(owner string, enabledByDefault bool, page string, spec plugin.OptionSpec) *field {
	f := &field{owner: owner, option: spec, ownerOnOff: enabledByDefault}
	f.meta = meta{key: "plugins." + owner + "." + spec.Key, page: page, label: spec.Label, help: spec.Description}
	if f.label == "" {
		f.label = humanize(spec.Key)
	}
	switch spec.Kind {
	case plugin.OptionBool:
		f.kind = fieldBool
	case plugin.OptionInt:
		f.kind = fieldInt
		f.min, f.max, f.meta.step = spec.Min, spec.Max, 1
		if f.max <= f.min {
			f.min, f.max = 0, 1<<30
		}
	case plugin.OptionList:
		f.kind = fieldList
	case plugin.OptionChoice:
		f.kind = fieldString
		for _, choice := range spec.Choices {
			f.options = append(f.options, option{Value: choice, Label: choice})
		}
	default:
		f.kind = fieldString
	}
	return f
}

func normalizeEmpty(v any) any {
	if list, ok := v.([]string); ok && len(list) == 0 {
		return []string(nil)
	}
	return v
}

func (f *field) step(current, direction int) int {
	next := current + direction*f.meta.step
	if f.offBelow {
		switch {
		case current < f.min && direction > 0:
			return f.min
		case next < f.min:
			return 0
		}
	}
	return min(f.max, max(f.min, next))
}

func (f *field) parse(text string) (any, string) {
	switch f.kind {
	case fieldInt:
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			return nil, "Enter a whole number"
		}
		return n, ""
	case fieldList:
		var out []string
		for _, part := range strings.Split(text, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
		return out, ""
	}
	return text, ""
}

func (f *field) format(v any) string {
	switch value := v.(type) {
	case bool:
		if value {
			return "On"
		}
		return "Off"
	case int:
		if value == 0 && f.zeroLabel != "" {
			return f.zeroLabel
		}
		return strconv.Itoa(value)
	case []string:
		return strings.Join(value, ", ")
	case string:
		return value
	}
	return ""
}

func (f *field) optionLabel(value string, options []option) string {
	for _, o := range options {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

func notesFor(key string, notes []string) string {
	var mine []string
	for _, n := range notes {
		if strings.HasPrefix(n, key+" ") {
			mine = append(mine, n)
		}
	}
	return strings.Join(mine, "; ")
}

func validationNote(current settings.Settings, f *field, v any) string {
	if f.owner != "" {
		return f.rangeNote(v)
	}
	probe := current
	probe.Keybindings = map[string][]string{}
	probe.Plugins = nil
	f.set(&probe, v)
	return notesFor(f.key, probe.Validate())
}
