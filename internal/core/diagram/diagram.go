package diagram

import (
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/layout"
	"mdoffice/internal/core/diagram/mermaid"
	"mdoffice/internal/core/diagram/render"
	"mdoffice/internal/core/diagram/svg"
)

type Options struct {
	Compact bool
}

const (
	cheapItems = 40
	cheapSteps = 300
)

func Cheap(body []string) bool {
	d := mermaid.Parse(body)
	switch {
	case d.TooLarge():
		return true
	case d.Sequence != nil:
		return len(d.Sequence.Steps)+len(d.Sequence.Participants) <= cheapSteps
	case d.Pie != nil:
		return true
	}
	return len(d.Nodes)+len(d.Edges) <= cheapItems
}

func Draw(body []string, o Options) (*graph.Diagram, *graph.Scene) {
	d := mermaid.Parse(body)
	return d, layout.Layout(d, layout.Options{Compact: o.Compact})
}

func Text(body []string, ascii bool) []string {
	_, scene := Draw(body, Options{})
	return render.Lines(scene, render.Options{ASCII: ascii})
}

type SVGOptions struct {
	Title   string
	Dark    bool
	CSS     bool
	Palette *svg.Palette
}

func SVG(body []string, o SVGOptions) string {
	d, scene := Draw(body, Options{})
	palette := svg.LightPalette()
	switch {
	case o.Palette != nil:
		palette = *o.Palette
	case o.CSS:
		palette = svg.CSSPalette()
	case o.Dark:
		palette = svg.DarkPalette()
	}
	title := o.Title
	if title == "" {
		title = d.Title
	}
	if title == "" {
		title = "Diagram: " + d.Kind.String()
	}
	return svg.Render(scene, svg.Options{Title: title, Palette: palette})
}
