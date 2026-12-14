package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/BurntSushi/toml"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	return New(ResolvePaths(t.TempDir(), nil, ""))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestResolvePaths(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	root := t.TempDir()
	explicit := filepath.Join(root, "explicit")
	xdgC := filepath.Join(root, "xdg", "c")
	xdgS := filepath.Join(root, "xdg", "s")
	home := filepath.Join(root, "home", "u")

	p := ResolvePaths(explicit, env(map[string]string{"XDG_CONFIG_HOME": xdgC}), home)
	if p.ConfigFile() != filepath.Join(explicit, "config.toml") || p.SessionFile() != filepath.Join(explicit, "session.toml") ||
		p.ThemesDir() != filepath.Join(explicit, "themes") || p.DictionaryFile() != filepath.Join(explicit, "dictionary.txt") {
		t.Errorf("explicit dir: %+v", p)
	}
	p = ResolvePaths("", env(map[string]string{"XDG_CONFIG_HOME": xdgC, "XDG_STATE_HOME": xdgS}), home)
	if p.ConfigFile() != filepath.Join(xdgC, "mdoffice", "config.toml") || p.SessionFile() != filepath.Join(xdgS, "mdoffice", "session.toml") {
		t.Errorf("xdg: %+v", p)
	}

	p = ResolvePaths("", env(map[string]string{"XDG_CONFIG_HOME": "relative/dir"}), home)
	if p.ConfigDir != filepath.Join(home, ".config", "mdoffice") || p.StateDir != filepath.Join(home, ".local", "state", "mdoffice") {
		t.Errorf("fallback: %+v", p)
	}
}

func TestDefaultPathsHonoursEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvConfigDir, dir)
	t.Setenv("XDG_CONFIG_HOME", "/should/not/be/used")
	if p := Open().Paths(); p.ConfigDir != dir || p.StateDir != dir {
		t.Errorf("paths = %+v, want everything under %s", p, dir)
	}
}

func TestLoadMissingFileGivesDefaultsAndWritesNothing(t *testing.T) {
	s := newStore(t)
	got, warns := s.LoadSettings()
	if !reflect.DeepEqual(got, settings.Default()) || len(warns) != 0 {
		t.Errorf("got %+v, warnings %v", got, warns)
	}
	if _, err := os.Stat(s.Paths().ConfigFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("loading created the config file (stat err = %v)", err)
	}
}

func TestDefaultConfigIsCommentedAndLoadsAsDefaults(t *testing.T) {
	s := newStore(t)
	created, err := s.EnsureDefaultConfig()
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	text := read(t, s.Paths().ConfigFile())
	for _, want := range []string{"# Color theme", "# Color theme. The default is gothic-girlz-dark", `theme = "gothic-girlz-dark"`, "[editor]", "tab_width = 4", `provider = "rules"`, "# [keybindings]", "http://localhost:11434/v1"} {
		if !strings.Contains(text, want) {
			t.Errorf("default config is missing %q:\n%s", want, text)
		}
	}
	got, warns := s.LoadSettings()
	if !reflect.DeepEqual(got, settings.Default()) || len(warns) != 0 {
		t.Errorf("default file does not load as defaults: warnings %v\n%+v", warns, got)
	}

	write(t, s.Paths().ConfigFile(), "theme = \"paper\"\n")
	if created, err := s.EnsureDefaultConfig(); created || err != nil {
		t.Errorf("second call: created=%v err=%v", created, err)
	}
	if read(t, s.Paths().ConfigFile()) != "theme = \"paper\"\n" {
		t.Error("EnsureDefaultConfig overwrote an existing file")
	}
}

