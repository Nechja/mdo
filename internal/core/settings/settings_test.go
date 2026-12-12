package settings

import (
	"reflect"
	"strings"
	"testing"
)

func TestDefaultsAreAlreadyValid(t *testing.T) {
	s := Default()
	if notes := s.Validate(); len(notes) != 0 {
		t.Errorf("Default() needed repairs: %v", notes)
	}
	if !reflect.DeepEqual(s, Default()) {
		t.Error("Validate changed the defaults")
	}
}

func TestValidateClampsAndExplains(t *testing.T) {
	s := Default()
	s.Editor.TabWidth = 0
	s.Editor.WrapColumn = 5
	s.Editor.ScrollSpeed = 999
	s.Autosave.Mode = "sometimes"
	s.Autosave.DelayMS = 1
	s.Sidebar.Width = 500
	s.Spell.Language = "fr_FR"
	s.Grammar.Provider = "magic"
	s.Grammar.BaseURL = "localhost:11434"
	s.Grammar.TimeoutSeconds = -3
	s.Theme = "  "
	s.DateFormat = "no date here"
	s.Notes.Folder = "../outside"

	notes := s.Validate()
	want := Default()
	if !reflect.DeepEqual(s.Editor, Editor{TabWidth: 1, SoftTabs: true, SoftWrap: true, WrapColumn: 20, LineNumbers: true, HighlightCurrentLine: true, Mouse: true, ScrollSpeed: 20}) {
		t.Errorf("editor = %+v", s.Editor)
	}
	if s.Autosave != (Autosave{Mode: want.Autosave.Mode, DelayMS: 250}) || s.Sidebar.Width != 80 {
		t.Errorf("autosave = %+v, sidebar = %+v", s.Autosave, s.Sidebar)
	}
	if s.Spell.Language != LanguageAuto || s.Grammar.Provider != want.Grammar.Provider ||
		s.Grammar.BaseURL != DefaultGrammarBaseURL || s.Grammar.TimeoutSeconds != 1 {
		t.Errorf("spell = %+v, grammar = %+v", s.Spell, s.Grammar)
	}
	if s.Theme != want.Theme || s.DateFormat != DefaultDateFormat || s.Notes.Folder != "" {
		t.Errorf("theme %q date %q folder %q", s.Theme, s.DateFormat, s.Notes.Folder)
	}
	all := strings.Join(notes, "\n")
	for _, key := range []string{"editor.tab_width", "editor.wrap_column", "editor.scroll_speed", "autosave.mode", "autosave.delay_ms",
		"sidebar.width", "spell.language", "grammar.provider", "grammar.base_url", "grammar.timeout_seconds", "theme", "date_format", "notes.folder"} {
		if !strings.Contains(all, key) {
			t.Errorf("no note mentions %s:\n%s", key, all)
		}
	}
	if again := s.Validate(); len(again) != 0 {
		t.Errorf("Validate is not idempotent: %v", again)
	}
}

func TestValidateAcceptsReasonableSpellings(t *testing.T) {
	s := Default()
	s.Spell.Language = "en-gb"
	s.Autosave.Mode = "After_Delay"
	s.Grammar.Provider = "OpenAI-Compatible"
	s.Grammar.BaseURL = "https://example.test/v1/"
	s.Editor.WrapColumn = 0
	s.DateFormat = "Jan 2, 2006"
	s.Notes.Folder = "/inbox/daily/"
	s.Keybindings = map[string][]string{"file.save": {" Ctrl+S ", ""}, "edit.undo": {}, " ": {"x"}}
	if notes := s.Validate(); len(notes) != 1 {
		t.Errorf("notes = %v", notes)
	}
	if s.Spell.Language != "en_GB" || s.Autosave.Mode != AutosaveAfterDelay || s.Grammar.Provider != GrammarOpenAI {
		t.Errorf("normalisation failed: %+v %+v %+v", s.Spell, s.Autosave, s.Grammar)
	}
	if s.Grammar.BaseURL != "https://example.test/v1" || s.DateFormat != "Jan 2, 2006" || s.Notes.Folder != "inbox/daily" {
		t.Errorf("base_url %q date %q folder %q", s.Grammar.BaseURL, s.DateFormat, s.Notes.Folder)
	}
	wantKeys := map[string][]string{"file.save": {"ctrl+s"}, "edit.undo": {}}
	if !reflect.DeepEqual(s.Keybindings, wantKeys) {
		t.Errorf("keybindings = %#v", s.Keybindings)
	}
}

