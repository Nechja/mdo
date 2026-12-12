package grammar

import (
	"context"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	setupWidth   = 78
	setupHeight  = 11
	sampleText   = "She dont like apples."
	spinnerSpeed = 120
	currentHint  = "current"
	agentHint    = "F2 AI agent"
)

type setupPage int

const (
	pageBackend setupPage = iota
	pageServer
	pageModel
	pageTest
)

type choiceKind int

const (
	choiceServer choiceKind = iota
	choiceCustom
	choiceRules
	choiceOff
	choiceHeader
)

type backendChoice struct {
	kind   choiceKind
	target ports.GrammarProbeTarget
	server ports.GrammarServer
	alive  bool
}

type serverField int

const (
	fieldURL serverField = iota
	fieldKey
	fieldButtons
	fieldCount
)

type setup struct {
	p      *Plugin
	handle plugin.OverlayHandle
	page   setupPage
	seq    int
	busy   func()

	choices   *widget.List
	entries   []backendChoice
	targets   []ports.GrammarProbeTarget
	servers   []ports.GrammarServer
	detecting bool
	offered   int

	url           *widget.Input
	key           *widget.Input
	field         serverField
	serverButtons widget.Buttons
	serverProblem string
	fromCustom    bool

	serverName   string
	baseURL      string
	apiKey       string
	model        string
	filter       *widget.Input
	models       *widget.List
	available    []string
	sizes        map[string]string
	shown        []string
	loading      bool
	modelProblem string
	notice       string
	direct       bool

	testButtons widget.Buttons
	testing     bool
	asking      bool
	tested      bool
	testOK      bool
	testMessage string
}

func (p *Plugin) openSetup() { p.newSetup().detect() }

func (p *Plugin) offerOtherModels(problem string) {
	s := p.newSetup()
	s.notice, s.fromCustom, s.direct = problem, true, true
	s.connect()
}

func (p *Plugin) newSetup() *setup {
	s := &setup{
		p: p, choices: widget.NewList(), url: widget.NewInput(), key: widget.NewInput(),
		filter: widget.NewInput(), models: widget.NewList(), targets: p.probeTargets(),
	}
	cfg := p.h.Settings().Grammar
	s.url.Placeholder = "http://my-server:11434"
	s.url.SetValue(cfg.BaseURL)
	s.key.SetValue(cfg.APIKey)
	s.url.OnPress = func() { s.field = fieldURL }
	s.filter.Placeholder = "Filter, or type a model name"
	s.filter.OnChange = func(string) { s.notice = ""; s.showModels() }
	s.choices.AcceptOnClick = true
	s.choices.OnAccept = s.choose
	s.models.AcceptOnClick = true
	s.models.OnAccept = s.pickModel
	s.serverButtons.Items = []plugin.Button{{Label: "Back"}, {Label: "Connect", Default: true}}
	s.serverButtons.SetFocused(1)
	s.serverButtons.OnPress = func(i int) {
		if i == 0 {
			s.back()
			return
		}
		s.connect()
	}
	s.testButtons.Items = []plugin.Button{{Label: "Back"}, {Label: "Test Connection"}, {Label: "Save", Default: true}}
	s.testButtons.OnPress = s.pressTestButton
	s.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: s, Title: "Writing help (AI)", Modal: true,
		Measure: func(maxW, maxH int) (int, int) { return min(setupWidth, maxW), min(setupHeight, maxH) },
		OnClose: s.release,
	})
	return s
}

func (s *setup) release() {
	s.seq++
	s.idle()
}

func (s *setup) working(label string) int {
	s.idle()
	s.busy = s.p.h.Busy(label)
	s.seq++
	return s.seq
}

func (s *setup) idle() {
	if s.busy != nil {
		s.busy()
		s.busy = nil
	}
}

func (s *setup) stale(seq int) bool { return seq != s.seq || !s.handle.Open() }

