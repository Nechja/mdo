package themestudio

import (
	"bytes"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

type themeDeleter interface {
	DeleteTheme(id string) error
}

type library struct {
	h plugin.Host
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func isBuiltin(id string) bool {
	for _, t := range theme.Builtins() {
		if t.ID == id {
			return true
		}
	}
	return false
}

func hexList(colors []theme.Color) []string {
	out := make([]string, len(colors))
	for i, c := range colors {
		out[i] = c.Hex()
	}
	return out
}

func cloneDefinition(def theme.Definition) theme.Definition {
	out := def
	out.Stripes = append([]string(nil), def.Stripes...)
	if def.Dark != nil {
		dark := *def.Dark
		out.Dark = &dark
	}
	out.Roles = make(map[string]theme.RoleOverride, len(def.Roles))
	for name, o := range def.Roles {
		out.Roles[name] = o
	}
	return out
}

func (l library) definitions() map[string]theme.Definition {
	defs, _ := l.h.Config().LoadThemes()
	out := make(map[string]theme.Definition, len(defs))
	for _, def := range defs {
		def.ID = theme.NormalizeID(def.ID)
		out[def.ID] = def
	}
	return out
}

func (l library) definitionOf(t *theme.Theme) theme.Definition {
	if def, ok := l.definitions()[t.ID]; ok {
		return cloneDefinition(def)
	}
	dark := t.Dark
	return theme.Definition{ID: t.ID, Name: t.Name, Base: t.ID, Dark: &dark, Roles: map[string]theme.RoleOverride{}}
}

func (l library) exists(id string) bool {
	for _, t := range l.h.Themes().List() {
		if t.ID == id {
			return true
		}
	}
	return false
}

func (l library) nameProblem(name, keepID string) string {
	id := theme.NormalizeID(name)
	switch {
	case strings.TrimSpace(name) == "":
		return "Give the theme a name"
	case id == "":
		return "Use at least one letter or digit"
	case id != keepID && l.exists(id):
		return "A theme with the id " + id + " already exists"
	}
	return ""
}

func (l library) save(def theme.Definition) (*theme.Theme, error) {
	if _, err := l.h.Themes().Resolve(def); err != nil {
		return nil, err
	}
	if err := l.h.Config().SaveTheme(def); err != nil {
		return nil, err
	}
	return l.h.Themes().Define(def)
}

func counterpartName(name string, dark bool) string {
	trimmed := strings.TrimSpace(name)
	for _, suffix := range []string{" dark", " light"} {
		if len(trimmed) > len(suffix) && strings.EqualFold(trimmed[len(trimmed)-len(suffix):], suffix) {
			trimmed = strings.TrimSpace(trimmed[:len(trimmed)-len(suffix)])
		}
	}
	if dark {
		return trimmed + " Dark"
	}
	return trimmed + " Light"
}

func (l library) counterpartOf(t *theme.Theme) theme.Definition {
	def := l.definitionOf(t)
	dark := !t.Dark
	def.ID, def.Name, def.Dark = theme.CounterpartID(t.ID, dark), counterpartName(t.Name, dark), &dark
	plain := cloneDefinition(def)
	for name, o := range plain.Roles {
		o.FG, o.BG, o.UnderlineColor = "", "", ""
		plain.Roles[name] = o
	}
	twin, err := l.h.Themes().Resolve(plain)
	if err != nil {
		return plain
	}
	for name, o := range def.Roles {
		role, ok := theme.RoleByName(name)
		if !ok {
			continue
		}
		def.Roles[name] = refit(o, role, t, twin)
	}
	return def
}

const (
	refitContrastCap = 7
	refitMinContrast = 1.5
)

func surfaceOf(t *theme.Theme, r theme.Role) theme.Color {
	if bg := t.Style(r).BG; bg.IsSet() {
		return bg
	}
	return t.Style(theme.EditorBG).BG
}

func mirrored(c, from, to theme.Color) theme.Color {
	l, ch, h := c.OKLCH()
	fl, _, _ := from.OKLCH()
	tl, _, _ := to.OKLCH()
	return theme.FromOKLCH(min(max(tl-(l-fl), 0), 1), ch, h)
}

func refit(o theme.RoleOverride, r theme.Role, from, to *theme.Theme) theme.RoleOverride {
	fromBG, toBG := from.Style(theme.EditorBG).BG, to.Style(theme.EditorBG).BG
	surface := surfaceOf(to, r)
	if c, err := theme.Hex(o.BG); err == nil {
		surface = mirrored(c, fromBG, toBG)
		o.BG = surface.Hex()
	}
	ink := func(hex string) string {
		c, err := theme.Hex(hex)
		if err != nil {
			return hex
		}
		want := min(max(theme.Contrast(c, surfaceOf(from, r)), refitMinContrast), refitContrastCap)
		return mirrored(c, fromBG, toBG).WithContrast(want, surface).Hex()
	}
	if o.FG != "" {
		o.FG = ink(o.FG)
	}
	if o.UnderlineColor != "" {
		o.UnderlineColor = ink(o.UnderlineColor)
	}
	return o
}

func (l library) twinOf(t *theme.Theme) (*theme.Theme, bool) {
	twin, ok := l.h.Themes().Counterpart(t.ID)
	if !ok || isBuiltin(twin.ID) {
		return nil, false
	}
	return twin, true
}

func twinTarget(twin *theme.Theme, id, name string) (string, string) {
	return theme.CounterpartID(id, twin.Dark), counterpartName(name, twin.Dark)
}

func (l library) renameProblem(t *theme.Theme, name string) string {
	if problem := l.nameProblem(name, t.ID); problem != "" {
		return problem
	}
	twin, ok := l.twinOf(t)
	if !ok {
		return ""
	}
	id, _ := twinTarget(twin, theme.NormalizeID(name), name)
	if id != twin.ID && id != t.ID && l.exists(id) {
		return "The " + opposite(t.Dark) + " twin id " + id + " is taken"
	}
	return ""
}

func (l library) rename(oldID string, def theme.Definition) (*theme.Theme, error) {
	saved, err := l.save(def)
	if err != nil || saved.ID == oldID {
		return saved, err
	}
	for _, other := range l.definitions() {
		if other.ID == oldID || other.ID == saved.ID || theme.NormalizeID(other.Base) != oldID {
			continue
		}
		other.Base = saved.ID
		if _, err := l.save(other); err != nil {
			l.remove(saved.ID)
			return nil, err
		}
	}
	return saved, nil
}

func (l library) dependants(id string) []string {
	var names []string
	for _, def := range l.definitions() {
		if def.ID != id && theme.NormalizeID(def.Base) == id {
			name := def.Name
			if name == "" {
				name = def.ID
			}
			names = append(names, name)
		}
	}
	return names
}

func (l library) remove(id string) error {
	deleter, ok := l.h.Config().(themeDeleter)
	if !ok {
		return errors.New("this configuration store cannot delete themes")
	}
	if err := deleter.DeleteTheme(id); err != nil {
		return err
	}
	l.h.Themes().Remove(id)
	return nil
}

func (l library) themesDir() string {
	return filepath.ToSlash(filepath.Join(filepath.Dir(filepath.FromSlash(l.h.SettingsPath())), "themes"))
}

func (l library) themeFile(id string) string { return l.themesDir() + "/" + id + ".toml" }

func encodeDefinition(def theme.Definition) string {
	def.ID = theme.NormalizeID(def.ID)
	if len(def.Roles) == 0 {
		def.Roles = nil
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(def); err != nil {
		return "# " + err.Error() + "\n"
	}
	return buf.String()
}

func (l library) exportText(t *theme.Theme) string {
	if !isBuiltin(t.ID) {
		return encodeDefinition(l.definitionOf(t))
	}
	dark := t.Dark
	return encodeDefinition(theme.Definition{
		ID: t.ID + "-copy", Name: t.Name + " Copy", Base: t.ID, Dark: &dark, Stripes: hexList(t.Stripes()),
	})
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.ToSlash(filepath.Join(home, strings.TrimPrefix(path, "~")))
		}
	}
	return path
}

type importPlan struct {
	id       string
	data     []byte
	replaces bool
}

func (l library) planImport(path string) (importPlan, error) {
	path = expandHome(strings.TrimSpace(path))
	data, err := l.h.FS().ReadFile(path)
	if err != nil {
		return importPlan{}, fileProblem(err, filepath.Base(path), "read")
	}
	id, err := declaredID(data, path)
	if err != nil {
		return importPlan{}, fmt.Errorf("%s is not valid TOML: %s", filepath.Base(path), firstLine(err.Error()))
	}
	switch {
	case id == "":
		return importPlan{}, errors.New("the theme has no id")
	case isBuiltin(id):
		return importPlan{}, fmt.Errorf("%s is a built-in theme; change the id in the file", id)
	}
	return importPlan{id: id, data: data, replaces: l.exists(id)}, nil
}

func declaredID(data []byte, path string) (string, error) {
	var head struct {
		ID string `toml:"id"`
	}
	if err := toml.Unmarshal(data, &head); err != nil {
		return "", err
	}
	if id := theme.NormalizeID(head.ID); id != "" {
		return id, nil
	}
	return theme.NormalizeID(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))), nil
}