func TestMigrateRunsStepsInOrderAndStampsVersion(t *testing.T) {
	steps := map[int]Migration{
		1: func(raw map[string]any) string {
			raw["colour"] = raw["color"]
			delete(raw, "color")
			return "renamed color"
		},
		2: func(raw map[string]any) string { raw["colour"] = raw["colour"].(string) + "!"; return "" },
	}
	raw := map[string]any{"color": "red"}
	notes := migrate(raw, 3, steps)
	if raw["colour"] != "red!" || raw["version"] != int64(3) || len(notes) != 1 || notes[0] != "renamed color" {
		t.Errorf("raw = %v, notes = %v", raw, notes)
	}

	raw = map[string]any{"version": int64(2), "colour": "blue"}
	migrate(raw, 3, steps)
	if raw["colour"] != "blue!" {
		t.Errorf("step 1 must not rerun on a v2 file: %v", raw)
	}

	raw = map[string]any{"version": int64(9), "color": "x"}
	notes = migrate(raw, 3, steps)
	if raw["version"] != int64(9) || raw["color"] != "x" || len(notes) != 1 || !strings.Contains(notes[0], "newer") {
		t.Errorf("raw = %v, notes = %v", raw, notes)
	}
}

func TestSessionRecentAndVaults(t *testing.T) {
	var s Session
	for i := range MaxRecent + 5 {
		s.AddRecentFile(string(rune('a' + i)))
	}
	s.AddRecentFile("c")
	if len(s.RecentFiles) != MaxRecent || s.RecentFiles[0] != "c" || s.RecentFiles[1] != string(rune('a'+MaxRecent+4)) {
		t.Errorf("recent = %v", s.RecentFiles)
	}
	seen := map[string]bool{}
	for _, f := range s.RecentFiles {
		if seen[f] {
			t.Errorf("duplicate %q in %v", f, s.RecentFiles)
		}
		seen[f] = true
	}

	s.SetVault(VaultSession{Root: "/v1", ActiveTab: 7, Tabs: []TabState{{Path: "a.md"}, {Path: "b.md"}}})
	s.SetVault(VaultSession{Root: "/v2"})
	s.SetVault(VaultSession{Root: "/v1", ActiveTab: 1, Tabs: []TabState{{Path: "z.md"}}})
	v, ok := s.Vault("/v1")
	if !ok || len(s.Vaults) != 2 || v.ActiveTab != 0 || v.Tabs[0].Path != "z.md" {
		t.Errorf("vaults = %+v", s.Vaults)
	}
	if v2, _ := s.Vault("/v2"); v2.ActiveTab != 0 {
		t.Errorf("empty vault active tab = %d", v2.ActiveTab)
	}
}

func TestLetterStyleDateFormatsAreKeptAsTyped(t *testing.T) {
	for _, format := range []string{"YYYY-MM-DD", "DD/MM/YYYY", "DD MMM YYYY", "dddd D MMMM YYYY", "YYYY-MM-DD HH:mm", "Monday, 2 January 2006", "02.01.2006"} {
		s := Default()
		s.DateFormat = format
		if notes := s.Validate(); len(notes) != 0 || s.DateFormat != format {
			t.Errorf("%q: notes %q, format kept as %q", format, notes, s.DateFormat)
		}
	}
	s := Default()
	s.DateFormat = "nonsense"
	notes := strings.Join(s.Validate(), "\n")
	if !strings.Contains(notes, `date_format = "nonsense" is not a date format (try YYYY-MM-DD or DD/MM/YYYY)`) || s.DateFormat != DefaultDateFormat {
		t.Errorf("nonsense: notes %q, format %q", notes, s.DateFormat)
	}
	if strings.Contains(notes, "Go") || DefaultDateFormat != "YYYY-MM-DD" {
		t.Errorf("the default or the note talks in Go layouts: %q %q", DefaultDateFormat, notes)
	}
}