func (s *setup) detect() {
	seq := s.working("Looking for local model servers")
	s.detecting = true
	s.showChoices()
	targets := s.targets
	s.p.h.Go(func() any {
		if s.p.port == nil {
			return []ports.GrammarServer(nil)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		return s.p.port.Detect(ctx, targets)
	}, func(result any) {
		if s.stale(seq) {
			return
		}
		s.idle()
		s.detecting = false
		s.servers, _ = result.([]ports.GrammarServer)
		s.showChoices()
	})
}

func sameServer(a, b string) bool {
	return serverRoot(a) == serverRoot(b)
}

func serverRoot(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base != "" && !strings.Contains(base, "://") {
		base = "http://" + base
	}
	return strings.TrimSuffix(base, "/v1")
}

func (s *setup) showChoices() {
	cfg := s.p.h.Settings().Grammar
	provider := effectiveProvider(cfg)
	s.entries = s.entries[:0]
	rows := []widget.Row{{Label: s.serversHeading(), Header: true}}
	s.entries = append(s.entries, backendChoice{kind: choiceHeader})
	matched := false
	for _, target := range s.targets {
		choice := backendChoice{kind: choiceServer, target: target}
		row := widget.Row{Label: target.Name, Detail: "not running", Disabled: true}
		if s.detecting {
			row.Detail = s.label("looking…")
		}
		for _, server := range s.servers {
			if server.Name != target.Name {
				continue
			}
			choice.server, choice.alive = server, true
			row.Detail, row.Disabled = s.label(hostOf(server.BaseURL)+" · "+plural(len(server.Models), "model")), false
			if provider == settings.GrammarOpenAI && sameServer(server.BaseURL, cfg.BaseURL) {
				row.Hint, matched = currentHint, true
			}
		}
		s.entries = append(s.entries, choice)
		rows = append(rows, row)
	}
	custom := widget.Row{Label: s.label("Custom server…"), Detail: "another computer, port or API key"}
	if provider == settings.GrammarOpenAI && !matched {
		custom.Hint = currentHint
	}
	rules := widget.Row{Label: "Built-in rules", Detail: "offline, instant, basic"}
	if provider == settings.GrammarRules {
		rules.Hint = currentHint
	}
	off := widget.Row{Label: "Turn off", Detail: "no grammar checking"}
	if provider == settings.GrammarOff {
		off.Hint = currentHint
	}
	s.entries = append(s.entries, backendChoice{kind: choiceHeader}, backendChoice{kind: choiceCustom}, backendChoice{kind: choiceRules}, backendChoice{kind: choiceOff})
	rows = append(rows, widget.Row{Label: "Other", Header: true}, custom, rules, off)
	alignLabels(rows)
	selected := s.choices.Selected()
	untouched := selected == s.offered
	s.choices.SetRows(rows)
	if untouched || selected < 0 || selected >= len(rows) || rows[selected].Disabled || rows[selected].Header {
		selected = s.preferredChoice()
		s.offered = selected
	}
	s.choices.SetSelected(selected)
}

func alignLabels(rows []widget.Row) {
	width := 0
	for _, row := range rows {
		if !row.Header {
			width = max(width, draw.TextWidth(row.Label))
		}
	}
	for i := range rows {
		if !rows[i].Header {
			rows[i].Label += strings.Repeat(" ", width-draw.TextWidth(rows[i].Label))
		}
	}
}

func (s *setup) preferredChoice() int {
	rows := s.choices.Rows()
	usable := func(i int) bool { return i < len(rows) && !rows[i].Disabled && !rows[i].Header }
	for i, row := range rows {
		if row.Hint == currentHint && usable(i) && s.entries[i].kind != choiceOff {
			return i
		}
	}
	for i, e := range s.entries {
		if e.kind == choiceServer && usable(i) {
			return i
		}
	}
	for i, e := range s.entries {
		if e.kind == choiceRules {
			return i
		}
	}
	return 0
}

func (s *setup) choose(index int) {
	if index < 0 || index >= len(s.entries) {
		return
	}
	choice := s.entries[index]
	switch choice.kind {
	case choiceRules:
		s.p.update(func(g *settings.Grammar) { g.Enabled, g.Provider = true, settings.GrammarRules })
		s.p.h.Toast(plugin.ToastSuccess, "Grammar checks use the built-in rules")
		s.handle.Close()
	case choiceOff:
		s.p.update(func(g *settings.Grammar) { g.Enabled = false })
		s.p.h.Toast(plugin.ToastInfo, "Grammar checking is off")
		s.handle.Close()
	case choiceCustom:
		s.fromCustom, s.page, s.field, s.serverProblem = true, pageServer, fieldURL, ""
	case choiceServer:
		if !choice.alive {
			return
		}
		s.fromCustom = false
		s.serverName, s.baseURL, s.apiKey = choice.server.Name, choice.server.BaseURL, ""
		if s.serverName == configuredServer {
			s.serverName, s.apiKey = hostOf(choice.server.BaseURL), s.p.h.Settings().Grammar.APIKey
		}
		s.offerModels(choice.server.Models)
	}
}

func (s *setup) offerModels(models []ports.GrammarModel) {
	s.page, s.loading, s.modelProblem = pageModel, false, ""
	s.available, s.sizes = nil, map[string]string{}
	for _, m := range models {
		s.available = append(s.available, m.ID)
		s.sizes[m.ID] = m.Size
	}
	s.filter.Clear()
	s.showModels()
	if best := preferredModel(models, s.p.h.Settings().Grammar.Model); best >= 0 {
		for i, m := range s.shown {
			if m == models[best].ID {
				s.models.SetSelected(i)
			}
		}
	}
}

func (s *setup) showModels() {
	query := strings.TrimSpace(s.filter.Value())
	s.shown = s.shown[:0]
	var rows []widget.Row
	exact := false
	for _, r := range fuzzy.Rank(query, s.available) {
		name := s.available[r.Index]
		exact = exact || name == query
		s.shown = append(s.shown, name)
		rows = append(rows, widget.Row{Label: name, Detail: s.sizes[name], Positions: r.Positions})
	}
	if query != "" && !exact {
		s.shown = append(s.shown, query)
		rows = append(rows, widget.Row{Label: "Use “" + query + "”", Detail: "typed name"})
	}
	s.models.EmptyText = "No models on this server — type a model name"
	s.models.SetRows(rows)
	s.models.SetSelected(0)
}

func (s *setup) connect() {
	base := strings.TrimSpace(s.url.Value())
	if s.p.port == nil {
		s.serverProblem = "Grammar backend unavailable"
		return
	}
	checker, err := s.p.port.NewModel(ports.GrammarModelConfig{BaseURL: base, APIKey: s.key.Value(), Timeout: s.p.h.Settings().Grammar.Timeout()})
	if base == "" || err != nil {
		s.serverProblem = "Enter a server URL such as http://my-server:11434"
		s.field = fieldURL
		return
	}
	s.serverProblem = ""
	s.serverName, s.baseURL, s.apiKey = hostOf(checker.BaseURL()), checker.BaseURL(), s.key.Value()
	s.page, s.loading, s.modelProblem = pageModel, true, ""
	s.available = nil
	s.filter.Clear()
	s.showModels()
	seq := s.working("Listing models on " + s.serverName)
	plugin.Async(s.p.h, func() ([]ports.GrammarModel, error) {
		return checker.Models(context.Background())
	}, func(models []ports.GrammarModel, err error) {
		if s.stale(seq) {
			return
		}
		s.idle()
		s.loading = false
		if err != nil {
			s.modelProblem = err.Error()
			return
		}
		s.offerModels(models)
	})
}

func (s *setup) pickModel(index int) {
	if index < 0 || index >= len(s.shown) {
		return
	}
	s.model = s.shown[index]
	s.page, s.tested, s.testOK, s.testMessage = pageTest, false, false, ""
	s.testButtons.SetFocused(1)
	s.test()
}

func (s *setup) candidate() settings.Grammar {
	cfg := s.p.h.Settings().Grammar
	cfg.Enabled, cfg.Provider = true, settings.GrammarOpenAI
	cfg.BaseURL, cfg.Model, cfg.APIKey = s.baseURL, s.model, s.apiKey
	return cfg
}

func (s *setup) test() {
	checker, err := s.p.newModelChecker(s.candidate())
	if err != nil {
		s.tested, s.testOK, s.testMessage = true, false, err.Error()
		return
	}
	host := hostOf(checker.BaseURL())
	if isLoopback(checker.BaseURL()) || s.p.hostConfirmed(host) {
		s.sendSample(checker)
		return
	}
	s.asking = true
	s.p.h.Confirm(plugin.ConfirmOptions{
		Title: "Send Text to Another Computer?",
		Message: "Testing sends the sample sentence “" + sampleText + "” to\n" + checker.BaseURL() +
			"\nfor the model " + s.model + ". Notes will be sent there too.",
		Buttons: []plugin.Button{{Label: "Send", Default: true}, {Label: "Cancel"}},
		OnChoice: func(choice int) {
			s.asking = false
			if !s.handle.Open() || s.page != pageTest {
				return
			}
			if choice != 0 {
				s.tested, s.testOK, s.testMessage = true, false, "Not tested: nothing was sent to "+host+"."
				s.testButtons.SetFocused(1)
				return
			}
			s.p.rememberHost(host)
			s.sendSample(checker)
		},
	})
}

func (s *setup) sendSample(checker ports.ModelGrammarChecker) {
	seq := s.working("Testing " + checker.Name())
	s.testing = true
	plugin.Async(s.p.h, func() (int, error) {
		ctx := context.Background()
		if err := checker.Ping(ctx); err != nil {
			return 0, err
		}
		issues, err := checker.Check(ctx, sampleText)
		return len(issues), err
	}, func(found int, err error) {
		if s.stale(seq) {
			return
		}
		s.idle()
		s.testing, s.tested, s.testOK = false, true, err == nil
		if err != nil {
			s.testMessage = err.Error()
			s.testButtons.SetFocused(1)
			return
		}
		s.testMessage = "Connected. The model checked a sample sentence and reported " + plural(found, "issue") + "."
		s.testButtons.SetFocused(2)
	})
}

func (s *setup) pressTestButton(index int) {
	switch index {
	case 0:
		s.back()
	case 1:
		if !s.testing && !s.asking {
			s.test()
		}
	case 2:
		s.save()
	}
}

func (s *setup) save() {
	cfg := s.candidate()
	s.p.update(func(g *settings.Grammar) { *g = cfg })
	s.p.h.Toast(plugin.ToastSuccess, "Grammar checks use "+cfg.Model+" on "+hostOf(cfg.BaseURL)+" · "+s.p.h.CommandKeys(CheckCommand)+" checks")
	s.handle.Close()
}

func (s *setup) back() {
	s.seq++
	s.idle()
	s.loading, s.testing, s.asking = false, false, false
	switch s.page {
	case pageBackend:
		s.handle.Close()
	case pageServer:
		s.page = pageBackend
	case pageModel:
		if s.direct {
			s.handle.Close()
			return
		}
		s.page = pageBackend
		if s.fromCustom {
			s.page = pageServer
		}
	case pageTest:
		s.page = pageModel
	}
}

func (s *setup) Cancel() { s.back() }

func (s *setup) HandleKey(e plugin.KeyEvent) bool {
	if e.Key == "esc" {
		s.back()
		return true
	}
	switch s.page {
	case pageBackend:
		if e.Key == "f2" {
			s.openAgent()
			return true
		}
		if e.Key == "f5" || e.Text == "r" || e.Text == "R" {
			if !s.detecting {
				s.detect()
			}
			return true
		}
		s.choices.HandleKey(e)
	case pageServer:
		s.serverKey(e)
	case pageModel:
		s.modelKey(e)
	case pageTest:
		s.testButtons.HandleKey(e)
	}
	return true
}

func (s *setup) serverKey(e plugin.KeyEvent) {
	switch e.Key {
	case "tab", "down":
		s.field = (s.field + 1) % fieldCount
		return
	case "shift+tab", "up":
		s.field = (s.field + fieldCount - 1) % fieldCount
		return
	}
	switch s.field {
	case fieldURL, fieldKey:
		if e.Key == "enter" {
			s.connect()
			return
		}
		s.serverProblem = ""
		s.serverInput().HandleKey(e)
	default:
		s.serverButtons.HandleKey(e)
	}
}

func (s *setup) serverInput() *widget.Input {
	if s.field == fieldKey {
		return s.key
	}
	return s.url
}

func (s *setup) modelKey(e plugin.KeyEvent) {
	switch e.Key {
	case "f5":
		if s.fromCustom && !s.loading {
			s.connect()
		}
	case "up", "down", "pgup", "pgdown":
		s.models.HandleKey(e)
	case "enter":
		if !s.loading {
			s.models.HandleKey(e)
		}
	default:
		s.filter.HandleKey(e)
	}
}

func (s *setup) HandleMouse(plugin.MouseEvent) bool { return false }

func (s *setup) HandlePaste(text string) bool {
	switch {
	case s.page == pageServer && s.field != fieldButtons:
		return s.serverInput().HandlePaste(text)
	case s.page == pageModel:
		return s.filter.HandlePaste(text)
	}
	return false
}

func (s *setup) spinner() string {
	return s.p.h.Icons().SpinnerFrame(int(time.Now().UnixMilli() / spinnerSpeed))
}

func (s *setup) Draw(c draw.Canvas, focused bool) {
	if c.Width() < 12 || c.Height() < 4 {
		return
	}
	switch s.page {
	case pageBackend:
		s.drawBackend(c, focused)
	case pageServer:
		s.drawServer(c, focused)
	case pageModel:
		s.drawModel(c, focused)
	case pageTest:
		s.drawTest(c, focused)
	}
}

func (s *setup) heading(c draw.Canvas, text string) {
	c.TextTruncated(1, 0, c.Width()-2, text, c.StyleOn(theme.Text, theme.Dialog).With(draw.Bold))
}

func (s *setup) label(text string) string { return s.p.h.Icons().Label(text) }

func (s *setup) footer(c draw.Canvas, text string) {
	c.TextTruncated(1, c.Height()-1, c.Width()-2, c.Icons().Label(text), c.StyleOn(theme.TextMuted, theme.Dialog))
}

func (s *setup) drawBackend(c draw.Canvas, focused bool) {
	w, h := c.Size()
	s.choices.Draw(c.Sub(draw.Rect{W: w, H: h - 1}), focused)
	if s.detecting {
		s.footer(c, s.spinner()+" Scanning for local servers…")
		return
	}
	lead := plural(len(s.servers), s.serverNoun()) + " found · Enter select · F5 rescan · "
	s.footer(c, lead+agentHint+" · Esc close")
	x := 1 + draw.TextWidth(c.Icons().Label(lead))
	c.OnMouse(draw.Rect{X: x, Y: h - 1, W: draw.TextWidth(agentHint), H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			s.openAgent()
		}
	})
}

