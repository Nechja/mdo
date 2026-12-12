package images

import (
	"regexp"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	figureCommand    = ID + ".insert-figure"
	crossRefCommand  = ID + ".insert-cross-reference"
	figureLabelStart = "fig:"
)

var figureLine = regexp.MustCompile(`^ {0,3}!\[([^\]]*)\]\(([^)]*)\)\{#(fig:[\p{L}\p{N}_.:\-]+)\}[ \t]*$`)

type figureRequest struct {
	caption string
	label   string
}

func (p *Plugin) registerFigures() {
	p.h.AddCommand(plugin.Command{
		ID: figureCommand, Title: "Insert Figure…", Category: category, Scope: plugin.ScopeEditor,
		Keywords: []string{"figure", "caption", "numbered picture", "abbildung", "bildunterschrift", "figura", "leyenda", "légende", "figuur"},
		Enabled:  func() bool { return p.writable() != nil },
		Run:      p.insertFigure,
	})
	p.h.AddCommand(plugin.Command{
		ID: crossRefCommand, Title: "Insert Cross-Reference…", Category: category, Scope: plugin.ScopeEditor,
		Keywords: []string{"cross reference", "cross-reference", "refer to figure", "see figure", "querverweis", "verweis", "referencia cruzada", "renvoi"},
		Enabled:  func() bool { return p.writable() != nil },
		Run:      p.insertCrossReference,
	})
	p.h.AddMenuItems(plugin.MenuInsert, 21,
		plugin.MenuItem{Command: figureCommand, Title: "Figure…"},
		plugin.MenuItem{Command: crossRefCommand, Title: "Cross-Reference…"},
	)
}

type figureEntry struct {
	label   string
	caption string
}

func figuresIn(b *buffer.Buffer) []figureEntry {
	var out []figureEntry
	for i := 0; i < b.LineCount(); i++ {
		if m := figureLine.FindStringSubmatch(b.Line(i)); m != nil {
			out = append(out, figureEntry{label: m[3], caption: m[1]})
		}
	}
	return out
}

func figureLabel(caption string, taken []figureEntry) string {
	words := strings.Fields(mdlink.Slug(caption))
	base := strings.Join(words[:min(len(words), 4)], "-")
	if base == "" {
		base = "figure"
	}
	base = strings.Trim(strings.ReplaceAll(base, "--", "-"), "-")
	label := figureLabelStart + base
	for n := 2; ; n++ {
		used := false
		for _, f := range taken {
			used = used || f.label == label
		}
		if !used {
			return label
		}
		label = figureLabelStart + base + "-" + strconv.Itoa(n)
	}
}

func (p *Plugin) insertFigure() {
	d := p.writable()
	if d == nil {
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Insert Figure", Label: "Caption; exports number it (Figure 1, Abbildung 1…) and Insert Cross-Reference… can point at it",
		Validate: func(value string) string {
			if strings.ContainsAny(value, "[]\n") {
				return "A caption can't hold square brackets"
			}
			return ""
		},
		OnAccept: func(value string) {
			caption := strings.TrimSpace(value)
			p.figure = &figureRequest{caption: caption, label: figureLabel(caption, figuresIn(d.Buffer()))}
			p.insertImage()
		},
	})
}

func (p *Plugin) figureLink(dest, alt string) string {
	f := p.figure
	if f == nil {
		return "![" + alt + "](" + dest + ")"
	}
	caption := f.caption
	if caption == "" {
		caption = alt
	}
	return "![" + caption + "](" + dest + "){#" + f.label + "}"
}

func figureSpacing(b *buffer.Buffer, r buffer.Range) (before, after string) {
	line := b.Line(r.Start.Line)
	if strings.TrimSpace(line[:r.Start.Col]) != "" {
		before = "\n\n"
	} else if r.Start.Line > 0 && strings.TrimSpace(b.Line(r.Start.Line-1)) != "" {
		before = "\n"
	}
	rest := b.Line(r.End.Line)[r.End.Col:]
	switch {
	case strings.TrimSpace(rest) != "":
		after = "\n\n"
	case r.End.Line+1 < b.LineCount() && strings.TrimSpace(b.Line(r.End.Line+1)) != "":
		after = "\n"
	}
	return before, after
}

func (p *Plugin) insertCrossReference() {
	d := p.writable()
	if d == nil {
		return
	}
	found := figuresIn(d.Buffer())
	if len(found) == 0 {
		p.h.Toast(plugin.ToastInfo, "No labelled figures in this note yet · Insert Figure… adds one")
		return
	}
	items := make([]plugin.PickItem, len(found))
	for i, f := range found {
		items[i] = plugin.PickItem{Label: f.caption, Detail: f.label, FilterText: f.caption + " " + f.label, Icon: icons.Image, HasIcon: true, Data: f.label}
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Insert Cross-Reference", Placeholder: "Pick the figure to refer to; exports write its number",
		Items: items,
		OnAccept: func(item plugin.PickItem) {
			b := d.Buffer()
			r := b.Selection().Range()
			text := "[@" + item.Data.(string) + "]"
			if err := d.Apply([]buffer.Edit{{Range: r, Text: text}}); err != nil {
				p.h.Toast(plugin.ToastError, "Insert the cross-reference: "+err.Error())
				return
			}
			end := buffer.Pos{Line: r.Start.Line, Col: r.Start.Col + len(text)}
			b.SetSelection(buffer.Selection{Anchor: end, Head: end})
			p.h.RevealPosition(d, end)
			p.h.FocusEditor()
		},
	})
}