func TestMigrationTurnsOnAutosaveOnlyWhereTheOldDefaultWasLeftAlone(t *testing.T) {
	cases := []struct {
		autosave map[string]any
		mode     any
	}{
		{map[string]any{"mode": "off", "delay_ms": int64(1500)}, AutosaveAfterDelay},
		{map[string]any{"mode": "off", "delay_ms": int64(800)}, "off"},
		{map[string]any{"mode": "off"}, "off"},
		{map[string]any{"mode": "on-focus-change", "delay_ms": int64(1500)}, "on-focus-change"},
	}
	for _, c := range cases {
		raw := map[string]any{"autosave": c.autosave}
		if notes := Migrate(raw); len(notes) != 0 {
			t.Errorf("migration talks: %v", notes)
		}
		if got := c.autosave["mode"]; got != c.mode {
			t.Errorf("%v: mode = %v, want %v", c.autosave, got, c.mode)
		}
	}
	raw := map[string]any{"version": int64(2), "autosave": map[string]any{"mode": "off", "delay_ms": int64(1500)}}
	Migrate(raw)
	if raw["autosave"].(map[string]any)["mode"] != "off" {
		t.Error("a schema 2 file keeps an explicit off")
	}
}

func TestOlderConfigsWithoutAThemeKeepTheOldDefault(t *testing.T) {
	for _, c := range []struct {
		raw  map[string]any
		want any
	}{
		{map[string]any{"version": int64(2), "editor": map[string]any{"tab_width": int64(2)}}, "rainbow-dark"},
		{map[string]any{"ui": map[string]any{"reduced_motion": true}}, "rainbow-dark"},
		{map[string]any{"version": int64(2), "theme": "paper"}, "paper"},
		{map[string]any{"version": int64(3), "editor": map[string]any{}}, nil},
		{map[string]any{}, nil},
	} {
		Migrate(c.raw)
		if c.raw["theme"] != c.want {
			t.Errorf("theme = %v, want %v", c.raw["theme"], c.want)
		}
	}
	if Default().Theme != "gothic-girlz-dark" {
		t.Errorf("new users start on %q", Default().Theme)
	}
}

func TestUIDensityValidationAndNormalization(t *testing.T) {
	if Default().UI.Density != DensityCozy {
		t.Fatalf("Default().UI.Density = %q, want %q", Default().UI.Density, DensityCozy)
	}

	s := Default()
	s.UI.Density = ""
	if notes := s.Validate(); len(notes) != 0 || s.UI.Density != DensityCozy {
		t.Errorf("empty density: got %q, notes %v", s.UI.Density, notes)
	}

	for in, want := range map[string]string{
		"bigus-monitor": DensityBigusMonitor,
		"Bigus Monitor": DensityBigusMonitor,
		"bigus_monitor": DensityBigusMonitor,
		"cozy":          DensityCozy,
		"COZY":          DensityCozy,
		"compact":       DensityCompact,
		"so-smol":       DensitySoSmol,
		"So Smol":       DensitySoSmol,
		"so_smol":       DensitySoSmol,
	} {
		s := Default()
		s.UI.Density = in
		if notes := s.Validate(); len(notes) != 0 || s.UI.Density != want {
			t.Errorf("Validate(%q): got %q, notes %v; want %q", in, s.UI.Density, notes, want)
		}
		if got := NormalizeDensity(in); got != want {
			t.Errorf("NormalizeDensity(%q) = %q, want %q", in, got, want)
		}
	}

	s = Default()
	s.UI.Density = "gigantic"
	notes := s.Validate()
	if s.UI.Density != DensityCozy || len(notes) != 1 || !strings.Contains(notes[0], "ui.density") {
		t.Errorf("unknown density: got %q, notes %v", s.UI.Density, notes)
	}
	if NormalizeDensity("gigantic") != DensityCozy {
		t.Errorf("NormalizeDensity(gigantic) = %q, want %q", NormalizeDensity("gigantic"), DensityCozy)
	}

	wantLabels := map[string]string{
		DensityBigusMonitor: "Bigus Monitor",
		DensityCozy:         "Cozy",
		DensityCompact:      "Compact",
		DensitySoSmol:       "So Smol",
		"":                  "Cozy",
	}
	for k, want := range wantLabels {
		if got := DensityLabel(k); got != want {
			t.Errorf("DensityLabel(%q) = %q, want %q", k, got, want)
		}
	}
}