func custom() settings.Settings {
	c := settings.Default()
	c.Theme = "trans-light"
	c.DateFormat = "Jan 2, 2006"
	c.Editor.TabWidth = 2
	c.Editor.SoftTabs = false
	c.Editor.WrapColumn = 88
	c.Editor.ShowWhitespace = true
	c.Autosave = settings.Autosave{Mode: settings.AutosaveAfterDelay, DelayMS: 900}
	c.Sidebar = settings.Sidebar{Visible: false, Width: 40}
	c.Spell = settings.Spell{Enabled: false, Language: "en_GB"}
	c.Grammar = settings.Grammar{Enabled: true, Provider: settings.GrammarOpenAI, BaseURL: "http://10.0.0.5:1234/v1",
		Model: "qwen2.5:7b", APIKey: `sk-"quoted"\back`, TimeoutSeconds: 12, CheckOnSave: true}
	c.Vault = settings.Vault{Root: "/home/u/notes", Ignore: []string{"archive/**"}, ShowHidden: settings.HiddenShow}
	c.Notes = settings.Notes{Folder: "inbox", Template: "templates/note.md"}
	c.Keybindings = map[string][]string{"file.save": {"ctrl+s", "f2"}, "edit.redo": {}}
	c.Plugins = map[string]settings.Plugin{
		"wordcount": {Enabled: true, Options: map[string]any{
			"goal": int64(500), "ratio": 0.5, "label": "words ✍️",
			"days":   []any{"mon", "tue"},
			"nested": map[string]any{"deep": map[string]any{"flag": true}},
		}},
		"slides": {Enabled: false},
	}
	return c
}

func TestSettingsRoundTrip(t *testing.T) {
	s := newStore(t)
	want := custom()
	if err := s.SaveSettings(want); err != nil {
		t.Fatal(err)
	}
	got, warns := s.LoadSettings()
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip changed settings:\n got %+v\nwant %+v\nfile:\n%s", got, want, read(t, s.Paths().ConfigFile()))
	}
	info, err := os.Stat(s.Paths().ConfigFile())
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("config holds an API key and must be 0600, got %v (%v)", info.Mode().Perm(), err)
	}
	if left, _ := filepath.Glob(filepath.Join(s.Paths().ConfigDir, ".*tmp")); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}

	if text := read(t, s.Paths().ConfigFile()); !strings.Contains(text, "# Color theme") {
		t.Errorf("saved config lost its documentation:\n%s", text)
	}
}

func TestPartialFileKeepsDefaultsForTheRest(t *testing.T) {
	s := newStore(t)
	write(t, s.Paths().ConfigFile(), `
theme = "bisexual-dark"

[editor]
tab_width = 8

[grammar]
model = "mistral"

[keybindings]
"file.save" = "ctrl+w"
`)
	got, warns := s.LoadSettings()
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
	want := settings.Default()
	want.Theme = "bisexual-dark"
	want.Editor.TabWidth = 8
	want.Grammar.Model = "mistral"
	want.Keybindings["file.save"] = []string{"ctrl+w"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf(" got %+v\nwant %+v", got, want)
	}
}

func TestMalformedFileIsReportedAndNeverOverwritten(t *testing.T) {
	s := newStore(t)
	broken := "theme = \"trans-dark\"\n\n[editor]\ntab_width = = 2\n"
	write(t, s.Paths().ConfigFile(), broken)

	got, warns := s.LoadSettings()
	if !reflect.DeepEqual(got, settings.Default()) {
		t.Errorf("malformed file should give pure defaults, got %+v", got)
	}
	if len(warns) != 1 || warns[0].Line != 4 || warns[0].File != s.Paths().ConfigFile() {
		t.Fatalf("warnings = %+v, want one on line 4", warns)
	}
	if !strings.Contains(warns[0].String(), "config.toml:4:") {
		t.Errorf("warning text %q lacks file:line", warns[0])
	}

	err := s.SaveSettings(custom())
	var bf *BrokenFileError
	if !errors.As(err, &bf) || bf.Line != 4 {
		t.Errorf("SaveSettings over a broken file: err = %v", err)
	}
	if read(t, s.Paths().ConfigFile()) != broken {
		t.Error("the user's broken file was modified")
	}
	if created, _ := s.EnsureDefaultConfig(); created {
		t.Error("EnsureDefaultConfig replaced a broken file")
	}
}

