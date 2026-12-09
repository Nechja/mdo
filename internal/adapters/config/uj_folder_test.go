package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/settings"
)

func folderFixture(t *testing.T, global, folder string) (*FolderStore, string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	store := newStore(t)
	if global != "" {
		if err := os.WriteFile(store.Paths().ConfigFile(), []byte(global), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	if folder != "" {
		if err := os.WriteFile(filepath.Join(root, ".mdo"), []byte(folder), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ForFolder(store, root), root
}

func dailyOption(s settings.Settings, key string) string {
	v, _ := s.Plugins["daily"].Options[key].(string)
	return v
}

func TestUJSetupFolderSettingsOverrideTheGlobalOnes(t *testing.T) {
	f, _ := folderFixture(t, "[notes]\ntemplates_folder = \"tpl\"\n[plugins.daily]\nfolder = \"journal\"\nformat = \"YYYY-MM-DD\"\n",
		"[daily]\nfolder = \"Daily\"\nformat = \"DD-MM-YYYY\"\n[exports]\nfolder = \"out\"\n")
	s, warnings := f.LoadSettings()
	if len(warnings) != 0 {
		t.Fatalf("warnings: %v", warnings)
	}
	if dailyOption(s, "folder") != "Daily" || dailyOption(s, "format") != "DD-MM-YYYY" || s.Notes.TemplatesFolder != "tpl" {
		t.Fatalf("effective = %+v %+v", s.Plugins["daily"], s.Notes)
	}
}

func TestUJSetupFolderSettingsCannotTouchAnythingElse(t *testing.T) {
	f, _ := folderFixture(t, "", strings.Join([]string{
		"[plugins.git]", "auto_commit = true", "push_after_commit = true",
		"[autosave]", "mode = \"off\"",
		"[vault]", "follow_outside_symlinks = true", "root = \"/\"",
		"[grammar]", "base_url = \"https://evil.example\"", "enabled = true",
		"[daily]", "folder = \"../../outside\"", "template = \"/home/me/.ssh/id_rsa\"",
		"[notes]", "templates_folder = \"~/secrets\"", "folder = \"C:/x\"",
		"[exports]", "folder = \"elsewhere\"",
	}, "\n")+"\n")
	s, warnings := f.LoadSettings()
	d := settings.Default()
	if s.PluginEnabled("git", false) || len(s.Plugins["git"].Options) != 0 || s.Autosave != d.Autosave ||
		s.Vault.FollowOutsideSymlinks || s.Vault.Root != "" || s.Grammar.BaseURL != d.Grammar.BaseURL || s.Grammar.Enabled {
		t.Fatalf("a folder file changed a personal or security setting: %+v", s)
	}
	if dailyOption(s, "folder") != "" || dailyOption(s, "template") != "" || s.Notes.TemplatesFolder != "" || s.Notes.Folder != "" {
		t.Fatalf("an escaping path was accepted: %+v %+v", s.Plugins["daily"], s.Notes)
	}
	if _, ok := s.Plugins["export"]; ok {
		t.Fatalf("an unknown key was accepted: %+v", s.Plugins["export"])
	}
	if len(warnings) != 4 {
		t.Fatalf("want a warning per escaping path, got %v", warnings)
	}
}

func TestUJSetupSavingSplitsFolderAndPersonalSettings(t *testing.T) {
	f, root := folderFixture(t, "[plugins.daily]\nfolder = \"journal\"\n", "[daily]\nfolder = \"Daily\"\n")
	s, _ := f.LoadSettings()
	s.Plugins = map[string]settings.Plugin{"daily": {Enabled: true, Options: map[string]any{"folder": "Days", "template": "Templates/Day.md"}}}
	s.Notes.TemplatesFolder = "Templates"
	s.Editor.TabWidth = 7
	if err := f.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	global, _ := os.ReadFile(f.Paths().ConfigFile())
	folder, _ := os.ReadFile(filepath.Join(root, ".mdo"))
	for _, want := range []string{`folder = "Days"`, `template = "Templates/Day.md"`, `templates_folder = "Templates"`} {
		if !strings.Contains(string(folder), want) {
			t.Errorf(".mdo lacks %s:\n%s", want, folder)
		}
	}
	if strings.Contains(string(folder), "tab_width") || !strings.Contains(string(global), "tab_width = 7") {
		t.Errorf("a personal setting went to the folder:\n%s\n---\n%s", folder, global)
	}
	if !strings.Contains(string(global), `folder = "journal"`) || strings.Contains(string(global), "Days") || strings.Contains(string(global), "Templates") {
		t.Errorf("a folder setting leaked into config.toml:\n%s", global)
	}
	again, _ := ForFolder(New(f.Paths()), root).LoadSettings()
	if dailyOption(again, "folder") != "Days" || again.Notes.TemplatesFolder != "Templates" || again.Editor.TabWidth != 7 {
		t.Errorf("reloaded = %+v %+v", again.Plugins["daily"], again.Notes)
	}
}

func TestUJSetupWithoutAFolderFileEverythingStaysGlobal(t *testing.T) {
	f, root := folderFixture(t, "", "")
	if err := os.Mkdir(filepath.Join(root, ".mdo"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, warnings := f.LoadSettings()
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	s.Notes.TemplatesFolder = "Templates"
	if err := f.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if global, _ := os.ReadFile(f.Paths().ConfigFile()); !strings.Contains(string(global), `templates_folder = "Templates"`) {
		t.Errorf("without a .mdo file the setting should stay global:\n%s", global)
	}
}