func TestKeymapValidationAndNormalization(t *testing.T) {
	if Default().Keymap != KeymapMDOBasic {
		t.Fatalf("Default().Keymap = %q, want %q", Default().Keymap, KeymapMDOBasic)
	}

	s := Default()
	s.Keymap = ""
	if notes := s.Validate(); len(notes) != 0 || s.Keymap != KeymapMDOBasic {
		t.Errorf("empty keymap: got %q, notes %v", s.Keymap, notes)
	}

	for in, want := range map[string]string{
		"mdo-basic":   KeymapMDOBasic,
		"MDO Basic":   KeymapMDOBasic,
		"mdo_basic":   KeymapMDOBasic,
		"the-pro":     KeymapThePro,
		"The Pro":     KeymapThePro,
		"THE_PRO":     KeymapThePro,
		"pretty-cool": KeymapPrettyCool,
		"Pretty Cool": KeymapPrettyCool,
		"the-wizard":  KeymapTheWizard,
		"The Wizard":  KeymapTheWizard,
		"the_wizard":  KeymapTheWizard,
	} {
		s := Default()
		s.Keymap = in
		if notes := s.Validate(); len(notes) != 0 || s.Keymap != want {
			t.Errorf("Validate(%q): got %q, notes %v; want %q", in, s.Keymap, notes, want)
		}
		if got := NormalizeKeymap(in); got != want {
			t.Errorf("NormalizeKeymap(%q) = %q, want %q", in, got, want)
		}
	}

	s = Default()
	s.Keymap = "nano-chaos"
	notes := s.Validate()
	if s.Keymap != KeymapMDOBasic || len(notes) != 1 || !strings.Contains(notes[0], "keymap") {
		t.Errorf("unknown keymap: got %q, notes %v", s.Keymap, notes)
	}
	if NormalizeKeymap("nano-chaos") != KeymapMDOBasic {
		t.Errorf("NormalizeKeymap(nano-chaos) = %q, want %q", NormalizeKeymap("nano-chaos"), KeymapMDOBasic)
	}

	wantLabels := map[string]string{
		KeymapMDOBasic:   "MDO Basic",
		KeymapThePro:     "The Pro",
		KeymapPrettyCool: "Pretty Cool",
		KeymapTheWizard:  "The Wizard",
		"":               "MDO Basic",
	}
	for k, want := range wantLabels {
		if got := KeymapLabel(k); got != want {
			t.Errorf("KeymapLabel(%q) = %q, want %q", k, got, want)
		}
		if KeymapDescription(k) == "" {
			t.Errorf("KeymapDescription(%q) is empty", k)
		}
	}
}

func TestVoiceSettingsValidationAndNormalization(t *testing.T) {
	d := Default()
	if d.Voice.TTSBackend != TTSBackendAuto || d.Voice.STTBaseURL != DefaultSTTBaseURL || d.Voice.STTModel != DefaultSTTModel {
		t.Fatalf("unexpected voice defaults: %+v", d.Voice)
	}

	s := Default()
	s.Voice.TTSBackend = ""
	s.Voice.STTBaseURL = ""
	s.Voice.STTModel = ""
	s.Voice.SummaryBaseURL = ""
	if notes := s.Validate(); len(notes) != 0 {
		t.Errorf("empty voice fields produced notes: %v", notes)
	}
	if s.Voice.TTSBackend != TTSBackendAuto || s.Voice.STTBaseURL != DefaultSTTBaseURL || s.Voice.STTModel != DefaultSTTModel {
		t.Errorf("empty voice fields did not default: %+v", s.Voice)
	}

	for in, want := range map[string]string{
		"auto":    TTSBackendAuto,
		"PIPER":   TTSBackendPiper,
		"espeak":  TTSBackendEspeak,
		"spd_say": TTSBackendSpdSay,
		"SPD SAY": TTSBackendSpdSay,
		"say":     TTSBackendSay,
		"unknown": TTSBackendAuto,
	} {
		if got := NormalizeTTSBackend(in); got != want {
			t.Errorf("NormalizeTTSBackend(%q) = %q, want %q", in, got, want)
		}
	}

	s = Default()
	s.Voice.TTSBackend = "megaphone"
	s.Voice.STTBaseURL = "not-a-url"
	s.Voice.SummaryBaseURL = "ftp://bad"
	notes := strings.Join(s.Validate(), "\n")
	for _, key := range []string{"voice.tts_backend", "voice.stt_base_url", "voice.summary_base_url"} {
		if !strings.Contains(notes, key) {
			t.Errorf("missing validation note for %s:\n%s", key, notes)
		}
	}
	if s.Voice.TTSBackend != TTSBackendAuto || s.Voice.STTBaseURL != DefaultSTTBaseURL || s.Voice.SummaryBaseURL != "" {
		t.Errorf("invalid voice fields not repaired: %+v", s.Voice)
	}
}