func TestWrongTypesAndRangesFallBackPerKey(t *testing.T) {
	s := newStore(t)
	original := `
theme = 7
[editor]
tab_width = "wide"
scroll_speed = 5
wrap_column = 3
soft_wrap = false
[spell]
language = "tlh"
[vault]
ignore = "not-a-list-but-fine"
[keybindings]
"file.save" = 3
"file.open" = ["ctrl+o"]
[plugins]
broken = "yes"
[plugins.ok]
enabled = "sure"
size = 3
`
	write(t, s.Paths().ConfigFile(), original)
	got, warns := s.LoadSettings()
	d := settings.Default()
	if got.Theme != d.Theme || got.Editor.TabWidth != d.Editor.TabWidth {
		t.Errorf("wrongly typed keys must fall back: theme %q tab %d", got.Theme, got.Editor.TabWidth)
	}

	if got.Editor.ScrollSpeed != 5 || got.Editor.SoftWrap || got.Editor.WrapColumn != 20 || got.Spell.Language != settings.LanguageAuto {
		t.Errorf("editor = %+v spell = %+v", got.Editor, got.Spell)
	}
	if !reflect.DeepEqual(got.Vault.Ignore, []string{"not-a-list-but-fine"}) ||
		!reflect.DeepEqual(got.Keybindings, map[string][]string{"file.open": {"ctrl+o"}}) {
		t.Errorf("ignore = %v keybindings = %v", got.Vault.Ignore, got.Keybindings)
	}
	if p := got.Plugins["ok"]; !p.Enabled || p.Options["size"] != int64(3) || len(got.Plugins) != 1 {
		t.Errorf("plugins = %+v", got.Plugins)
	}
	all := ""
	for _, w := range warns {
		all += w.String() + "\n"
	}
	for _, key := range []string{"theme", "editor.tab_width", "editor.wrap_column", "spell.language", `"file.save"`, "plugins.broken", "plugins.ok.enabled"} {
		if !strings.Contains(all, key) {
			t.Errorf("no warning mentions %s:\n%s", key, all)
		}
	}
	if read(t, s.Paths().ConfigFile()) != original {
		t.Error("loading modified the file")
	}
}

func TestSavePreservesWhatItDoesNotUnderstand(t *testing.T) {
	s := newStore(t)
	write(t, s.Paths().ConfigFile(), `
version = 1
theme = "paper"
future_flag = true

[editor]
tab_width = 3
minimap = "always"

[editor.future_table]
x = 1

[experimental.sync]
endpoint = "https://sync.example"
"odd key" = [1, 2, 3]

[[experimental.devices]]
name = "laptop"
[[experimental.devices]]
name = "phone"

[keybindings]
"file.save" = ["ctrl+s"]
"file.close" = ["ctrl+w"]

[plugins.not_installed]
enabled = false
mode = "zen"
[plugins.not_installed.layout]
columns = [20, 60, 20]
`)
	cfg, warns := s.LoadSettings()
	if len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	cfg.Theme = "trans-dark"
	delete(cfg.Keybindings, "file.close")
	if err := s.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}

	var tree map[string]any
	text := read(t, s.Paths().ConfigFile())
	if _, err := toml.Decode(text, &tree); err != nil {
		t.Fatalf("saved file is not valid TOML: %v\n%s", err, text)
	}
	dig := func(path ...string) any {
		var cur any = tree
		for _, p := range path {
			m, ok := cur.(map[string]any)
			if !ok {
				return nil
			}
			cur = m[p]
		}
		return cur
	}
	checks := []struct {
		path []string
		want any
	}{
		{[]string{"theme"}, "trans-dark"},
		{[]string{"future_flag"}, true},
		{[]string{"editor", "tab_width"}, int64(3)},
		{[]string{"editor", "minimap"}, "always"},
		{[]string{"editor", "future_table", "x"}, int64(1)},
		{[]string{"experimental", "sync", "endpoint"}, "https://sync.example"},
		{[]string{"experimental", "sync", "odd key"}, []any{int64(1), int64(2), int64(3)}},
		{[]string{"experimental", "devices"}, []map[string]any{{"name": "laptop"}, {"name": "phone"}}},
		{[]string{"plugins", "not_installed", "enabled"}, false},
		{[]string{"plugins", "not_installed", "mode"}, "zen"},
		{[]string{"plugins", "not_installed", "layout", "columns"}, []any{int64(20), int64(60), int64(20)}},
		{[]string{"keybindings", "file.save"}, []any{"ctrl+s"}},

		{[]string{"keybindings", "file.close"}, nil},
	}
	for _, c := range checks {
		if got := dig(c.path...); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s = %#v, want %#v", strings.Join(c.path, "."), got, c.want)
		}
	}
	if !strings.Contains(text, "# Color theme") {
		t.Errorf("documentation comments were dropped:\n%s", text)
	}

	again, warns := s.LoadSettings()
	if len(warns) != 0 || !reflect.DeepEqual(again, cfg) {
		t.Errorf("reload differs (warnings %v):\n got %+v\nwant %+v", warns, again, cfg)
	}
}

