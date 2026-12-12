package settings

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/theme"
)

const CurrentVersion = 3

const (
	AutosaveOff         = "off"
	AutosaveAfterDelay  = "after-delay"
	AutosaveFocusChange = "on-focus-change"

	GrammarOff    = "off"
	GrammarRules  = "rules"
	GrammarOpenAI = "openai-compatible"

	DefaultGrammarBaseURL = "http://localhost:11434/v1"
	DefaultSTTBaseURL     = "http://localhost:8080/v1"
	DefaultSTTModel       = "whisper-1"
	DefaultDateFormat     = "YYYY-MM-DD"

	TTSBackendAuto   = "auto"
	TTSBackendPiper  = "piper"
	TTSBackendEspeak = "espeak"
	TTSBackendSpdSay = "spd-say"
	TTSBackendSay    = "say"

	IconsNerd    = "nerd"
	IconsUnicode = "unicode"
	IconsASCII   = "ascii"

	DensityBigusMonitor = "bigus-monitor"
	DensityCozy         = "cozy"
	DensityCompact      = "compact"
	DensitySoSmol       = "so-smol"

	KeymapMDOBasic   = "mdo-basic"
	KeymapThePro     = "the-pro"
	KeymapPrettyCool = "pretty-cool"
	KeymapTheWizard  = "the-wizard"

	CursorBar       = "bar"
	CursorBlock     = "block"
	CursorUnderline = "underline"
)

var TTSBackends = []string{TTSBackendAuto, TTSBackendPiper, TTSBackendEspeak, TTSBackendSpdSay, TTSBackendSay}

func NormalizeTTSBackend(v string) string {
	norm := strings.ToLower(strings.TrimSpace(v))
	norm = strings.NewReplacer("_", "-", " ", "-").Replace(norm)
	for _, ok := range TTSBackends {
		if norm == ok {
			return ok
		}
	}
	return TTSBackendAuto
}

var Densities = []string{DensityBigusMonitor, DensityCozy, DensityCompact, DensitySoSmol}

func NormalizeDensity(v string) string {
	norm := strings.ToLower(strings.TrimSpace(v))
	norm = strings.NewReplacer("_", "-", " ", "-").Replace(norm)
	for _, ok := range Densities {
		if norm == ok {
			return ok
		}
	}
	return DensityCozy
}

func DensityLabel(v string) string {
	switch NormalizeDensity(v) {
	case DensityBigusMonitor:
		return "Bigus Monitor"
	case DensityCompact:
		return "Compact"
	case DensitySoSmol:
		return "So Smol"
	default:
		return "Cozy"
	}
}

var Keymaps = []string{KeymapMDOBasic, KeymapThePro, KeymapPrettyCool, KeymapTheWizard}

func NormalizeKeymap(v string) string {
	norm := strings.ToLower(strings.TrimSpace(v))
	norm = strings.NewReplacer("_", "-", " ", "-").Replace(norm)
	for _, ok := range Keymaps {
		if norm == ok {
			return ok
		}
	}
	return KeymapMDOBasic
}

func KeymapLabel(v string) string {
	switch NormalizeKeymap(v) {
	case KeymapThePro:
		return "The Pro"
	case KeymapPrettyCool:
		return "Pretty Cool"
	case KeymapTheWizard:
		return "The Wizard"
	default:
		return "MDO Basic"
	}
}

func KeymapDescription(v string) string {
	switch NormalizeKeymap(v) {
	case KeymapThePro:
		return "Vim-style navigation and chords"
	case KeymapPrettyCool:
		return "VS Code shortcuts"
	case KeymapTheWizard:
		return "Emacs-style chords"
	default:
		return "Default MDO shortcuts"
	}
}

const LanguageAuto = "auto"

var Languages = []string{LanguageAuto, "en", "en_US", "en_GB"}

