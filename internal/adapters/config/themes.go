package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/ports"
)

func (s *Store) LoadThemes() ([]theme.Definition, []ports.ConfigWarning) {
	dir := s.paths.ThemesDir()
	files, err := filepath.Glob(filepath.Join(dir, "*.toml"))
	if err != nil || len(files) == 0 {
		return nil, nil
	}
	sort.Strings(files)
	var defs []theme.Definition
	var warns []ports.ConfigWarning
	for _, path := range files {
		tree, _, err := readTree(path)
		if err != nil {
			warns = append(warns, parseWarning(path, err))
			continue
		}
		warn := func(format string, args ...any) {
			warns = append(warns, ports.ConfigWarning{File: path, Message: fmt.Sprintf(format, args...)})
		}
		def := decodeTheme(tree, warn)
		if strings.TrimSpace(def.ID) == "" {
			def.ID = strings.TrimSuffix(filepath.Base(path), ".toml")
		}
		defs = append(defs, def)
	}
	return defs, warns
}

func decodeTheme(tree map[string]any, warn func(string, ...any)) theme.Definition {
	var def theme.Definition
	str := func(key string, dst *string) {
		switch v := tree[key].(type) {
		case nil:
		case string:
			*dst = v
		default:
			warn("%s should be a string, not %s; ignoring it", key, typeName(v))
		}
	}
	str("id", &def.ID)
	str("name", &def.Name)
	str("base", &def.Base)
	str("tint", &def.Tint)
	switch v := tree["dark"].(type) {
	case nil:
	case bool:
		def.Dark = &v
	default:
		warn("dark should be true/false, not %s; ignoring it", typeName(v))
	}
	switch v := tree["stripes"].(type) {
	case nil:
	case []any:
		for _, e := range v {
			if h, ok := e.(string); ok {
				def.Stripes = append(def.Stripes, h)
			} else {
				warn("stripes should be a list of hex color strings; ignoring %v", e)
			}
		}
	default:
		warn("stripes should be a list of hex color strings, not %s; ignoring it", typeName(v))
	}
	for k := range tree {
		switch k {
		case "id", "name", "base", "tint", "dark", "stripes", "roles":
		default:
			warn("unknown key %q (known: id, name, base, dark, stripes, tint, roles)", k)
		}
	}
	switch v := tree["roles"].(type) {
	case nil:
	case map[string]any:
		def.Roles = map[string]theme.RoleOverride{}
		flattenRoles("", v, def.Roles, warn)
	default:
		warn("roles should be a table, not %s; ignoring it", typeName(v))
	}
	return def
}

func flattenRoles(prefix string, table map[string]any, out map[string]theme.RoleOverride, warn func(string, ...any)) {
	var o theme.RoleOverride
	has := false
	keys := make([]string, 0, len(table))
	for k := range table {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := table[k]
		if sub, ok := v.(map[string]any); ok {
			name := k
			if prefix != "" {
				name = prefix + "." + k
			}
			flattenRoles(name, sub, out, warn)
			continue
		}
		if prefix == "" {
			warn("roles.%s should be a table of overrides, not %s; ignoring it", k, typeName(v))
			continue
		}
		color := func(dst *string) {
			if sv, ok := v.(string); ok {
				*dst, has = sv, true
			} else {
				warn("role %q: %s should be a hex color string, not %s; ignoring it", prefix, k, typeName(v))
			}
		}
		flag := func(dst **bool) {
			if bv, ok := v.(bool); ok {
				*dst, has = &bv, true
			} else {
				warn("role %q: %s should be true/false, not %s; ignoring it", prefix, k, typeName(v))
			}
		}
		switch k {
		case "fg":
			color(&o.FG)
		case "bg":
			color(&o.BG)
		case "underline_color", "underline-color":
			color(&o.UnderlineColor)
		case "underline":
			switch uv := v.(type) {
			case string:
				o.Underline, has = uv, true
			case bool:
				o.Underline, has = "none", true
				if uv {
					o.Underline = "single"
				}
			default:
				warn("role %q: underline should be a style name or true/false, not %s; ignoring it", prefix, typeName(v))
			}
		case "bold":
			flag(&o.Bold)
		case "italic":
			flag(&o.Italic)
		case "strike", "strikethrough":
			flag(&o.Strike)
		case "faint":
			flag(&o.Faint)
		default:
			warn("role %q: unknown attribute %q (known: fg, bg, underline_color, underline, bold, italic, strike, faint)", prefix, k)
		}
	}
	if has {
		out[prefix] = o
	}
}

func (s *Store) LoadThemesInto(reg *theme.Registry) []ports.ConfigWarning {
	defs, warns := s.LoadThemes()
	file := func(d theme.Definition) string {
		return filepath.Join(s.paths.ThemesDir(), theme.NormalizeID(d.ID)+".toml")
	}
	pending := defs
	for len(pending) > 0 {
		var failed []theme.Definition
		var errs []error
		for _, d := range pending {
			if _, err := reg.Define(d); err != nil {
				failed = append(failed, d)
				errs = append(errs, err)
			}
		}

		if len(failed) == len(pending) {
			for i, d := range failed {
				warns = append(warns, ports.ConfigWarning{File: file(d), Message: errs[i].Error()})
			}
			break
		}
		pending = failed
	}
	return warns
}

func (s *Store) SaveTheme(def theme.Definition) error {
	id := theme.NormalizeID(def.ID)
	if id == "" {
		return errors.New("theme has no id")
	}
	def.ID = id
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(def); err != nil {
		return fmt.Errorf("encode theme %s: %w", id, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	target := filepath.Join(s.paths.ThemesDir(), id+".toml")
	if err := writeAtomic(target, buf.Bytes(), 0o644); err != nil {
		return unwritable(target, err)
	}
	s.removeOtherThemeFiles(id, target)
	return nil
}

func (s *Store) removeOtherThemeFiles(id, keep string) error {
	kept, keptErr := os.Stat(keep)
	files, _ := filepath.Glob(filepath.Join(s.paths.ThemesDir(), "*.toml"))
	for _, path := range files {
		if info, err := os.Stat(path); path == keep || keptErr == nil && err == nil && os.SameFile(info, kept) {
			continue
		}
		tree, _, err := readTree(path)
		if err != nil {
			continue
		}
		declared, _ := tree["id"].(string)
		if strings.TrimSpace(declared) == "" {
			declared = strings.TrimSuffix(filepath.Base(path), ".toml")
		}
		if theme.NormalizeID(declared) != id {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteTheme(id string) error {
	id = theme.NormalizeID(id)
	if id == "" {
		return errors.New("theme has no id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	target := filepath.Join(s.paths.ThemesDir(), id+".toml")
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.removeOtherThemeFiles(id, target)
}
