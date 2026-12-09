package code

import (
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/fuzzy"
)

type Candidate struct {
	Path  string
	Pos   buffer.Pos
	Text  string
	Score int
	Kind  SymbolKind
}

type DefinitionQuery struct {
	Name      string
	Qualifier string
	Origin    string
}

const (
	sameFileBonus  = 30
	sameDirBonus   = 15
	qualifierBonus = 40
	sameExtBonus   = 10
	testPenalty    = 12
)

func RankDefinitions(q DefinitionQuery, cs []Candidate) []Candidate {
	out := make([]Candidate, 0, len(cs))
	seen := map[Place]bool{}
	for _, c := range cs {
		key := Place{Path: c.Path, Pos: c.Pos}
		if c.Score <= 0 || seen[key] {
			continue
		}
		seen[key] = true
		c.Score += locality(q, c.Path)
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b Candidate) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return a.Pos.Compare(b.Pos)
	})
	return out
}

func locality(q DefinitionQuery, p string) int {
	bonus := 0
	dir := path.Dir(p)
	switch {
	case p == q.Origin && q.Qualifier == "":
		bonus += sameFileBonus
	case dir == path.Dir(q.Origin) && q.Qualifier == "":
		bonus += sameDirBonus
	}
	if q.Qualifier != "" && path.Base(dir) == q.Qualifier {
		bonus += qualifierBonus
	}
	if path.Ext(p) == path.Ext(q.Origin) {
		bonus += sameExtBonus
	}
	if IsTestFile(p) {
		bonus -= testPenalty
	}
	return bonus
}

func IsTestFile(p string) bool {
	base := path.Base(p)
	switch {
	case strings.HasSuffix(base, "_test.go"),
		strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"),
		strings.HasSuffix(base, "_test.py"),
		strings.Contains(base, ".test."), strings.Contains(base, ".spec."):
		return true
	}
	for _, seg := range strings.Split(path.Dir(p), "/") {
		if seg == "test" || seg == "tests" || seg == "__tests__" || seg == "testdata" {
			return true
		}
	}
	return false
}

func QualifierBefore(line string, start int) string {
	if start < 2 || line[start-1] != '.' {
		return ""
	}
	end := start - 1
	s := end
	for s > 0 && isASCIIIdent(line[s-1]) {
		s--
	}
	if s == end {
		return ""
	}
	return line[s:end]
}

func isASCIIIdent(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

type RankedSymbol struct {
	Symbol    Symbol
	Score     int
	Positions []int
}

func RankSymbols(query string, symbols []Symbol, limit int) []RankedSymbol {
	if query == "" {
		n := min(len(symbols), max(limit, 0))
		if limit <= 0 {
			n = len(symbols)
		}
		out := make([]RankedSymbol, n)
		for i := range out {
			out[i] = RankedSymbol{Symbol: symbols[i]}
		}
		return out
	}
	results := fuzzy.RankFunc(query, len(symbols), func(i int) string { return symbols[i].Name }, 0)
	out := make([]RankedSymbol, 0, len(results))
	for _, r := range results {
		s := symbols[r.Index]
		score := r.Score + kindWeight(s.Kind)
		if strings.EqualFold(s.Name, query) {
			score += exactNameBonus
		}
		if IsTestFile(s.Path) {
			score -= testPenalty
		}
		out = append(out, RankedSymbol{Symbol: s, Score: score, Positions: r.Positions})
	}
	slices.SortStableFunc(out, func(a, b RankedSymbol) int { return b.Score - a.Score })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

const exactNameBonus = 50

func kindWeight(k SymbolKind) int {
	switch k {
	case SymbolType, SymbolStruct, SymbolInterface, SymbolClass, SymbolEnum:
		return 8
	case SymbolFunction, SymbolMethod:
		return 6
	case SymbolConstant, SymbolVariable, SymbolMacro, SymbolModule:
		return 3
	}
	return 0
}
