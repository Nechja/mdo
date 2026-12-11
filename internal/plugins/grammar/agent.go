package grammar

import (
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	AgentCommand = "grammar.connect-agent"
	agentWidth   = 76
	agentChrome  = 7
	agentLabelW  = 8
)

type agentField int

const (
	agentFolder agentField = iota
	agentWrite
	agentClientField
	agentButtons
	agentFieldCount
)

type agentDialog struct {
	p        *Plugin
	handle   plugin.OverlayHandle
	folder   *widget.Input
	write    bool
	client   agentClient
	field    agentField
	buttons  widget.Buttons
	copied   bool
	choosing bool
	hovered  agentClient
	goos     string
	checked  agentFolderCheck
}

type agentFolderCheck struct {
	typed, root, problem string
	code, done           bool
}

func (p *Plugin) openAgent() {
	d := &agentDialog{p: p, folder: widget.NewInput(), goos: runtime.GOOS}
	if root := p.h.VaultRoot(); root != "" {
		d.folder.SetValue(plugin.ShortPath(p.h, root))
	}
	d.folder.Placeholder = "~/notes"
	d.folder.OnChange = func(string) { d.copied = false }
	d.folder.OnPress = func() { d.field = agentFolder }
	d.buttons.Items = []plugin.Button{{Label: "Copy", Default: true}, {Label: "Close"}}
	d.buttons.OnPress = func(i int) {
		if i == 0 {
			d.copy()
			return
		}
		d.handle.Close()
	}
	d.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: d, Title: "Connect an AI Agent", Modal: true,
		Measure: d.measure,
	})
}

func (d *agentDialog) root() (string, string) {
	typed := strings.TrimSpace(d.folder.Value())
	if typed == "" {
		return "", "Choose a folder."
	}
	full := plugin.ExpandHome(d.p.h, typed)
	if !filepath.IsAbs(full) {
		return "", "Use a full path, such as ~/notes."
	}
	full = filepath.Clean(full)
	if info, err := d.p.h.FS().Stat(full); err != nil || !info.IsDir() {
		return "", "No such folder."
	}
	if settings.HomeLike(full, d.p.h.Getenv) {
		return "", "That is your home folder. Choose a notes folder."
	}
	return full, ""
}

func (d *agentDialog) codeProject(root string) bool {
	h := d.p.h
	if filepath.Clean(root) == filepath.Clean(h.VaultRoot()) {
		return h.CodeProject()
	}
	names := func(dir string) []string {
		infos, _ := h.FS().ReadDir(dir)
		out := make([]string, len(infos))
		for i, info := range infos {
			out[i] = info.Name()
		}
		return out
	}
	return settings.CodeProject(settings.Project{Root: root, Getenv: h.Getenv, Names: names, Files: names(root)})
}

func (d *agentDialog) check() agentFolderCheck {
	typed := d.folder.Value()
	if d.checked.done && d.checked.typed == typed {
		return d.checked
	}
	c := agentFolderCheck{typed: typed, done: true}
	c.root, c.problem = d.root()
	if c.problem == "" {
		c.code = d.codeProject(c.root)
	}
	d.checked = c
	return c
}

func (d *agentDialog) server() (agentServer, string) {
	c := d.check()
	if c.problem != "" {
		return agentServer{}, c.problem
	}
	exe := d.p.h.Executable()
	if exe == "" {
		return agentServer{}, "Cannot find the mdo program."
	}
	return agentServer{exe: exe, folder: c.root, write: d.write, code: c.code, goos: d.goos}, ""
}

func (d *agentDialog) copy() {
	s, problem := d.server()
	if problem != "" {
		d.p.h.ToastHere(plugin.ToastWarn, problem)
		return
	}
	d.p.h.CopyText(s.snippet(d.client))
	d.copied = true
}

func (d *agentDialog) complete() bool {
	before := d.folder.Value()
	options := plugin.CompleteFolder(d.p.h, before)
	if len(options) == 0 {
		return false
	}
	common := options[0]
	for _, o := range options[1:] {
		for !strings.HasPrefix(o, common) {
			common = common[:len(common)-1]
		}
	}
	for !utf8.ValidString(common) {
		common = common[:len(common)-1]
	}
	if len(common) <= len(before) || common == before+"/" {
		return false
	}
	d.folder.SetValue(common)
	d.folder.SetCursor(len(common))
	return true
}

func (d *agentDialog) step(by int) {
	d.field = (d.field + agentField(by) + agentFieldCount) % agentFieldCount
}

func (d *agentDialog) setClient(c agentClient) {
	d.client = (c + clientCount) % clientCount
	d.copied = false
}

func (d *agentDialog) toggleWrite() {
	d.write = !d.write
	d.copied = false
}

func (d *agentDialog) openChoices() {
	d.field, d.choosing, d.hovered = agentClientField, true, d.client
}

func (d *agentDialog) choose(c agentClient) {
	d.setClient(c)
	d.choosing = false
}

func (d *agentDialog) choicesKey(e plugin.KeyEvent) {
	switch e.Key {
	case "esc", "tab", "shift+tab":
		d.choosing = false
	case "up":
		d.hovered = (d.hovered + clientCount - 1) % clientCount
	case "down":
		d.hovered = (d.hovered + 1) % clientCount
	case "enter", "space":
		d.choose(d.hovered)
	}
}

