package templates

import (
	"cmp"
	"embed"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

type Kind string

const (
	Note    Kind = "note"
	Sheet   Kind = "sheet"
	Deck    Kind = "deck"
	Diagram Kind = "diagram"
	Learn   Kind = "learn"
)

var kinds = []Kind{Note, Sheet, Deck, Diagram, Learn}

var groupNames = map[Kind]string{
	Note: "Notes", Sheet: "Spreadsheets", Deck: "Presentations", Diagram: "Diagrams", Learn: "Learn",
}

func Kinds() []Kind { return slices.Clone(kinds) }

func (k Kind) Known() bool { return slices.Contains(kinds, k) }

func (k Kind) Group() string { return groupNames[k] }

func (k Kind) rank() int {
	if i := slices.Index(kinds, k); i >= 0 {
		return i
	}
	return len(kinds)
}

type Template struct {
	ID          string
	Name        string
	Kind        Kind
	Description string
	Folder      string
	Order       int
	Body        string
	Builtin     bool
	Source      string
}

const blockKey = "template:"

func Parse(name, text string) Template {
	t := Template{Name: name, Source: text}
	body, block, deck := splitBlock(text)
	body, hint := FolderHint(body)
	t.Body, t.Folder = body, hint
	if deck {
		t.Kind = Deck
	} else {
		t.Kind = Note
	}
	for key, value := range block {
		switch key {
		case "name":
			if value != "" {
				t.Name = value
			}
		case "kind":
			t.Kind = Kind(strings.ToLower(value))
		case "description":
			t.Description = value
		case "folder":
			if folder := cleanFolder(value); folder != "" {
				t.Folder = folder
			}
		case "order":
			t.Order, _ = strconv.Atoi(value)
		}
	}
	return t
}

func splitBlock(text string) (string, map[string]string, bool) {
	lines := strings.Split(text, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return text, nil, false
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return text, nil, false
	}
	deck := false
	for _, line := range lines[1:end] {
		if strings.HasPrefix(line, "deck:") {
			deck = true
		}
	}
	start := -1
	for i := 1; i < end; i++ {
		if strings.TrimRight(lines[i], " \t") == blockKey && i+1 < end && indented(lines[i+1]) {
			start = i
			break
		}
	}
	if start < 0 {
		return text, nil, deck
	}
	stop := start + 1
	for stop < end && (indented(lines[stop]) || strings.TrimSpace(lines[stop]) == "") {
		stop++
	}
	block := map[string]string{}
	for _, line := range lines[start+1 : stop] {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		block[strings.ToLower(strings.TrimSpace(key))] = unquote(strings.TrimSpace(value))
	}
	lines = slices.Delete(lines, start, stop)
	if end -= stop - start; end == 1 {
		lines = lines[2:]
	}
	return strings.Join(lines, "\n"), block, deck
}

func indented(line string) bool {
	return strings.TrimSpace(line) != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t"))
}

func unquote(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

func cleanFolder(value string) string {
	folder := strings.Trim(strings.Trim(strings.TrimSpace(value), `"'`), "/")
	if slices.Contains(strings.Split(folder, "/"), "..") {
		return ""
	}
	return folder
}

func FolderHint(text string) (string, string) {
	lines := strings.Split(text, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return text, ""
	}
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" {
			return text, ""
		}
		value, ok := strings.CutPrefix(trimmed, "folder:")
		if !ok {
			continue
		}
		folder := cleanFolder(value)
		lines = slices.Delete(lines, i, i+1)
		if strings.TrimSpace(lines[1]) == "---" {
			lines = lines[2:]
		}
		return strings.Join(lines, "\n"), folder
	}
	return text, ""
}

//go:embed files
var files embed.FS

var builtins = load()

func load() []Template {
	var out []Template
	_ = fs.WalkDir(files, "files", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(file) != ".md" {
			return err
		}
		data, err := files.ReadFile(file)
		if err != nil {
			return err
		}
		id := strings.TrimSuffix(strings.TrimPrefix(file, "files/"), ".md")
		t := Parse(path.Base(id), string(data))
		t.ID, t.Builtin = id, true
		out = append(out, t)
		return nil
	})
	Sort(out)
	return out
}

func Sort(list []Template) {
	slices.SortStableFunc(list, func(a, b Template) int {
		return cmp.Or(a.Kind.rank()-b.Kind.rank(), boolRank(a.Builtin)-boolRank(b.Builtin), a.Order-b.Order, cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

func Builtins() []Template { return slices.Clone(builtins) }

func Builtin(id string) (Template, bool) {
	for _, t := range builtins {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

func OfKind(list []Template, kind Kind) []Template {
	var out []Template
	for _, t := range list {
		if t.Kind == kind {
			out = append(out, t)
		}
	}
	return out
}

func Merge(user, builtin []Template) []Template {
	taken := map[string]bool{}
	for _, t := range user {
		taken[strings.ToLower(t.Name)] = true
	}
	out := slices.Clone(user)
	for _, t := range builtin {
		if !taken[strings.ToLower(t.Name)] {
			out = append(out, t)
		}
	}
	Sort(out)
	return out
}
