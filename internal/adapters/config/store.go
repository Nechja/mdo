package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"reflect"
	"sort"
	"sync"

	"github.com/BurntSushi/toml"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/ports"
)

type Store struct {
	paths Paths
	mu    sync.Mutex

	held map[string]any
}

var _ ports.ConfigStore = (*Store)(nil)

func New(p Paths) *Store { return &Store{paths: p} }

func Open() *Store { return New(DefaultPaths()) }

func (s *Store) Paths() Paths { return s.paths }

type BrokenFileError struct {
	Path string
	Line int
	Err  error
}

func (e *BrokenFileError) Error() string {
	return fmt.Sprintf("%s has a syntax error on line %d and was left untouched; fix it (or delete it) to save settings: %v", e.Path, e.Line, e.Err)
}

func (e *BrokenFileError) Unwrap() error { return e.Err }

type UnwritableError struct {
	Path string
	Err  error
}

func (e *UnwritableError) Error() string {
	return fmt.Sprintf("could not write %s (%s); the change lasts until you quit", e.Path, rootCause(e.Err))
}

func (e *UnwritableError) Unwrap() error { return e.Err }

func unwritable(path string, err error) error {
	if err == nil {
		return nil
	}
	return &UnwritableError{Path: path, Err: err}
}

func rootCause(err error) string {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err.Error()
		}
		err = next
	}
}

func (e *BrokenFileError) BrokenPath() string { return e.Path }

func (e *BrokenFileError) BrokenLine() int { return e.Line }

func parseWarning(path string, err error) ports.ConfigWarning {
	var pe toml.ParseError
	if errors.As(err, &pe) {
		return ports.ConfigWarning{File: path, Line: pe.Position.Line, Message: "invalid TOML: " + pe.Message}
	}
	return ports.ConfigWarning{File: path, Message: err.Error()}
}

func readTree(path string) (tree map[string]any, exists bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	tree = map[string]any{}
	if _, err := toml.Decode(string(data), &tree); err != nil {
		return nil, true, err
	}
	return tree, true, nil
}

func settingsTree(s settings.Settings) map[string]any {
	var buf bytes.Buffer
	tree := map[string]any{}

	if err := toml.NewEncoder(&buf).Encode(s); err == nil {
		_, _ = toml.Decode(buf.String(), &tree)
	}
	vault, _ := tree["vault"].(map[string]any)
	if vault == nil {
		vault = map[string]any{}
		tree["vault"] = vault
	}
	ignore := make([]any, len(s.Vault.Ignore))
	for i, g := range s.Vault.Ignore {
		ignore[i] = g
	}
	vault["ignore"] = ignore

	kb := map[string]any{}
	for id, keys := range s.Keybindings {
		list := make([]any, len(keys))
		for i, k := range keys {
			list[i] = k
		}
		kb[id] = list
	}
	tree["keybindings"] = kb

	plugins := map[string]any{}
	for id, p := range s.Plugins {
		t := maps.Clone(p.Options)
		if t == nil {
			t = map[string]any{}
		}
		t["enabled"] = p.Enabled
		plugins[id] = t
	}
	tree["plugins"] = plugins
	return tree
}

var wholesale = map[string]bool{"keybindings": true, "plugins": true}

var defaultTree = settingsTree(settings.Default())

func (s *Store) LoadSettings() (settings.Settings, []ports.ConfigWarning) {
	path := s.paths.ConfigFile()
	out := settings.Default()
	raw, _, err := readTree(path)
	if err != nil {
		w := parseWarning(path, err)
		w.Message += "; using the default settings until it is fixed"
		return out, []ports.ConfigWarning{w}
	}
	var warns []ports.ConfigWarning
	warn := func(format string, args ...any) {
		warns = append(warns, ports.ConfigWarning{File: path, Message: fmt.Sprintf(format, args...)})
	}
	for _, note := range settings.Migrate(raw) {
		warn("%s", note)
	}
	known := sanitize(raw, defaultTree, "", warn)

	plugins, _ := known["plugins"].(map[string]any)
	delete(known, "plugins")
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(known); err != nil {
		warn("could not interpret settings (%v); using defaults", err)
	} else if _, err := toml.Decode(buf.String(), &out); err != nil {
		out = settings.Default()
		warn("could not interpret settings (%v); using defaults", err)
	}
	for id, v := range plugins {
		table := maps.Clone(v.(map[string]any))

		p := settings.Plugin{Enabled: true}
		if e, ok := table["enabled"].(bool); ok {
			p.Enabled = e
		}
		delete(table, "enabled")
		if len(table) > 0 {
			p.Options = table
		}
		out.Plugins[id] = p
	}
	for _, note := range out.Validate() {
		warn("%s", note)
	}
	s.mu.Lock()
	s.held = settingsTree(out)
	s.mu.Unlock()
	return out, warns
}

