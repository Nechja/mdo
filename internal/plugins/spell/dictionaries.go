package spell

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	corespell "mdoffice/internal/core/spell"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const dictionaryDirsEnv = "MDO_HUNSPELL_DIRS"

var systemDictionaryDirs = []string{
	"/usr/share/hunspell", "/usr/share/myspell", "/usr/share/myspell/dicts",
	"/usr/local/share/hunspell", "/opt/homebrew/share/hunspell", "/Library/Spelling",
}

func dictionaryDirs(getenv func(string) string) []string {
	if v := getenv(dictionaryDirsEnv); v != "" {
		return strings.Split(v, ":")
	}
	dirs := slices.Clone(systemDictionaryDirs)
	if home := getenv("HOME"); home != "" {
		dirs = append(dirs, path.Join(home, "Library/Spelling"), path.Join(home, ".local/share/hunspell"))
	}
	return dirs
}

func dictionaryNames(fsys ports.FS, dir string, lang corespell.Language) []string {
	names := []string{string(lang), lang.Base()}
	infos, _ := fsys.ReadDir(dir)
	var others []string
	for _, info := range infos {
		name, ok := strings.CutSuffix(info.Name(), ".dic")
		if ok && strings.HasPrefix(strings.ToLower(name), lang.Base()+"_") && !slices.Contains(names, name) {
			others = append(others, name)
		}
	}
	slices.Sort(others)
	return append(names, others...)
}

type systemDictionary struct{ file string }

func loadSystemDictionary(fsys ports.FS, dirs []string, lang corespell.Language) (systemDictionary, error) {
	var refused error
	for _, dir := range dirs {
		for _, name := range dictionaryNames(fsys, dir, lang) {
			dic, err := fsys.ReadFile(path.Join(dir, name+".dic"))
			if err != nil {
				continue
			}
			aff, err := fsys.ReadFile(path.Join(dir, name+".aff"))
			if err != nil {
				continue
			}
			if err := corespell.LoadHunspell(lang, aff, dic); err != nil {
				if refused == nil {
					refused = errors.New(name + ".dic " + err.Error())
				}
				continue
			}
			return systemDictionary{file: path.Join(dir, name+".dic")}, nil
		}
	}
	if refused != nil {
		return systemDictionary{}, refused
	}
	return systemDictionary{}, fs.ErrNotExist
}

func (p *Plugin) findDictionary(lang corespell.Language) {
	p.missing, p.missingWhy, p.lookingUp = lang, "", true
	fsys, dirs := p.h.FS(), dictionaryDirs(p.h.Getenv)
	plugin.Async(p.h, func() (systemDictionary, error) {
		return loadSystemDictionary(fsys, dirs, lang)
	}, func(found systemDictionary, err error) {
		if p.missing != lang {
			return
		}
		p.lookingUp = false
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				p.missingWhy = err.Error()
				p.h.Logf("spell: %v", err)
			}
			p.revision++
			p.h.Redraw()
			return
		}
		p.h.Logf("spell: using %s", found.file)
		p.missing = ""
		p.applyLanguage(lang)
	})
}

func (p *Plugin) useLanguage(lang corespell.Language) {
	if corespell.HasDictionary(lang) {
		p.missing, p.missingWhy, p.lookingUp = "", "", false
		if lang != p.checker.Language() || !p.loaded {
			p.applyLanguage(lang)
		}
		p.invalidateAll()
		return
	}
	if lang != p.missing {
		p.findDictionary(lang)
		p.invalidateAll()
	}
}

func (p *Plugin) missingText() string {
	name := languageName(p.missing)
	if p.missingWhy != "" {
		return "The " + name + " dictionary " + p.missingWhy + ", so spelling is off for " + name + "."
	}
	return "No " + name + " dictionary on this computer, so spelling is off for " + name + ". Install a hunspell dictionary for " + name + ", or choose another language in Spelling Language…"
}

func (p *Plugin) explainMissing() {
	if p.lookingUp {
		p.h.SetStatusMessage("Looking for a " + languageName(p.missing) + " dictionary…")
		return
	}
	p.h.Toast(plugin.ToastInfo, p.missingText())
}