func (l library) removeOtherFilesDefining(id, keep string) {
	fs := l.h.FS()
	entries, err := fs.ReadDir(l.themesDir())
	if err != nil {
		return
	}
	kept, keptErr := fs.Stat(keep)
	for _, e := range entries {
		file := l.themesDir() + "/" + e.Name()
		if file == keep || e.IsDir() || filepath.Ext(e.Name()) != ".toml" {
			continue
		}
		if info, err := fs.Stat(file); err == nil && keptErr == nil && os.SameFile(info, kept) {
			continue
		}
		data, err := fs.ReadFile(file)
		if err != nil {
			continue
		}
		if other, err := declaredID(data, file); err == nil && other == id {
			fs.Remove(file)
		}
	}
}

func (l library) runImport(plan importPlan) (*theme.Theme, []string, error) {
	fs := l.h.FS()
	target := l.themeFile(plan.id)
	previous, readErr := fs.ReadFile(target)
	if readErr != nil && !errors.Is(readErr, iofs.ErrNotExist) {
		return nil, nil, fileProblem(readErr, plan.id+".toml", "read")
	}
	restore := func(cause error) error {
		undo := fs.Remove(target)
		if readErr == nil {
			undo = fs.WriteFile(target, previous)
		}
		if undo != nil {
			return errors.Join(cause, fileProblem(undo, plan.id+".toml", "put back"))
		}
		return cause
	}
	if err := fs.MkdirAll(l.themesDir()); err != nil {
		return nil, nil, fileProblem(err, l.themesDir(), "create")
	}
	if err := fs.WriteFile(target, plan.data); err != nil {
		return nil, nil, fileProblem(err, plan.id+".toml", "write")
	}
	defs, warnings := l.h.Config().LoadThemes()
	var notes []string
	for _, w := range warnings {
		if filepath.Base(w.File) == plan.id+".toml" {
			notes = append(notes, w.Message)
		}
	}
	for _, def := range defs {
		if theme.NormalizeID(def.ID) != plan.id {
			continue
		}
		t, err := l.h.Themes().Define(def)
		if err != nil {
			return nil, nil, restore(err)
		}
		l.removeOtherFilesDefining(plan.id, target)
		return t, notes, nil
	}
	if len(notes) > 0 {
		return nil, nil, restore(errors.New(notes[0]))
	}
	return nil, nil, restore(errors.New("the file does not define a theme"))
}

func fileProblem(err error, name, verb string) error {
	var pathErr *iofs.PathError
	switch {
	case errors.Is(err, iofs.ErrNotExist):
		return fmt.Errorf("%s does not exist", name)
	case errors.Is(err, iofs.ErrPermission):
		return fmt.Errorf("no permission to %s %s", verb, name)
	case errors.As(err, &pathErr) && strings.Contains(pathErr.Err.Error(), "is a directory"):
		return fmt.Errorf("%s is a folder, not a theme file", name)
	case errors.As(err, &pathErr):
		return fmt.Errorf("cannot %s %s: %s", verb, name, pathErr.Err.Error())
	}
	return fmt.Errorf("cannot %s %s", verb, name)
}
