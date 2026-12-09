package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/ports"
)

type FolderStore struct {
	*Store
	root string

	mu     sync.Mutex
	global settings.Settings
}

var _ ports.ConfigStore = (*FolderStore)(nil)

func ForFolder(s *Store, root string) *FolderStore {
	return &FolderStore{Store: s, root: root}
}

func (f *FolderStore) file() string { return filepath.Join(f.root, settings.FolderFile) }

func (f *FolderStore) Adopt(global settings.Settings) (settings.Settings, []ports.ConfigWarning) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.global = global
	folder, warnings := f.read()
	return folder.Apply(global), warnings
}

func (f *FolderStore) LoadSettings() (settings.Settings, []ports.ConfigWarning) {
	global, warnings := f.Store.LoadSettings()
	effective, more := f.Adopt(global)
	return effective, append(warnings, more...)
}

func (f *FolderStore) read() (settings.Folder, []ports.ConfigWarning) {
	path := f.file()
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return settings.Folder{}, nil
	}
	tree, _, err := readTree(path)
	if err != nil {
		return settings.Folder{}, []ports.ConfigWarning{parseWarning(path, err)}
	}
	folder, notes := settings.ParseFolder(tree)
	var warnings []ports.ConfigWarning
	for _, n := range notes {
		warnings = append(warnings, ports.ConfigWarning{File: path, Message: n})
	}
	for _, key := range settings.FolderKeys() {
		if v, ok := folder[key]; ok && settings.IsFolderPathKey(key) && v != "" && !f.staysInside(v) {
			delete(folder, key)
			warnings = append(warnings, ports.ConfigWarning{File: path, Message: fmt.Sprintf("%s = %q is a link to a folder outside this one; ignoring it", key, v)})
		}
	}
	return folder, warnings
}

func (f *FolderStore) staysInside(rel string) bool {
	root, err := filepath.EvalSymlinks(f.root)
	if err != nil {
		return false
	}
	at := filepath.Join(f.root, filepath.FromSlash(rel))
	for rest := ""; ; {
		if real, err := filepath.EvalSymlinks(at); err == nil {
			real = filepath.Join(real, rest)
			return real == root || strings.HasPrefix(real, root+string(filepath.Separator))
		}
		if at == filepath.Clean(f.root) || filepath.Dir(at) == at {
			return true
		}
		rest = filepath.Join(filepath.Base(at), rest)
		at = filepath.Dir(at)
	}
}

func (f *FolderStore) kept() bool {
	info, err := os.Stat(f.file())
	return err == nil && !info.IsDir()
}

func (f *FolderStore) SaveSettings(cfg settings.Settings) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.kept() {
		f.global = cfg
		return f.Store.SaveSettings(cfg)
	}
	existing, _ := f.read()
	wanted := settings.FolderOf(cfg)
	globalFolder := settings.FolderOf(f.global)
	next := settings.Folder{}
	for _, key := range settings.FolderKeys() {
		v, set := wanted[key]
		_, pinned := existing[key]
		g, inGlobal := globalFolder[key]
		if set && (pinned || !inGlobal || v != g) {
			next[key] = v
		}
	}
	global := settings.RestoreFolder(cfg, f.global)
	if err := f.Store.SaveSettings(global); err != nil {
		return err
	}
	f.global = global
	if reflect.DeepEqual(next, existing) {
		return nil
	}
	if err := writeAtomic(f.file(), []byte(next.TOML()), 0o644); err != nil {
		return &UnwritableError{Path: f.file(), Err: err}
	}
	return nil
}