type Settings struct {
	Version int    `toml:"version"`
	Theme   string `toml:"theme"`

	DateFormat string `toml:"date_format"`

	Editor   Editor   `toml:"editor"`
	Autosave Autosave `toml:"autosave"`
	Sidebar  Sidebar  `toml:"sidebar"`
	UI       UI       `toml:"ui"`
	Spell    Spell    `toml:"spell"`
	Grammar  Grammar  `toml:"grammar"`
	Voice    Voice    `toml:"voice"`
	Vault    Vault    `toml:"vault"`
	Notes    Notes    `toml:"notes"`
	History  History  `toml:"history"`

	Keymap      string              `toml:"keymap"`
	Keybindings map[string][]string `toml:"keybindings"`

	Plugins map[string]Plugin `toml:"plugins"`
}

type Editor struct {
	TabWidth int `toml:"tab_width"`

	SoftTabs bool `toml:"soft_tabs"`
	SoftWrap bool `toml:"soft_wrap"`

	WrapColumn           int  `toml:"wrap_column"`
	LineNumbers          bool `toml:"line_numbers"`
	HighlightCurrentLine bool `toml:"highlight_current_line"`
	ShowWhitespace       bool `toml:"show_whitespace"`
	Mouse                bool `toml:"mouse"`

	ScrollSpeed int `toml:"scroll_speed"`
}

type Autosave struct {
	Mode    string `toml:"mode"`
	DelayMS int    `toml:"delay_ms"`
}

func (a Autosave) Delay() time.Duration { return time.Duration(a.DelayMS) * time.Millisecond }

type Sidebar struct {
	Visible bool `toml:"visible"`
	Width   int  `toml:"width"`
}

const (
	ZenWidthMin = 40
	ZenWidthMax = 400
)

type UI struct {
	Icons   string `toml:"icons"`
	Density string `toml:"density"`

	ReducedMotion bool `toml:"reduced_motion"`
	ShowStats     bool `toml:"show_stats"`

	CursorShape string `toml:"cursor_shape"`
	CursorBlink bool   `toml:"cursor_blink"`

	RightPanelWidth   int `toml:"right_panel_width"`
	BottomPanelHeight int `toml:"bottom_panel_height"`

	TransparentBackground bool `toml:"transparent_background"`

	ZenWidth int `toml:"zen_width"`
}

type Spell struct {
	Enabled bool `toml:"enabled"`

	Language string `toml:"language"`
}

type Grammar struct {
	Enabled bool `toml:"enabled"`

	Provider       string `toml:"provider"`
	BaseURL        string `toml:"base_url"`
	Model          string `toml:"model"`
	APIKey         string `toml:"api_key"`
	TimeoutSeconds int    `toml:"timeout_seconds"`
	CheckOnSave    bool   `toml:"check_on_save"`
}

func (g Grammar) Timeout() time.Duration { return time.Duration(g.TimeoutSeconds) * time.Second }

func (g Grammar) Active() bool { return g.Enabled && g.Provider != GrammarOff }

type Voice struct {
	STTBaseURL     string `toml:"stt_base_url"`
	STTModel       string `toml:"stt_model"`
	STTAPIKey      string `toml:"stt_api_key"`
	STTDevice      string `toml:"stt_device"`
	STTLanguage    string `toml:"stt_language"`
	TTSBackend     string `toml:"tts_backend"`
	PiperDir       string `toml:"piper_dir"`
	TTSVoice       string `toml:"tts_voice"`
	SummaryBaseURL string `toml:"summary_base_url"`
	SummaryModel   string `toml:"summary_model"`
	SummaryAPIKey  string `toml:"summary_api_key"`
}

type Vault struct {
	Root string `toml:"root"`

	Ignore []string `toml:"ignore"`

	FollowOutsideSymlinks bool `toml:"follow_outside_symlinks"`

	ShowHidden string `toml:"show_hidden"`
}

const (
	HiddenAuto = "auto"
	HiddenShow = "show"
	HiddenHide = "hide"
)

func (v Vault) HiddenShown(code bool) bool {
	switch v.ShowHidden {
	case HiddenShow:
		return true
	case HiddenHide:
		return false
	}
	return code
}