func (d *agentDialog) HandleKey(e plugin.KeyEvent) bool {
	if d.choosing {
		d.choicesKey(e)
		return true
	}
	switch e.Key {
	case "esc":
		d.handle.Close()
		return true
	case "tab":
		if d.field != agentFolder || !d.complete() {
			d.step(1)
		}
		return true
	case "shift+tab":
		d.step(-1)
		return true
	case "up":
		d.step(-1)
		return true
	case "down":
		d.step(1)
		return true
	}
	switch d.field {
	case agentFolder:
		if e.Key == "enter" {
			d.copy()
			return true
		}
		d.folder.HandleKey(e)
	case agentWrite:
		switch e.Key {
		case "space", "enter":
			d.toggleWrite()
		}
	case agentClientField:
		switch e.Key {
		case "left":
			d.setClient(d.client - 1)
		case "right":
			d.setClient(d.client + 1)
		case "space", "enter":
			d.openChoices()
		}
	case agentButtons:
		d.buttons.HandleKey(e)
	}
	return true
}

func (d *agentDialog) HandleMouse(plugin.MouseEvent) bool { return false }

func (d *agentDialog) HandlePaste(text string) bool {
	if d.field != agentFolder {
		return false
	}
	return d.folder.HandlePaste(text)
}

func (d *agentDialog) CopyText(cut bool) (string, bool) {
	if d.field == agentFolder {
		return d.folder.CopyText(cut)
	}
	return "", false
}

func (d *agentDialog) body(width int) (lines, notes []string, problem string) {
	s, problem := d.server()
	if problem != "" {
		return []string{problem}, nil, problem
	}
	for _, line := range strings.Split(s.snippet(d.client), "\n") {
		lines = append(lines, widget.WrapText(line, width)...)
	}
	notes = widget.WrapText(s.note(d.client), width)
	if s.code {
		notes = append(notes, "Code project: --allow-code added.")
	}
	return lines, notes, ""
}

func (d *agentDialog) measure(maxW, maxH int) (int, int) {
	w := min(agentWidth, maxW)
	lines, notes, _ := d.body(w - 2)
	return w, min(len(lines)+len(notes)+agentChrome, maxH)
}

func (d *agentDialog) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w < 20 || h < 8 {
		return
	}
	text := c.StyleOn(theme.Text, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	active := text.With(draw.Reverse)
	pick := func(f agentField) draw.Style {
		if focused && d.field == f {
			return active
		}
		return text
	}
	click := func(y int, run func(e draw.MouseEvent)) {
		c.OnMouse(draw.Rect{Y: y, W: w, H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				run(e)
			}
		})
	}

	c.Text(1, 0, "Folder", muted)
	d.folder.Draw(c.Sub(draw.Rect{X: 1 + agentLabelW, Y: 0, W: w - 2 - agentLabelW, H: 1}), focused && d.field == agentFolder)

	mark := " "
	if d.write {
		mark = c.Icon(icons.Check)
	}
	click(1, func(draw.MouseEvent) { d.field = agentWrite; d.toggleWrite() })
	c.TextTruncated(1+agentLabelW, 1, w-2-agentLabelW, "["+mark+"] Let the agent edit notes", pick(agentWrite))

	c.Text(1, 2, "Client", muted)
	choice := c.Icon(icons.ScrollLeft) + " " + agentClientNames[d.client] + " " + c.Icon(icons.ScrollRight)
	click(2, func(draw.MouseEvent) {
		if d.choosing {
			d.choosing = false
			return
		}
		d.openChoices()
	})
	c.TextTruncated(1+agentLabelW, 2, w-2-agentLabelW, choice, pick(agentClientField))

	lines, notes, problem := d.body(w - 2)
	bottom := h - 2 - len(notes)
	y := 4
	for _, line := range lines {
		if y >= bottom || problem != "" || d.choosing {
			break
		}
		c.TextTruncated(1, y, w-2, line, text)
		y++
	}
	if problem != "" {
		st := c.Style(theme.DiagError).Over(c.Style(theme.Dialog))
		st.Underline = draw.UnderlineNone
		c.TextTruncated(1, 4, w-2, c.Icon(icons.Error)+" "+problem, st)
	}
	for i, note := range notes {
		c.TextTruncated(1, bottom+i, w-2, note, muted)
	}
	if d.choosing {
		d.drawChoices(c.Sub(draw.Rect{X: 1 + agentLabelW, Y: 3, W: min(w-2-agentLabelW, 20), H: int(clientCount)}), text)
	}
	bar := c.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1})
	d.buttons.Draw(bar, focused && d.field == agentButtons)
	if d.copied {
		c.TextTruncated(1, h-1, w-2, c.Icons().Padded(icons.Check)+"Copied", muted)
	}
}

func (d *agentDialog) drawChoices(c draw.Canvas, text draw.Style) {
	w := c.Width()
	box := c.StyleOn(theme.Text, theme.Input)
	for i := range clientCount {
		y := int(i)
		st := box
		if i == d.hovered {
			st = text.With(draw.Reverse)
		}
		c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
		mark := " "
		if i == d.client {
			mark = c.Icon(icons.Radio)
		}
		c.TextTruncated(0, y, w, " "+mark+" "+agentClientNames[i], st)
		c.OnMouse(draw.Rect{Y: y, W: w, H: 1}, func(e draw.MouseEvent) {
			switch e.Action {
			case draw.MousePress:
				if e.Button == draw.ButtonLeft {
					d.choose(i)
				}
			case draw.MouseHover:
				d.hovered = i
			}
		})
	}
}
