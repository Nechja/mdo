package mermaid

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

type Span struct{ Start, End int }

func (s Span) Empty() bool { return s.End <= s.Start }

type StatementKind int

const (
	StmtOther StatementKind = iota
	StmtHeader
	StmtChain
	StmtSubgraph
	StmtEnd
	StmtDirection
	StmtClassDef
	StmtClass
	StmtStyle
	StmtLinkStyle
	StmtClick
	StmtPin
	StmtState
	StmtDescription
	StmtNote
	StmtNoteEnd
	StmtComment
)

type Ref struct {
	ID     string
	Span   Span
	IDSpan Span
	Shape  Span
	Token  string
}

func (r Ref) HasShape() bool { return !r.Shape.Empty() }

type Link struct {
	Span   Span
	Stroke graph.Stroke
	Head   graph.Head
	Tail   graph.Head
	Length int
	Label  string
	Edges  []int
}

type Statement struct {
	Line    int
	Span    Span
	Kind    StatementKind
	Groups  [][]Ref
	Links   []Link
	Group   string
	Targets []string
	Parent  string
	Depth   int
	Label   Span
}

type EdgeSite struct {
	Statement int
	Link      int
	From, To  int
}

type Source struct {
	Kind       graph.Kind
	Header     int
	Direction  Span
	Statements []Statement
	Edges      []EdgeSite
}

func (s *Source) add(st Statement) int {
	s.Statements = append(s.Statements, st)
	return len(s.Statements) - 1
}

const pinPrefix = "%% mdo:"

func parsePin(line string) (id string, at graph.Point, ok bool) {
	text := strings.TrimSpace(line)
	if !strings.HasPrefix(text, pinPrefix) {
		return "", graph.Point{}, false
	}
	fields := strings.Fields(text[len(pinPrefix):])
	if len(fields) != 4 || fields[0] != "pos" {
		return "", graph.Point{}, false
	}
	x, errX := strconv.Atoi(fields[2])
	y, errY := strconv.Atoi(fields[3])
	if errX != nil || errY != nil || x < -100000 || x > 100000 || y < -100000 || y > 100000 {
		return "", graph.Point{}, false
	}
	return fields[1], graph.Point{X: x, Y: y}, true
}

func PinLine(id string, at graph.Point) string {
	return pinPrefix + " pos " + id + " " + strconv.Itoa(at.X) + " " + strconv.Itoa(at.Y)
}