type History struct {
	Enabled bool `toml:"enabled"`
}

type Notes struct {
	Folder string `toml:"folder"`

	Template string `toml:"template"`

	TemplatesFolder string `toml:"templates_folder"`

	ExportsFolder string `toml:"exports_folder"`

	FolderKind string `toml:"-"`
}

const (
	DefaultTemplatesFolder = "templates"
	DefaultExportsFolder   = "exports"
)

func (n Notes) ExportsDir() string {
	if dir, ok := SafeFolderPath(n.ExportsFolder); ok && dir != "" && dir != "." {
		return dir
	}
	return DefaultExportsFolder
}

func (n Notes) TemplatesDir() string {
	if n.TemplatesFolder == "" {
		return DefaultTemplatesFolder
	}
	return n.TemplatesFolder
}

func (n Notes) InTemplates(rel string) bool {
	dir := n.TemplatesDir()
	return len(rel) > len(dir) && rel[len(dir)] == '/' && strings.EqualFold(rel[:len(dir)], dir)
}

type Plugin struct {
	Enabled bool `toml:"enabled"`

	Options map[string]any `toml:"-"`
}

func Default() Settings {
	return Settings{
		Version:    CurrentVersion,
		Theme:      theme.DefaultID,
		DateFormat: DefaultDateFormat,
		Editor: Editor{
			TabWidth: 4, SoftTabs: true, SoftWrap: true, WrapColumn: 0,
			LineNumbers: true, HighlightCurrentLine: true, ShowWhitespace: false,
			Mouse: true, ScrollSpeed: 3,
		},
		Autosave: Autosave{Mode: AutosaveAfterDelay, DelayMS: 1000},
		Sidebar:  Sidebar{Visible: true, Width: 28},
		UI: UI{
			Icons: IconsUnicode, Density: DensityCozy, ReducedMotion: false, CursorShape: CursorBar, CursorBlink: true,
			RightPanelWidth: 32, BottomPanelHeight: 10,
		},
		Spell: Spell{Enabled: true, Language: LanguageAuto},
		Grammar: Grammar{
			Enabled: false, Provider: GrammarRules, BaseURL: DefaultGrammarBaseURL,
			Model: "llama3.2", TimeoutSeconds: 30, CheckOnSave: false,
		},
		Voice: Voice{
			STTBaseURL: DefaultSTTBaseURL,
			STTModel:   DefaultSTTModel,
			TTSBackend: TTSBackendAuto,
		},
		Vault:       Vault{Ignore: []string{".git/**", "node_modules/**", ".obsidian/**", ".trash/**"}, ShowHidden: HiddenAuto},
		Notes:       Notes{},
		History:     History{Enabled: true},
		Keymap:      KeymapMDOBasic,
		Keybindings: map[string][]string{},
		Plugins:     map[string]Plugin{},
	}
}

func (s Settings) PluginEnabled(id string, def bool) bool {
	if p, ok := s.Plugins[id]; ok {
		return p.Enabled
	}
	return def
}

type validator struct {
	notes []string
}

func (v *validator) note(format string, args ...any) {
	v.notes = append(v.notes, fmt.Sprintf(format, args...))
}

func (v *validator) clamp(key string, val *int, lo, hi int) {
	if *val < lo || *val > hi {
		fixed := min(hi, max(lo, *val))
		v.note("%s = %d is out of range %d..%d; using %d", key, *val, lo, hi, fixed)
		*val = fixed
	}
}

func (v *validator) oneOf(key string, val *string, def string, valid ...string) {
	norm := strings.ToLower(strings.TrimSpace(*val))
	norm = strings.NewReplacer("_", "-", " ", "-").Replace(norm)
	for _, ok := range valid {
		if norm == strings.ToLower(strings.ReplaceAll(ok, "_", "-")) {
			*val = ok
			return
		}
	}
	v.note("%s = %q is not one of %s; using %q", key, *val, strings.Join(valid, ", "), def)
	*val = def
}

