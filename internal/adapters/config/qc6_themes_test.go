package config

import (
	"os"
	"path/filepath"
	"testing"

	"mdoffice/internal/core/theme"
)

func TestQC6SaveThemeFoldsADifferentlyNamedFileButSparesBrokenOnes(t *testing.T) {
	s := newStore(t)
	dir := s.paths.ThemesDir()
	write(t, filepath.Join(dir, "my ember.toml"), "id = \"Ember\"\nname = \"Old\"\n")
	write(t, filepath.Join(dir, "_Ember_.toml"), "id = \"ember\nname = ")
	write(t, filepath.Join(dir, "other.toml"), "id = \"other\"\n")
	if err := s.SaveTheme(theme.Definition{ID: "ember", Name: "New"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"ember.toml": true, "my ember.toml": false, "_Ember_.toml": true, "other.toml": true} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s exists=%v, want %v", name, err == nil, want)
		}
	}
	if err := s.DeleteTheme("ember"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ember.toml")); !os.IsNotExist(err) {
		t.Errorf("ember.toml survived the delete: %v", err)
	}
}