func TestLoadThemesReportsPerFileErrors(t *testing.T) {
	s := newStore(t)
	dir := s.Paths().ThemesDir()
	write(t, filepath.Join(dir, "a-good.toml"), `
id = "Sunset Flag"
base = "midnight"
dark = true
stripes = ["#ff5e3a", "#ffb400", "#3ad1c8"]

[roles.md.h1]
fg = "#ffffff"
bold = false

[roles.md.task]
fg = "#00ff00"

[roles.md.task.checked]
strike = true
underline = true

[roles."status.mode"]
bg = "#112233"
sparkle = 1
`)
	write(t, filepath.Join(dir, "b-broken.toml"), "id = \"x\"\nstripes = [\"#fff\"\nname = 3\n")
	write(t, filepath.Join(dir, "c-noid.toml"), "base = \"sunset-flag\"\n[roles.text]\nfg = \"#abcdef\"\n")
	write(t, filepath.Join(dir, "d-typo.toml"), "[roles.\"md.heading-markr\"]\nfg = \"#fff\"\n")
	write(t, filepath.Join(dir, "notes.txt"), "not a theme")

	defs, warns := s.LoadThemes()
	if len(defs) != 3 {
		t.Fatalf("got %d definitions, want 3 (broken file skipped): %+v", len(defs), defs)
	}
	good := defs[0]
	yes, no := true, false
	wantRoles := map[string]theme.RoleOverride{
		"md.h1":           {FG: "#ffffff", Bold: &no},
		"md.task":         {FG: "#00ff00"},
		"md.task.checked": {Strike: &yes, Underline: "single"},
		"status.mode":     {BG: "#112233"},
	}
	if good.ID != "Sunset Flag" || good.Base != "midnight" || good.Dark == nil || !*good.Dark ||
		len(good.Stripes) != 3 || !reflect.DeepEqual(good.Roles, wantRoles) {
		t.Errorf("good definition decoded as %+v", good)
	}
	if defs[1].ID != "c-noid" {
		t.Errorf("file name should be the default id, got %q", defs[1].ID)
	}
	var sawBroken, sawAttr bool
	for _, w := range warns {
		if strings.HasSuffix(w.File, "b-broken.toml") && w.Line > 0 {
			sawBroken = true
		}
		if strings.HasSuffix(w.File, "a-good.toml") && strings.Contains(w.Message, "sparkle") {
			sawAttr = true
		}
	}
	if !sawBroken || !sawAttr || len(warns) != 2 {
		t.Errorf("warnings = %v", warns)
	}

	reg := theme.NewRegistry()
	warns = s.LoadThemesInto(reg)
	sunset, ok := reg.Get("sunset-flag")
	if !ok || sunset.Style(theme.MDHeading1).FG.Hex() != "#ffffff" || sunset.Style(theme.StatusMode).BG.Hex() != "#112233" {
		t.Errorf("sunset theme not registered correctly: %v", ok)
	}
	if child, ok := reg.Get("c-noid"); !ok || child.Style(theme.Text).FG.Hex() != "#abcdef" || child.Stripes()[0].Hex() != "#ff5e3a" {
		t.Error("theme based on another user theme did not inherit from it")
	}
	if _, ok := reg.Get("d-typo"); ok {
		t.Error("theme with an unknown role must not be registered")
	}
	var sawTypo bool
	for _, w := range warns {
		if strings.HasSuffix(w.File, "d-typo.toml") && strings.Contains(w.Message, `did you mean "md.heading-marker"`) {
			sawTypo = true
		}
	}
	if !sawTypo {
		t.Errorf("no warning for the unknown role: %v", warns)
	}
}

