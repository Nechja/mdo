package harness

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

type Launch struct {
	Args     []string
	Env      []string
	Cols     int
	Rows     int
	Config   string
	Home     string
	Dir      string
	Keyboard rig.Keyboard
	Motion   bool
	Empty    bool
	NoConfig bool
	Crash    bool
	Cmd      string
	Bin      string
}

func e2eDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(file))
}

func CopyTree(t testing.TB, from, to string) {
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

func SampleVault(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	CopyTree(t, filepath.Join(e2eDir(), "testdata", "vault"), dir)
	return dir
}

func WriteFile(t testing.TB, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ReadFile(t testing.TB, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func Start(t testing.TB, l Launch) *rig.Term {
	t.Helper()
	if l.Dir == "" {
		if l.Empty {
			l.Dir = t.TempDir()
		} else {
			l.Dir = SampleVault(t)
		}
	}
	if l.Home == "" {
		l.Home = t.TempDir()
	}
	configDir := filepath.Join(l.Home, ".config", "mdo")
	config := l.Config
	if !l.Motion {
		switch {
		case strings.Contains(config, "reduced_motion"):
		case strings.Contains(config, "[ui]\n"):
			config = strings.Replace(config, "[ui]\n", "[ui]\nreduced_motion = true\n", 1)
		default:
			config = "[ui]\nreduced_motion = true\n" + config
		}
	}
	if _, err := os.Stat(filepath.Join(configDir, "config.toml")); err != nil && config != "" && !l.NoConfig {
		WriteFile(t, filepath.Join(configDir, "config.toml"), config)
	}
	cmd := l.Cmd
	if cmd == "" {
		cmd = "./cmd/mdo"
	}
	bin := l.Bin
	if bin == "" {
		bin = rig.Build(t, cmd)
	}
	return rig.Start(t, rig.Options{
		Cmd: bin, Args: l.Args, Dir: l.Dir, Home: l.Home,
		Env:  append([]string{"MDO_CLIPBOARD=memory"}, l.Env...),
		Cols: l.Cols, Rows: l.Rows, Keyboard: l.Keyboard, AllowCrash: l.Crash,
	})
}

func Quit(t testing.TB, tm *rig.Term) {
	t.Helper()
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}
