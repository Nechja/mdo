package pixels

import (
	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/icons"
)

type tool int

const (
	toolPencil tool = iota
	toolEraser
	toolLine
	toolRectangle
	toolEllipse
	toolFill
	toolPicker
	toolSelect
	toolPan
	toolCount
)

type toolSpec struct {
	id   string
	name string
	key  string
	icon icons.Name
}

var toolSpecs = [toolCount]toolSpec{
	toolPencil:    {"pencil", "Pencil", "p", icons.ToolPencil},
	toolEraser:    {"eraser", "Eraser", "e", icons.ToolEraser},
	toolLine:      {"line", "Line", "l", icons.ToolLine},
	toolRectangle: {"rectangle", "Rectangle", "r", icons.ToolRectangle},
	toolEllipse:   {"ellipse", "Ellipse", "o", icons.ToolEllipse},
	toolFill:      {"fill", "Fill", "f", icons.ToolFill},
	toolPicker:    {"picker", "Picker", "i", icons.ToolPicker},
	toolSelect:    {"select", "Select", "s", icons.ToolSelect},
	toolPan:       {"pan", "Pan", "h", icons.ToolPan},
}

func toolGlyph(set icons.Set, t tool) string { return set.Glyph(toolSpecs[t].icon) }

func (t tool) paints() bool { return t == toolPencil || t == toolEraser }

func (t tool) shape() (px.ShapeKind, bool) {
	switch t {
	case toolLine:
		return px.LineShape, true
	case toolRectangle:
		return px.RectangleShape, true
	case toolEllipse:
		return px.EllipseShape, true
	}
	return 0, false
}

func (t tool) usesBrush() bool {
	_, shape := t.shape()
	return t.paints() || shape
}

var zoomLevels = []int{1, 2, 4, 6, 8, 10, 12, 14, 16}

func nextZoom(zoom, direction int) int {
	for i, level := range zoomLevels {
		if level != zoom {
			continue
		}
		return zoomLevels[max(0, min(len(zoomLevels)-1, i+direction))]
	}
	return 2
}

func fitZoom(width, height, columns, rows int) int {
	best := 1
	for _, level := range zoomLevels {
		neededColumns, neededRows := px.ZoomedSize(width, height, level)
		if neededColumns <= columns && neededRows <= rows {
			best = level
		}
	}
	return best
}

func openingZoom(width, height, columns, rows int) int {
	zoom := fitZoom(width, height, columns, rows)
	if neededColumns, neededRows := px.ZoomedSize(width, height, zoom); neededColumns > columns || neededRows > rows {
		return 2
	}
	return zoom
}

func sign(v int) int {
	if v < 0 {
		return -1
	}
	return 1
}

func unit(v int) int {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}

func absolute(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func constrain(t tool, from, to px.Point) px.Point {
	dx, dy := to.X-from.X, to.Y-from.Y
	adx, ady := absolute(dx), absolute(dy)
	side := max(adx, ady)
	if t == toolLine {
		switch {
		case adx >= 2*ady:
			return px.Point{X: to.X, Y: from.Y}
		case ady >= 2*adx:
			return px.Point{X: from.X, Y: to.Y}
		}
	}
	return px.Point{X: from.X + sign(dx)*side, Y: from.Y + sign(dy)*side}
}

func settleAxis(origin, size, visible int) int {
	if size <= visible {
		return -((visible - size) / 2)
	}
	return max(0, min(origin, size-visible))
}