func TestThemeBaseOrderDoesNotDependOnFileNames(t *testing.T) {
	s := newStore(t)
	dir := s.Paths().ThemesDir()
	write(t, filepath.Join(dir, "a-child.toml"), "base = \"z-parent\"\n")
	write(t, filepath.Join(dir, "z-parent.toml"), "base = \"paper\"\n[roles.text]\nfg = \"#123456\"\n")
	reg := theme.NewRegistry()
	if warns := s.LoadThemesInto(reg); len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	if child, ok := reg.Get("a-child"); !ok || child.Style(theme.Text).FG.Hex() != "#123456" {
		t.Error("child loaded before its parent was not resolved")
	}
}

func TestSaveThemeRoundTrip(t *testing.T) {
	s := newStore(t)
	yes := true
	def := theme.Definition{
		ID: "My Theme", Name: "Mine", Base: "trans-dark", Dark: &yes,
		Stripes: []string{"#ff0000", "#00ff00"}, Tint: "#0000ff",
		Roles: map[string]theme.RoleOverride{
			"md.h1":         {FG: "#ffffff", Italic: &yes, Underline: "curly"},
			"diag.spelling": {UnderlineColor: "#ff00ff"},
		},
	}
	if err := s.SaveTheme(def); err != nil {
		t.Fatal(err)
	}
	defs, warns := s.LoadThemes()
	def.ID = "my-theme"
	if len(warns) != 0 || len(defs) != 1 || !reflect.DeepEqual(defs[0], def) {
		t.Errorf("warnings %v\n got %+v\nwant %+v", warns, defs, def)
	}
	if err := s.DeleteTheme("My Theme"); err != nil {
		t.Fatal(err)
	}
	if defs, _ := s.LoadThemes(); len(defs) != 0 {
		t.Errorf("theme not deleted: %+v", defs)
	}
}

func TestSessionRoundTripAndBrokenState(t *testing.T) {
	s := newStore(t)
	if got, warns := s.LoadSession(); len(warns) != 0 || len(got.RecentFiles) != 0 {
		t.Errorf("missing session: %+v %v", got, warns)
	}
	want := settings.Session{
		Version:      1,
		LastTheme:    "lesbian-dark",
		RecentFiles:  []string{"/v/a.md", "/v/dir with space/b.md"},
		RecentVaults: []string{"/v"},
		Vaults: []settings.VaultSession{
			{Root: "/v", ActiveTab: 1, Tabs: []settings.TabState{
				{Path: "a.md", Line: 10, Column: 4, ScrollTop: 2},
				{Path: "日本語/メモ.md", Line: 0, Column: 0},
			}},
			{Root: `C:\notes "quoted"`, Tabs: []settings.TabState{{Path: "x.md"}}},
		},
	}
	if err := s.SaveSession(want); err != nil {
		t.Fatal(err)
	}
	got, warns := s.LoadSession()
	if len(warns) != 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("warnings %v\n got %+v\nwant %+v", warns, got, want)
	}

	write(t, s.Paths().SessionFile(), "recent_files = [\n")
	got, warns = s.LoadSession()
	if len(warns) != 1 || len(got.RecentFiles) != 0 || len(got.Vaults) != 0 {
		t.Errorf("broken session: %+v %v", got, warns)
	}

	if err := s.SaveSession(want); err != nil {
		t.Errorf("saving over broken session: %v", err)
	}
}