func (s *setup) openAgent() {
	s.handle.Close()
	s.p.openAgent()
}

func (s *setup) drawServer(c draw.Canvas, focused bool) {
	w, h := c.Size()
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	s.heading(c, "Custom server")
	c.TextTruncated(1, 1, w-2, "Server URL (/v1 added if missing)", muted)
	s.url.Draw(c.Sub(draw.Rect{X: 1, Y: 2, W: w - 2, H: 1}), focused && s.field == fieldURL)
	c.TextTruncated(1, 3, w-2, "API key (optional)", muted)
	s.drawSecret(c.Sub(draw.Rect{X: 1, Y: 4, W: w - 2, H: 1}), focused && s.field == fieldKey)
	note, st := s.serverNote(), muted
	if s.serverProblem != "" {
		note, st = s.serverProblem, c.Style(theme.DiagError).Over(c.Style(theme.Dialog))
		st.Underline = draw.UnderlineNone
	}
	for i, line := range widget.WrapText(note, w-2) {
		if 5+i < h-1 {
			c.TextTruncated(1, 5+i, w-2, line, st)
		}
	}
	s.serverButtons.Draw(c.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1}), focused && s.field == fieldButtons)
}

func (s *setup) serverNote() string {
	base := strings.TrimSpace(s.url.Value())
	switch {
	case base == "":
		return ""
	case isLoopback(base):
		return "Local: text stays on this machine."
	}
	return "Remote: text sent to " + hostOf(base) + "."
}

