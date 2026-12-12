package editor

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type Config struct {
	TabWidth             int
	Wrap                 bool
	WrapColumn           int
	LineNumbers          bool
	HighlightCurrentLine bool
	ShowWhitespace       bool
	ScrollSpeed          int
	ScrollOff            int
	CursorShape          draw.CursorShape
	IndentGuides         bool
	StickyScroll         bool
	GutterExtra          int
}

func DefaultConfig() Config {
	return Config{
		TabWidth:             4,
		Wrap:                 true,
		LineNumbers:          true,
		HighlightCurrentLine: true,
		ScrollSpeed:          3,
		ScrollOff:            3,
		CursorShape:          draw.CursorBar,
		GutterExtra:          1,
	}
}

type Hooks struct {
	Decorate    func(line int) plugin.LineDecorations
	Click       func(pos buffer.Pos, e draw.MouseEvent, tags []any) bool
	ContextMenu func(pos buffer.Pos, e draw.MouseEvent, tags []any)
	Hover       func(pos buffer.Pos, onText bool, e draw.MouseEvent)
	MiddleClick func(pos buffer.Pos)
	GutterClick func(line int, marks []plugin.GutterMark, e draw.MouseEvent) bool
	Folds       func() []plugin.FoldRange
}
