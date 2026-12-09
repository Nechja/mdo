package slide

import "mdoffice/internal/icons"

type Glyphs struct {
	Horizontal, Vertical                       string
	TopLeft, TopRight, BottomLeft, BottomRight string
	TeeDown, TeeUp, TeeRight, TeeLeft, Cross   string
	RoundTopLeft, RoundTopRight                string
	RoundBottomLeft, RoundBottomRight          string
	Bar, Rule, Underline, Progress             string
	SubBullet, DeepBullet, Unchecked           string
	Separator                                  string
	Blocks                                     bool
}

var unicodeGlyphs = Glyphs{
	Horizontal: "─", Vertical: "│",
	TopLeft: "┌", TopRight: "┐", BottomLeft: "└", BottomRight: "┘",
	TeeDown: "┬", TeeUp: "┴", TeeRight: "├", TeeLeft: "┤", Cross: "┼",
	RoundTopLeft: "╭", RoundTopRight: "╮", RoundBottomLeft: "╰", RoundBottomRight: "╯",
	Bar: "▌", Rule: "─", Underline: "━", Progress: "━",
	SubBullet: "◦", DeepBullet: "▪", Unchecked: "☐",
	Separator: "·",
	Blocks:    true,
}

var asciiGlyphs = Glyphs{
	Horizontal: "-", Vertical: "|",
	TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+",
	TeeDown: "+", TeeUp: "+", TeeRight: "+", TeeLeft: "+", Cross: "+",
	RoundTopLeft: "+", RoundTopRight: "+", RoundBottomLeft: "+", RoundBottomRight: "+",
	Bar: "|", Rule: "-", Underline: "=", Progress: "=",
	SubBullet: "-", DeepBullet: "+", Unchecked: "[ ]",
	Separator: "-",
}

func GlyphsFor(set icons.Set) Glyphs {
	if set.Kind() == icons.KindASCII {
		return asciiGlyphs
	}
	return unicodeGlyphs
}