func (s *setup) drawSecret(c draw.Canvas, focused bool) {
	base := c.Style(theme.Input)
	c.Fill(c.Bounds(), base)
	c.OnMouse(c.Bounds(), func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			s.field = fieldKey
			s.key.SetCursor(len(s.key.Value()))
		}
	})
	value := s.key.Value()
	if value == "" {
		c.TextTruncated(0, 0, c.Width(), "none", c.Style(theme.InputPlaceholder))
	}
	bullet := c.Icon(icons.Bullet)
	count := buffer.GraphemeCount(value)
	visible := min(count, max(0, c.Width()-1))
	c.Text(0, 0, strings.Repeat(bullet, visible), base)
	if focused {
		c.ShowCursor(min(buffer.ColToGrapheme(value, s.key.Cursor()), visible), 0, draw.CursorBar)
	}
}

func (s *setup) drawModel(c draw.Canvas, focused bool) {
	w, h := c.Size()
	s.heading(c, "Model on "+s.serverName)
	prefix := c.Icon(icons.Search) + " "
	s.filter.Prefix = prefix
	s.filter.Draw(c.Sub(draw.Rect{X: 1, Y: 1, W: w - 2, H: 1}), focused)
	body := draw.Rect{Y: 2, W: w, H: h - 3}
	switch {
	case s.loading:
		c.TextTruncated(1, 2, w-2, c.Icons().Label(s.spinner()+" Asking "+s.serverName+" for its models…"), c.StyleOn(theme.TextMuted, theme.Dialog))
		s.footer(c, "Esc back")
	case s.modelProblem != "":
		s.drawProblem(c.Sub(body), s.modelProblem, true)
		s.footer(c, "F5 retry · type a model name and press Enter · Esc back")
	case s.notice != "":
		s.models.Draw(c.Sub(body), focused)
		st := c.Style(theme.DiagError).Over(c.Style(theme.Dialog))
		st.Underline = draw.UnderlineNone
		c.TextTruncated(1, c.Height()-1, c.Width()-2, c.Icon(icons.Error)+" "+s.notice+" · pick one", st)
	default:
		s.models.Draw(c.Sub(body), focused)
		s.footer(c, plural(len(s.available), "model")+" · Enter select · Esc back")
	}
}

