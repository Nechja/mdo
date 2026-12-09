package proofing

import (
	"sort"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

type Kind int

const (
	Spelling Kind = iota
	Grammar
	Code
)

func (k Kind) Label() string {
	switch k {
	case Grammar:
		return "Grammar"
	case Code:
		return "Code"
	}
	return "Spelling"
}

type Problem struct {
	Kind       Kind
	Range      buffer.Range
	Excerpt    string
	Message    string
	Suggestion string
	HasFix     bool

	source Source
}

func (p Problem) Touches(pos buffer.Pos) bool {
	return p.Range.Start.Compare(pos) <= 0 && pos.Compare(p.Range.End) <= 0
}

type Source interface {
	Kind() Kind
	Problems(d plugin.Document) []Problem
	Actions(d plugin.Document, p Problem) []plugin.MenuItem
	Fix(d plugin.Document, p Problem) bool
	Dismiss(d plugin.Document, p Problem)
	Revision() uint64
}

type DictionarySource interface {
	AddToDictionary(d plugin.Document, p Problem) bool
}

func (p Problem) removes() bool { return p.HasFix && p.Suggestion == "" && p.Kind != Spelling }

func sortProblems(problems []Problem) {
	sort.SliceStable(problems, func(i, j int) bool {
		if c := problems[i].Range.Start.Compare(problems[j].Range.Start); c != 0 {
			return c < 0
		}
		return problems[i].Kind < problems[j].Kind
	})
}

func Replace(d plugin.Document, r buffer.Range, text string) error {
	return d.Apply([]buffer.Edit{{Range: r, Text: text}})
}

func visited(problems []Problem, selection buffer.Range, kind Kind) int {
	found := -1
	for i, p := range problems {
		if p.Range != selection {
			continue
		}
		if p.Kind == kind {
			return i
		}
		if found < 0 {
			found = i
		}
	}
	return found
}

func Following(problems []Problem, selection buffer.Range, kind Kind) (index int, wrapped bool) {
	if len(problems) == 0 {
		return -1, false
	}
	if j := visited(problems, selection, kind); j >= 0 {
		return (j + 1) % len(problems), j+1 == len(problems) && len(problems) > 1
	}
	for i, p := range problems {
		if p.Range.Start.Compare(selection.End) >= 0 && p.Range != selection {
			return i, false
		}
	}
	return 0, len(problems) > 1
}

func Preceding(problems []Problem, selection buffer.Range, kind Kind) (index int, wrapped bool) {
	if len(problems) == 0 {
		return -1, false
	}
	if j := visited(problems, selection, kind); j >= 0 {
		return (j - 1 + len(problems)) % len(problems), j == 0 && len(problems) > 1
	}
	for i := len(problems) - 1; i >= 0; i-- {
		if problems[i].Range.Start.Compare(selection.Start) < 0 {
			return i, false
		}
	}
	return len(problems) - 1, len(problems) > 1
}
