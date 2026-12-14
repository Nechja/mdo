package config

import (
	"os"
	"path/filepath"
)

const (
	EnvConfigDir = "MDO_CONFIG_DIR"
	appDir       = "mdoffice"
)

type Paths struct {
	ConfigDir string

	StateDir string
}

func (p Paths) ConfigFile() string     { return filepath.Join(p.ConfigDir, "config.toml") }
func (p Paths) ThemesDir() string      { return filepath.Join(p.ConfigDir, "themes") }
func (p Paths) DictionaryFile() string { return filepath.Join(p.ConfigDir, "dictionary.txt") }
func (p Paths) SessionFile() string    { return filepath.Join(p.StateDir, "session.toml") }

func ResolvePaths(explicitDir string, getenv func(string) string, home string) Paths {
	if explicitDir != "" {
		return Paths{ConfigDir: explicitDir, StateDir: explicitDir}
	}
	pick := func(env, fallback string) string {
		if v := getenv(env); filepath.IsAbs(v) {
			return filepath.Join(v, appDir)
		}
		return filepath.Join(home, fallback, appDir)
	}
	return Paths{
		ConfigDir: pick("XDG_CONFIG_HOME", ".config"),
		StateDir:  pick("XDG_STATE_HOME", filepath.Join(".local", "state")),
	}
}

func DefaultPaths() Paths {
	home, err := os.UserHomeDir()
	if err != nil {

		home = os.TempDir()
	}
	return ResolvePaths(os.Getenv(EnvConfigDir), os.Getenv, home)
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(perm); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