func (s *setup) drawProblem(c draw.Canvas, text string, offerTyped bool) {
	st := c.Style(theme.DiagError).Over(c.Style(theme.Dialog))
	st.Underline = draw.UnderlineNone
	lines := widget.WrapText(c.Icon(icons.Error)+" "+text, c.Width()-2)
	for y, line := range lines {
		if y < c.Height() {
			c.TextTruncated(1, y, c.Width()-2, line, st)
		}
	}
	if query := strings.TrimSpace(s.filter.Value()); offerTyped && query != "" && len(lines) < c.Height() {
		c.TextTruncated(1, len(lines), c.Width()-2, "Enter uses “"+query+"”", c.StyleOn(theme.TextMuted, theme.Dialog))
	}
}

func (s *setup) drawTest(c draw.Canvas, focused bool) {
	w, h := c.Size()
	text := c.StyleOn(theme.Text, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	s.heading(c, "Test and save")
	c.Text(1, 1, "Server", muted)
	c.TextTruncated(9, 1, w-10, s.baseURL, text)
	c.Text(1, 2, "Model", muted)
	c.TextTruncated(9, 2, w-10, s.model, text)
	c.Text(1, 3, "Privacy", muted)
	c.TextTruncated(9, 3, w-10, s.privacyNote(), text)
	area := c.Sub(draw.Rect{Y: 5, W: w, H: max(0, h-7)})
	switch {
	case s.asking:
		area.TextTruncated(1, 0, w-2, "Waiting for confirmation…", muted)
	case s.testing:
		area.TextTruncated(1, 0, w-2, c.Icons().Label(s.spinner()+" Testing…"), muted)
	case s.tested && s.testOK:
		for y, line := range widget.WrapText(c.Icon(icons.Success)+" "+s.testMessage, w-2) {
			if y < area.Height() {
				area.TextTruncated(1, y, w-2, line, text)
			}
		}
	case s.tested:
		s.drawProblem(area, s.testMessage, false)
	}
	s.testButtons.Draw(c.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1}), focused)
}

func (s *setup) privacyNote() string {
	if isLoopback(s.baseURL) {
		return "Local data only."
	}
	return "text is sent to " + hostOf(s.baseURL)
}

func (s *setup) allLocal() bool {
	for _, target := range s.targets {
		if !isLoopback(target.BaseURL) {
			return false
		}
	}
	return true
}

func (s *setup) serversHeading() string {
	if s.allLocal() {
		return "Local servers"
	}
	return "Servers"
}

func (s *setup) serverNoun() string {
	if s.allLocal() {
		return "local server"
	}
	return "server"
}
