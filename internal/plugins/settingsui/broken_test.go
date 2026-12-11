package settingsui

import (
	"testing"

	"mdoffice/internal/adapters/memfs"
)

func TestBrokenSettingsNeverReplaceAnOlderBrokenCopy(t *testing.T) {
	fsys := memfs.FromMap(map[string]string{
		"cfg/config.toml":          "third = [\n",
		"cfg/config.toml.broken":   "first = [\n",
		"cfg/config.toml.broken.2": "second = [\n",
	})
	aside, err := setBrokenAside(fsys, "cfg/config.toml")
	if err != nil {
		t.Fatal(err)
	}
	if aside != "cfg/config.toml.broken.3" {
		t.Errorf("set aside as %s", aside)
	}
	for file, want := range map[string]string{
		"cfg/config.toml.broken":   "first = [\n",
		"cfg/config.toml.broken.2": "second = [\n",
		"cfg/config.toml.broken.3": "third = [\n",
	} {
		got, err := fsys.ReadFile(file)
		if err != nil || string(got) != want {
			t.Errorf("%s holds %q (%v), want %q", file, got, err, want)
		}
	}
	if _, err := fsys.Stat("cfg/config.toml"); err == nil {
		t.Error("the broken file is still in place")
	}
}
