package e2e

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const autosaveOff = "[autosave]\nmode = \"off\"\n"

type launch struct {
	args     []string
	env      []string
	cols     int
	rows     int
	config   string
	home     string
	dir      string
	keyboard rig.Keyboard
	motion   bool
	empty    bool
	crash    bool
	cmd      string
}

func copyTree(t testing.TB, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func sampleVault(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "vault"), dir)
	return dir
}

func writeFile(t testing.TB, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t testing.TB, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func start(t testing.TB, l launch) *rig.Term {
	t.Helper()
	if l.dir == "" {
		if l.empty {
			l.dir = t.TempDir()
		} else {
			l.dir = sampleVault(t)
		}
	}
	if l.home == "" {
		l.home = t.TempDir()
	}
	configDir := filepath.Join(l.home, ".config", "mdo")
	config := l.config
	if !l.motion {
		switch {
		case strings.Contains(config, "reduced_motion"):
		case strings.Contains(config, "[ui]\n"):
			config = strings.Replace(config, "[ui]\n", "[ui]\nreduced_motion = true\n", 1)
		default:
			config = "[ui]\nreduced_motion = true\n" + config
		}
	}
	if _, err := os.Stat(filepath.Join(configDir, "config.toml")); err != nil && config != "" {
		writeFile(t, filepath.Join(configDir, "config.toml"), config)
	}
	cmd := l.cmd
	if cmd == "" {
		cmd = "./cmd/mdo"
	}
	return rig.Start(t, rig.Options{
		Cmd: rig.Build(t, cmd), Args: l.args, Dir: l.dir, Home: l.home,
		Env:  append([]string{"MDO_CLIPBOARD=memory"}, l.env...),
		Cols: l.cols, Rows: l.rows, Keyboard: l.keyboard, AllowCrash: l.crash,
	})
}

func quit(t testing.TB, tm *rig.Term) {
	t.Helper()
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}
