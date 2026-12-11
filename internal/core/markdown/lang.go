package markdown

import (
	"sort"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2/lexers"
)

const (
	LanguageMarkdown       = ""
	LanguageText           = "text"
	LanguageMarkdownSource = "markdown"
)

var markdownExts = map[string]bool{
	".md": true, ".mdx": true, ".markdown": true, ".mdown": true, ".mkd": true, ".mkdn": true, ".mdwn": true, ".mdtxt": true, ".mdtext": true,
}

var textExts = map[string]bool{
	".txt": true, ".text": true, ".log": true, ".conf": true, ".cfg": true, ".env": true, ".csv": true, ".tsv": true,
}

var languageByName = map[string]string{
	"go.mod": LanguageText, "go.sum": LanguageText, "go.work": LanguageText, "go.work.sum": LanguageText,
	".gitignore": LanguageText, ".dockerignore": LanguageText, ".gitattributes": LanguageText, ".editorconfig": "INI",
	"license": LanguageText, "copying": LanguageText, "notice": LanguageText, "authors": LanguageText,
	"makefile": "Makefile", "gnumakefile": "Makefile", "dockerfile": "Docker", "containerfile": "Docker",
	"justfile": "Makefile", "vagrantfile": "Ruby", "gemfile": "Ruby", "rakefile": "Ruby",
	".bashrc": "Bash", ".zshrc": "Bash", ".profile": "Bash", ".bash_profile": "Bash",
}

var languageByExt = map[string]string{
	".sql": "SQL", ".h": "C", ".hpp": "C++", ".jsonc": "JSON", ".json5": "JSON", ".mjs": "JavaScript", ".cjs": "JavaScript",
	".tsx": "TypeScript", ".jsx": "JavaScript", ".yml": "YAML", ".yaml": "YAML", ".zsh": "Bash", ".fish": "Fish",
}

func DetectLanguage(path, firstLine string) string {
	base := path
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	if base == "" {
		return LanguageMarkdown
	}
	lower := strings.ToLower(base)
	if lang, ok := languageByName[lower]; ok {
		return lang
	}
	if strings.HasPrefix(lower, "dockerfile.") || strings.HasSuffix(lower, ".dockerfile") {
		return "Docker"
	}
	ext := ""
	if i := strings.LastIndexByte(lower, '.'); i > 0 {
		ext = lower[i:]
	}
	switch {
	case markdownExts[ext]:
		return LanguageMarkdown
	case textExts[ext]:
		return LanguageText
	}
	if lang, ok := languageByExt[ext]; ok {
		return lang
	}
	if lang := shebangLanguage(firstLine); lang != "" {
		return lang
	}
	if ext != "" {
		if lx := lexers.Match(lower); lx != nil {
			return canonical(lx.Config().Name)
		}
		return LanguageText
	}
	return LanguageMarkdown
}

func canonical(name string) string {
	switch strings.ToLower(name) {
	case "markdown":
		return LanguageMarkdown
	case "plaintext", "text", "plain text":
		return LanguageText
	}
	return name
}

func shebangLanguage(line string) string {
	if !strings.HasPrefix(line, "#!") {
		return ""
	}
	fields := strings.Fields(line[2:])
	if len(fields) == 0 {
		return ""
	}
	prog := fields[0]
	if i := strings.LastIndexByte(prog, '/'); i >= 0 {
		prog = prog[i+1:]
	}
	if prog == "env" {
		prog = ""
		for _, f := range fields[1:] {
			if !strings.HasPrefix(f, "-") && !strings.Contains(f, "=") {
				prog = f
				break
			}
		}
	}
	prog = strings.TrimRight(prog, "0123456789.")
	switch prog {
	case "":
		return ""
	case "sh", "bash", "zsh", "ksh", "dash", "ash":
		return "Bash"
	case "node", "nodejs", "deno", "bun":
		return "JavaScript"
	case "python", "pypy":
		return "Python"
	}
	if lx := lexers.Get(prog); lx != nil {
		return canonical(lx.Config().Name)
	}
	return ""
}

func NormalizeLanguage(name string) (string, bool) {
	n := strings.TrimSpace(name)
	switch strings.ToLower(n) {
	case "", "markdown", "md":
		return LanguageMarkdown, true
	case "text", "plain text", "plaintext", "txt":
		return LanguageText, true
	}
	if lx := lexers.Get(n); lx != nil {
		return canonical(lx.Config().Name), true
	}
	return "", false
}

func LanguageLabel(lang string) string {
	switch lang {
	case LanguageMarkdown:
		return "Markdown"
	case LanguageText:
		return "Plain Text"
	case LanguageMarkdownSource:
		return "Markdown Source"
	}
	return lang
}

func Extension(lang string) string {
	switch lang {
	case LanguageMarkdown, LanguageMarkdownSource:
		return ".md"
	case LanguageText:
		return ".txt"
	}
	lx := lexers.Get(lang)
	if lx == nil {
		return ""
	}
	for _, glob := range lx.Config().Filenames {
		ext, ok := strings.CutPrefix(glob, "*")
		if ok && plainExtension(ext) && DetectLanguage("file"+ext, "") == lang {
			return ext
		}
	}
	return ""
}

func plainExtension(ext string) bool {
	if len(ext) < 2 || ext[0] != '.' {
		return false
	}
	for _, r := range ext[1:] {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func Aliases(lang string) []string {
	lx := lexers.Get(lang)
	if lx == nil || lang == LanguageMarkdown || lang == LanguageText {
		return nil
	}
	return lx.Config().Aliases
}

func WantsHardTabs(lang string) bool {
	switch lang {
	case "Go", "Makefile":
		return true
	}
	return false
}

var (
	languageListOnce sync.Once
	languageList     []string
)

func Languages() []string {
	languageListOnce.Do(func() {
		seen := map[string]bool{}
		for _, name := range lexers.Names(false) {
			lx := lexers.Get(name)
			if lx == nil {
				continue
			}
			c := canonical(lx.Config().Name)
			if c == LanguageMarkdown || c == LanguageText || seen[c] {
				continue
			}
			seen[c] = true
			languageList = append(languageList, c)
		}
		sort.Slice(languageList, func(i, j int) bool { return strings.ToLower(languageList[i]) < strings.ToLower(languageList[j]) })
	})
	return append([]string(nil), languageList...)
}