func (s *Settings) Validate() []string {
	var v validator
	d := Default()

	if s.Version <= 0 {
		s.Version = CurrentVersion
	}
	if strings.TrimSpace(s.Theme) == "" {
		v.note("theme is empty; using %q", d.Theme)
		s.Theme = d.Theme
	}
	if !datefmt.Valid(s.DateFormat) {
		v.note("date_format = %q is not a date format (try YYYY-MM-DD or DD/MM/YYYY); using %q", s.DateFormat, d.DateFormat)
		s.DateFormat = d.DateFormat
	}

	s.validateEditor(&v, d)
	s.validateUI(&v, d)
	s.validateProofing(&v, d)
	s.validateVoice(&v, d)
	s.validateVaultAndNotes(&v)
	s.validateKeys(&v, d)

	if s.Plugins == nil {
		s.Plugins = map[string]Plugin{}
	}
	return v.notes
}

func (s *Settings) validateEditor(v *validator, d Settings) {
	v.clamp("editor.tab_width", &s.Editor.TabWidth, 1, 16)
	if s.Editor.WrapColumn != 0 {
		v.clamp("editor.wrap_column", &s.Editor.WrapColumn, 20, 400)
	}
	v.clamp("editor.scroll_speed", &s.Editor.ScrollSpeed, 1, 20)
	v.oneOf("autosave.mode", &s.Autosave.Mode, d.Autosave.Mode, AutosaveOff, AutosaveAfterDelay, AutosaveFocusChange)
	v.clamp("autosave.delay_ms", &s.Autosave.DelayMS, 250, 600000)
}

func (s *Settings) validateUI(v *validator, d Settings) {
	v.clamp("sidebar.width", &s.Sidebar.Width, 12, 80)
	v.oneOf("ui.icons", &s.UI.Icons, d.UI.Icons, IconsNerd, IconsUnicode, IconsASCII)
	if strings.TrimSpace(s.UI.Density) == "" {
		s.UI.Density = d.UI.Density
	} else {
		v.oneOf("ui.density", &s.UI.Density, d.UI.Density, Densities...)
	}
	v.oneOf("ui.cursor_shape", &s.UI.CursorShape, d.UI.CursorShape, CursorBar, CursorBlock, CursorUnderline)
	v.clamp("ui.right_panel_width", &s.UI.RightPanelWidth, 12, 120)
	v.clamp("ui.bottom_panel_height", &s.UI.BottomPanelHeight, 3, 60)
	if s.UI.ZenWidth != 0 {
		v.clamp("ui.zen_width", &s.UI.ZenWidth, ZenWidthMin, ZenWidthMax)
	}
}

func (s *Settings) validateProofing(v *validator, d Settings) {
	v.oneOf("spell.language", &s.Spell.Language, d.Spell.Language, Languages...)
	v.oneOf("grammar.provider", &s.Grammar.Provider, d.Grammar.Provider, GrammarOff, GrammarRules, GrammarOpenAI)
	s.Grammar.BaseURL = strings.TrimRight(strings.TrimSpace(s.Grammar.BaseURL), "/")
	if u := strings.ToLower(s.Grammar.BaseURL); !(strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) ||
		strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://") == "" {
		v.note("grammar.base_url = %q is not an http(s) URL; using %q", s.Grammar.BaseURL, d.Grammar.BaseURL)
		s.Grammar.BaseURL = d.Grammar.BaseURL
	}
	v.clamp("grammar.timeout_seconds", &s.Grammar.TimeoutSeconds, 1, 600)
}