func keepOutsideEdits(cur, held, disk, def map[string]any, prefix string) {
	for k, dv := range def {
		name := prefix + k
		diskValue, onDisk := disk[k]
		if !onDisk {
			continue
		}
		cm, curTable := cur[k].(map[string]any)
		hm, heldTable := held[k].(map[string]any)
		dm, diskTable := diskValue.(map[string]any)
		switch sub, nested := dv.(map[string]any); {
		case wholesale[name]:
			if curTable && heldTable && diskTable {
				keepOutsideEntries(cm, hm, dm)
			}
		case nested:
			if curTable && heldTable && diskTable {
				keepOutsideEdits(cm, hm, dm, sub, name+".")
			}
		case reflect.DeepEqual(cur[k], held[k]):
			cur[k] = diskValue
		}
	}
}

func keepOutsideEntries(cur, held, disk map[string]any) {
	for id, value := range disk {
		if reflect.DeepEqual(cur[id], held[id]) {
			cur[id] = value
		}
	}
	for id := range held {
		if _, onDisk := disk[id]; !onDisk && reflect.DeepEqual(cur[id], held[id]) {
			delete(cur, id)
		}
	}
}

func typeName(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case int64:
		return "an integer"
	case float64:
		return "a number"
	case bool:
		return "true/false"
	case map[string]any:
		return "a table"
	case []any, []map[string]any:
		return "a list"
	}
	return fmt.Sprintf("%T", v)
}

func stringList(v any) ([]any, bool) {
	switch x := v.(type) {
	case string:

		return []any{x}, true
	case []any:
		for _, e := range x {
			if _, ok := e.(string); !ok {
				return nil, false
			}
		}
		return x, true
	}
	return nil, false
}

func sanitize(raw, def map[string]any, prefix string, warn func(string, ...any)) map[string]any {
	out := map[string]any{}
	keys := make([]string, 0, len(def))
	for k := range def {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rv, ok := raw[k]
		if !ok {
			continue
		}
		name := prefix + k
		bad := func(want string) {
			warn("%s should be %s, not %s; using the default", name, want, typeName(rv))
		}
		switch dv := def[k].(type) {
		case map[string]any:
			rm, ok := rv.(map[string]any)
			switch {
			case !ok:
				bad("a table")
			case name == "keybindings":
				out[k] = sanitizeKeybindings(rm, warn)
			case name == "plugins":
				out[k] = sanitizePlugins(rm, warn)
			default:
				out[k] = sanitize(rm, dv, name+".", warn)
			}
		case []any:
			if list, ok := stringList(rv); ok {
				out[k] = list
			} else {
				bad("a list of strings")
			}
		default:
			if reflect.TypeOf(rv) != reflect.TypeOf(dv) {
				bad(typeName(dv))
			} else {
				out[k] = rv
			}
		}
	}
	return out
}

func sanitizeKeybindings(rm map[string]any, warn func(string, ...any)) map[string]any {
	kb := map[string]any{}
	for id, v := range rm {
		list, ok := stringList(v)
		if !ok {
			warn("keybindings.%q should be a list of key strings, not %s; ignoring it", id, typeName(v))
			continue
		}
		kb[id] = list
	}
	return kb
}

func sanitizePlugins(rm map[string]any, warn func(string, ...any)) map[string]any {
	pl := map[string]any{}
	for id, v := range rm {
		table, ok := v.(map[string]any)
		if !ok {
			warn("plugins.%s should be a table, not %s; ignoring it", id, typeName(v))
			continue
		}
		if e, has := table["enabled"]; has {
			if _, ok := e.(bool); !ok {
				warn("plugins.%s.enabled should be true/false, not %s; treating the plugin as enabled", id, typeName(e))
			}
		}
		pl[id] = table
	}
	return pl
}

func merge(disk, cur, def map[string]any, prefix string) map[string]any {
	out := maps.Clone(cur)
	for k, dv := range disk {
		name := prefix + k
		if wholesale[name] {
			continue
		}
		_, known := def[k]
		if !known {
			if _, shadowed := out[k]; !shadowed {
				out[k] = dv
			}
			continue
		}
		dm, ok1 := dv.(map[string]any)
		cm, ok2 := out[k].(map[string]any)
		sub, ok3 := def[k].(map[string]any)
		if ok1 && ok2 && ok3 {
			out[k] = merge(dm, cm, sub, name+".")
		}
	}
	return out
}

func (s *Store) SaveSettings(cfg settings.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.paths.ConfigFile()
	disk, _, err := readTree(path)
	if err != nil {
		w := parseWarning(path, err)
		return &BrokenFileError{Path: path, Line: w.Line, Err: err}
	}
	settings.Migrate(disk)
	cur := settingsTree(cfg)
	held := settingsTree(cfg)
	if s.held != nil {
		keepOutsideEdits(cur, s.held, sanitize(disk, defaultTree, "", func(string, ...any) {}), defaultTree, "")
	}
	merged := merge(disk, cur, defaultTree, "")
	data, err := renderConfig(merged)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	if err := writeAtomic(path, data, 0o600); err != nil {
		return &UnwritableError{Path: path, Err: err}
	}
	s.held = held
	return nil
}

func (s *Store) EnsureDefaultConfig() (created bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.paths.ConfigFile()
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	data, err := renderConfig(defaultTree)
	if err != nil {
		return false, err
	}
	return true, writeAtomic(path, data, 0o600)
}