func TestDictionaryKeepsHandEdits(t *testing.T) {
	s := newStore(t)
	if words, err := s.LoadDictionary(); err != nil || len(words) != 0 {
		t.Fatalf("missing dictionary: %v %v", words, err)
	}
	write(t, s.Paths().DictionaryFile(), "# my words\nKubernetes\n\n  mdo  \nKubernetes")
	for _, w := range []string{"wikilink", "mdo", "Zettelkasten"} {
		if err := s.AddDictionaryWord(w); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddDictionaryWord("two\nlines"); err == nil {
		t.Error("a word containing a newline would corrupt the file")
	}
	words, _ := s.LoadDictionary()
	if !reflect.DeepEqual(words, []string{"Kubernetes", "mdo", "wikilink", "Zettelkasten"}) {
		t.Errorf("words = %q", words)
	}
	if err := s.RemoveDictionaryWord("Kubernetes"); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveDictionaryWord("never-added"); err != nil {
		t.Fatal(err)
	}
	words, _ = s.LoadDictionary()
	if !reflect.DeepEqual(words, []string{"mdo", "wikilink", "Zettelkasten"}) {
		t.Errorf("after remove: %q", words)
	}
	if text := read(t, s.Paths().DictionaryFile()); !strings.HasPrefix(text, "# my words\n") {
		t.Errorf("the user's comment was lost:\n%s", text)
	}
}

func TestSessionUpdatesFromSeveralProcessesAllLand(t *testing.T) {
	dir := t.TempDir()
	const writers = 24
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			store := New(ResolvePaths(dir, nil, ""))
			root := "/vault/" + strconv.Itoa(i)
			err := store.UpdateSession(func(disk settings.Session) settings.Session {
				disk.Vaults = append(disk.Vaults, settings.VaultSession{Root: root})
				return disk
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	got, _ := New(ResolvePaths(dir, nil, "")).LoadSession()
	if len(got.Vaults) != writers {
		t.Fatalf("%d of %d sessions survived concurrent quits", len(got.Vaults), writers)
	}
}

func TestNewConfigsStartOnGothicGirlzAndOldOnesKeepTheirTheme(t *testing.T) {
	fresh := newStore(t)
	if created, err := fresh.EnsureDefaultConfig(); !created || err != nil {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if text := read(t, fresh.Paths().ConfigFile()); !strings.Contains(text, `theme = "gothic-girlz-dark"`) || !strings.Contains(text, "version = 3") {
		t.Errorf("new config:\n%s", text)
	}
	if got, _ := fresh.LoadSettings(); got.Theme != "gothic-girlz-dark" {
		t.Errorf("fresh theme = %q", got.Theme)
	}
	if got, _ := newStore(t).LoadSettings(); got.Theme != "gothic-girlz-dark" {
		t.Errorf("missing file theme = %q", got.Theme)
	}

	for _, c := range []struct{ file, want string }{
		{"version = 2\n\n[editor]\ntab_width = 2\n", "rainbow-dark"},
		{"[ui]\nreduced_motion = true\n", "rainbow-dark"},
		{"version = 2\ntheme = \"paper\"\n", "paper"},
		{"version = 2\ntheme = \"rainbow-dark\"\n", "rainbow-dark"},
		{"theme = \"lesbian-light\"\n", "lesbian-light"},
	} {
		s := newStore(t)
		write(t, s.Paths().ConfigFile(), c.file)
		got, _ := s.LoadSettings()
		if got.Theme != c.want {
			t.Errorf("%q: theme = %q, want %q", c.file, got.Theme, c.want)
		}
		got.Editor.ScrollSpeed = 7
		if err := s.SaveSettings(got); err != nil {
			t.Fatal(err)
		}
		if text := read(t, s.Paths().ConfigFile()); !strings.Contains(text, `theme = "`+c.want+`"`) {
			t.Errorf("%q: saved file lost the theme:\n%s", c.file, text)
		}
		if again, _ := s.LoadSettings(); again.Theme != c.want {
			t.Errorf("%q: reloaded theme = %q", c.file, again.Theme)
		}
	}
}