func (s *Settings) validateVoice(v *validator, d Settings) {
	s.Voice.STTBaseURL = strings.TrimRight(strings.TrimSpace(s.Voice.STTBaseURL), "/")
	if s.Voice.STTBaseURL == "" {
		s.Voice.STTBaseURL = d.Voice.STTBaseURL
	} else if !isHTTPURL(s.Voice.STTBaseURL) {
		v.note("voice.stt_base_url = %q is not an http(s) URL; using %q", s.Voice.STTBaseURL, d.Voice.STTBaseURL)
		s.Voice.STTBaseURL = d.Voice.STTBaseURL
	}
	s.Voice.STTModel = strings.TrimSpace(s.Voice.STTModel)
	if s.Voice.STTModel == "" {
		s.Voice.STTModel = d.Voice.STTModel
	}
	s.Voice.STTDevice = strings.TrimSpace(s.Voice.STTDevice)
	s.Voice.STTLanguage = strings.TrimSpace(s.Voice.STTLanguage)
	if strings.TrimSpace(s.Voice.TTSBackend) == "" {
		s.Voice.TTSBackend = d.Voice.TTSBackend
	} else {
		v.oneOf("voice.tts_backend", &s.Voice.TTSBackend, d.Voice.TTSBackend, TTSBackends...)
	}
	s.Voice.PiperDir = strings.TrimSpace(s.Voice.PiperDir)
	s.Voice.TTSVoice = strings.TrimSpace(s.Voice.TTSVoice)
	s.Voice.SummaryBaseURL = strings.TrimRight(strings.TrimSpace(s.Voice.SummaryBaseURL), "/")
	if s.Voice.SummaryBaseURL != "" && !isHTTPURL(s.Voice.SummaryBaseURL) {
		v.note("voice.summary_base_url = %q is not an http(s) URL; clearing it", s.Voice.SummaryBaseURL)
		s.Voice.SummaryBaseURL = ""
	}
	s.Voice.SummaryModel = strings.TrimSpace(s.Voice.SummaryModel)
}

func isHTTPURL(raw string) bool {
	u := strings.ToLower(raw)
	if !(strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) {
		return false
	}
	return strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://") != ""
}

func (s *Settings) validateVaultAndNotes(v *validator) {
	s.Notes.Folder = strings.Trim(strings.ReplaceAll(strings.TrimSpace(s.Notes.Folder), "\\", "/"), "/")
	for _, part := range strings.Split(s.Notes.Folder, "/") {
		if part == ".." {
			v.note("notes.folder = %q must stay inside the vault; using the vault root", s.Notes.Folder)
			s.Notes.Folder = ""
			break
		}
	}

	s.Notes.TemplatesFolder = strings.Trim(strings.ReplaceAll(strings.TrimSpace(s.Notes.TemplatesFolder), "\\", "/"), "/")
	for _, part := range strings.Split(s.Notes.TemplatesFolder, "/") {
		if part == ".." {
			v.note("notes.templates_folder = %q must stay inside the vault; using %q", s.Notes.TemplatesFolder, DefaultTemplatesFolder)
			s.Notes.TemplatesFolder = ""
			break
		}
	}

	var ignore []string
	for _, g := range s.Vault.Ignore {
		if g = strings.TrimSpace(g); g != "" {
			ignore = append(ignore, g)
		}
	}
	s.Vault.Ignore = ignore
	switch s.Vault.ShowHidden {
	case HiddenAuto, HiddenShow, HiddenHide:
	case "":
		s.Vault.ShowHidden = HiddenAuto
	default:
		v.note("vault.show_hidden = %q is not auto, show or hide; using auto", s.Vault.ShowHidden)
		s.Vault.ShowHidden = HiddenAuto
	}
}

func (s *Settings) validateKeys(v *validator, d Settings) {
	if strings.TrimSpace(s.Keymap) == "" {
		s.Keymap = d.Keymap
	} else {
		v.oneOf("keymap", &s.Keymap, d.Keymap, Keymaps...)
	}

	if s.Keybindings == nil {
		s.Keybindings = map[string][]string{}
	}
	ids := make([]string, 0, len(s.Keybindings))
	for id := range s.Keybindings {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			v.note("keybindings: ignoring a binding with an empty command id")
			delete(s.Keybindings, id)
			continue
		}
		keys := []string{}
		for _, k := range s.Keybindings[id] {
			if k = strings.ToLower(strings.TrimSpace(k)); k != "" {
				keys = append(keys, k)
			}
		}
		s.Keybindings[id] = keys
	}
}
