package code

import (
	"context"
	"errors"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/plugin"
)

const (
	startTimeout    = 30 * time.Second
	requestTimeout  = 4 * time.Second
	coldRequestWait = 12 * time.Second
	changeDebounce  = 300 * time.Millisecond
	shutdownTimeout = 2 * time.Second
	quitTimeout     = 1500 * time.Millisecond
	statusSegmentID = "code.server"
	maxRootClimb    = 40
)

type serverState int

const (
	serverStarting serverState = iota
	serverReady
	serverFailed
)

type client struct {
	key     string
	root    string
	spec    cc.ServerSpec
	server  cc.LanguageServer
	state   serverState
	err     string
	opened  map[string]int
	waiting []func(*client)
	started time.Time
	pending map[string]func()
	dirty   map[string]*cc.DirtyLines
	cancel  context.CancelFunc
	booted  chan struct{}
	diagSeq diagOrder
}

type diagOrder map[string]uint64

func (o diagOrder) fresh(file string, n uint64) bool {
	if last, ok := o[file]; ok && n <= last {
		return false
	}
	o[file] = n
	return true
}

type clients struct {
	p        *Plugin
	byKey    map[string]*client
	diags    map[string][]cc.Diagnostic
	revision uint64
	roots    map[string]string
	hover    hoverCache
	quitting atomic.Bool
	halted   map[string]bool
	trust    trust
}

type hoverCache struct {
	docID   int
	version uint64
	at      buffer.Range
	text    string
	pending bool
}

func newClients(p *Plugin) *clients {
	return &clients{p: p, byKey: map[string]*client{}, diags: map[string][]cc.Diagnostic{}, roots: map[string]string{}}
}

func (p *Plugin) registerLanguageServers() {
	l := p.lsp
	p.h.AddDocumentListener(l.documentEvent)
	p.h.AddQuitHook(l.quit)
	p.h.AddDeactivateHook(l.deactivate)
	p.h.AddCommand(plugin.Command{
		ID: "code.restart-server", Title: "Restart Language Server", Category: "Tools",
		Enabled: p.codeActive, Run: l.restartActive,
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.stop-servers", Title: "Stop Language Servers", Category: "Tools",
		Enabled: func() bool { return len(l.byKey) > 0 }, Run: l.stopAll,
	})
	p.h.AddMenuItems(plugin.MenuTools, 30, p.developerItem("code.restart-server"), p.developerItem("code.stop-servers"))
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID: statusSegmentID, Side: plugin.SideRight, Priority: plugin.StatusPrioritySyntax + 1, Shrinkable: true,
		Text: l.statusText, OnClick: l.statusClicked,
	})
}

func (l *clients) spec(lang string) (cc.ServerSpec, string, bool) {
	key, ok := serverKey(lang)
	if !ok || !l.p.boolOption(optionServers, true) {
		return cc.ServerSpec{}, "", false
	}
	override := l.p.textOption(key)
	switch {
	case strings.EqualFold(override, "off"):
		return cc.ServerSpec{}, "", false
	case override != "":
		fields := strings.Fields(override)
		return cc.ServerSpec{Language: lang, Name: path.Base(fields[0]), Command: fields[0], Args: fields[1:]}, key, true
	}
	if l.p.servers == nil {
		return cc.ServerSpec{}, "", false
	}
	spec, ok := l.p.servers.Find(lang)
	return spec, key, ok
}

var rootMarkers = map[string][]string{
	"server_go":         {"go.work", "go.mod"},
	"server_rust":       {"Cargo.toml"},
	"server_python":     {"pyproject.toml", "setup.py", "setup.cfg", "requirements.txt", "Pipfile"},
	"server_typescript": {"tsconfig.json", "jsconfig.json", "package.json"},
	"server_c":          {"compile_commands.json", "compile_flags.txt", "CMakeLists.txt", "meson.build"},
}

func isRootMarker(name string) bool {
	for _, markers := range rootMarkers {
		for _, m := range markers {
			if m == name {
				return true
			}
		}
	}
	return false
}

func (l *clients) rootFor(key, file string) (string, bool) {
	dir := path.Dir(file)
	cacheKey := key + "\x00" + dir
	if root, ok := l.roots[cacheKey]; ok {
		return root, root != ""
	}
	fsys := l.p.h.FS()
	found := ""
	for d, i := dir, 0; i < maxRootClimb; i++ {
		for _, m := range rootMarkers[key] {
			if _, err := fsys.Stat(path.Join(d, m)); err == nil {
				found = d
				break
			}
		}
		if found != "" {
			break
		}
		parent := path.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	l.roots[cacheKey] = found
	return found, found != ""
}

func (l *clients) clientFor(d plugin.Document) *client {
	if !isCode(d) || d.Path() == "" {
		return nil
	}
	_, key, ok := l.spec(d.Markdown().Language())
	if !ok {
		return nil
	}
	root, _ := l.rootFor(key, d.Path())
	if root == "" {
		root = l.p.h.VaultRoot()
	}
	return l.byKey[key+"\x00"+root]
}

func (l *clients) ensure(d plugin.Document, eager bool, then func(*client)) {
	if !isCode(d) || d.Path() == "" {
		then(nil)
		return
	}
	lang := d.Markdown().Language()
	spec, key, ok := l.spec(lang)
	if !ok {
		then(nil)
		return
	}
	root, marked := l.rootFor(key, d.Path())
	if eager && !marked {
		then(nil)
		return
	}
	if root == "" {
		root = l.p.h.VaultRoot()
	}
	id := key + "\x00" + root
	if l.halted[id] {
		then(nil)
		return
	}
	if !l.trusted(root) {
		l.askTrust(root, false)
		then(nil)
		return
	}
	c := l.byKey[id]
	if c == nil {
		c = &client{key: key, root: root, spec: spec, opened: map[string]int{}, pending: map[string]func(){}}
		l.byKey[id] = c
		l.start(c)
	}
	switch c.state {
	case serverReady:
		l.open(c, d)
		then(c)
	case serverStarting:
		c.waiting = append(c.waiting, func(c *client) {
			if c != nil {
				l.open(c, d)
			}
			then(c)
		})
	default:
		then(nil)
	}
}

func (l *clients) start(c *client) {
	h := l.p.h
	c.state, c.started, c.err = serverStarting, time.Now(), ""
	c.diagSeq = diagOrder{}
	var seq atomic.Uint64
	events := cc.ServerEvents{
		Diagnostics: func(file string, diags []cc.Diagnostic) {
			n := seq.Add(1)
			h.Post(func() { l.publish(c, file, n, diags) })
		},
		Exited: func(err error) {
			h.Post(func() { l.exited(c, err) })
		},
	}
	spec, root := c.spec, c.root
	servers := l.p.servers
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	c.cancel, c.booted = cancel, make(chan struct{})
	booted, quitting := c.booted, &l.quitting
	h.Go(func() any {
		defer close(booted)
		defer cancel()
		if servers == nil {
			return startResult{err: errNoServers}
		}
		s, err := servers.Start(ctx, spec, root, events)
		if err != nil {
			return startResult{err: err}
		}
		if quitting.Load() {
			shutdown(s)
			return startResult{err: errQuitting}
		}
		return startResult{server: s, err: err}
	}, func(result any) {
		r := result.(startResult)
		l.started(c, r)
	})
	h.Redraw()
}

type startResult struct {
	server cc.LanguageServer
	err    error
}

type constError string

func (e constError) Error() string { return string(e) }

const (
	errNoServers = constError("no language server support")
	errQuitting  = constError("quitting")
)

func shutdown(s cc.LanguageServer) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	s.Shutdown(ctx)
}

func (c *client) release() {
	waiting := c.waiting
	c.waiting = nil
	for _, fn := range waiting {
		fn(nil)
	}
}

func (l *clients) started(c *client, r startResult) {
	if l.byKey[c.key+"\x00"+c.root] != c {
		if r.server != nil {
			go shutdown(r.server)
		}
		c.release()
		return
	}
	waiting := c.waiting
	c.waiting = nil
	if r.err == nil && c.state == serverFailed {
		r.err = constError(c.err)
		go shutdown(r.server)
	}
	if r.err != nil {
		c.state, c.err = serverFailed, plugin.ErrorReason(r.err)
		l.p.h.SetStatusMessage(c.spec.Name + " did not start: " + c.err + " — using text search")
		for _, fn := range waiting {
			fn(nil)
		}
		return
	}
	c.server, c.state = r.server, serverReady
	for _, d := range l.p.h.Documents() {
		if l.clientFor(d) == c {
			l.open(c, d)
		}
	}
	for _, fn := range waiting {
		fn(c)
	}
	l.p.h.Redraw()
}

func (l *clients) exited(c *client, err error) {
	if c.state == serverFailed {
		return
	}
	c.state = serverFailed
	c.err = "stopped"
	if err != nil {
		c.err = plugin.ErrorReason(err)
		l.p.h.SetStatusMessage(c.spec.Name + " stopped: " + c.err + " — using text search")
	}
	for file := range l.diags {
		if c.opened[file] > 0 {
			delete(l.diags, file)
		}
	}
	c.opened = map[string]int{}
	l.revision++
	c.release()
	l.p.h.Redraw()
}

func (l *clients) open(c *client, d plugin.Document) {
	if c.server == nil || d.Path() == "" {
		return
	}
	if _, ok := c.opened[d.Path()]; ok {
		return
	}
	c.opened[d.Path()] = 1
	delete(c.dirty, d.Path())
	c.server.Open(d.Path(), d.Markdown().Language(), d.Buffer().Lines(), 1)
}

func (l *clients) documentEvent(e plugin.DocumentEvent) {
	d := e.Doc
	switch e.Kind {
	case plugin.DocumentOpened, plugin.DocumentActivated:
		if isCode(d) && d.Path() != "" {
			l.ensure(d, true, func(*client) {})
		}
	case plugin.DocumentChanged:
		if c := l.clientFor(d); c != nil && c.server != nil {
			if _, ok := c.opened[d.Path()]; ok {
				if c.dirty == nil {
					c.dirty = map[string]*cc.DirtyLines{}
				}
				dl := c.dirty[d.Path()]
				if dl == nil {
					dl = &cc.DirtyLines{}
					c.dirty[d.Path()] = dl
				}
				dl.Add(e.Change.FirstLine, e.Change.OldLastLine, e.Change.NewLastLine)
				l.changeSoon(c, d)
			}
		}
		l.hover = hoverCache{}
	case plugin.DocumentClosed:
		for _, c := range l.byKey {
			if _, ok := c.opened[d.Path()]; ok && c.server != nil {
				delete(c.opened, d.Path())
				c.server.Close(d.Path())
			}
		}
		if len(l.diags[d.Path()]) > 0 {
			delete(l.diags, d.Path())
			l.revision++
		}
	case plugin.DocumentSaved:
		if isRootMarker(path.Base(d.Path())) {
			l.roots = map[string]string{}
		}
	case plugin.DocumentRenamed:
		l.roots = map[string]string{}
		for _, c := range l.byKey {
			for file := range c.opened {
				if c.server != nil && !l.isOpen(file) {
					delete(c.opened, file)
					c.server.Close(file)
				}
			}
		}
		for file := range l.diags {
			if !l.isOpen(file) {
				delete(l.diags, file)
				l.revision++
			}
		}
		if isCode(d) {
			l.ensure(d, true, func(*client) {})
		}
	}
}

func (l *clients) isOpen(file string) bool {
	for _, d := range l.p.h.Documents() {
		if d.Path() == file {
			return true
		}
	}
	return false
}

func (l *clients) changeSoon(c *client, d plugin.Document) {
	file := d.Path()
	if trigger, ok := c.pending[file]; ok {
		trigger()
		return
	}
	trigger := l.p.h.Debounce(changeDebounce, func() { l.flush(c, file) })
	c.pending[file] = trigger
	trigger()
}

func (l *clients) flush(c *client, file string) {
	if c.server == nil || c.state != serverReady {
		return
	}
	version, ok := c.opened[file]
	if !ok {
		return
	}
	for _, d := range l.p.h.Documents() {
		if d.Path() == file {
			edit := cc.LineEdit{Whole: true, Lines: d.Buffer().Lines()}
			if dl := c.dirty[file]; dl != nil && dl.Pending() {
				b := d.Buffer()
				edit = dl.Take(b.LineCount(), b.Line)
			}
			version++
			c.opened[file] = version
			c.server.Change(file, edit, version)
			return
		}
	}
}

func (l *clients) flushAll(c *client) {
	for file := range c.opened {
		l.flush(c, file)
	}
}

type locationsFunc func(ctx context.Context, s cc.LanguageServer, file string, pos buffer.Pos) ([]cc.Location, error)

func (l *clients) locations(q symbolQuery, ask locationsFunc, done func([]cc.Location, bool)) {
	asked := time.Now()
	l.ensure(q.doc, false, func(c *client) {
		if c == nil || c.server == nil {
			done(nil, false)
			return
		}
		l.flushAll(c)
		wait := requestTimeout
		if time.Since(asked) > time.Second || time.Since(c.started) < coldRequestWait {
			wait = coldRequestWait
		}
		server, file, pos := c.server, q.path, q.pos
		plugin.Async(l.p.h, func() ([]cc.Location, error) {
			ctx, cancel := context.WithTimeout(context.Background(), wait)
			defer cancel()
			return ask(ctx, server, file, pos)
		}, func(locs []cc.Location, err error) {
			if err != nil {
				l.p.h.SetStatusMessage(c.spec.Name + ": " + serverProblem(err) + " — using text search")
				done(nil, false)
				return
			}
			done(locs, true)
		})
	})
}

func (l *clients) definition(q symbolQuery, done func([]cc.Location, bool)) {
	l.locations(q, func(ctx context.Context, s cc.LanguageServer, file string, pos buffer.Pos) ([]cc.Location, error) {
		return s.Definition(ctx, file, pos)
	}, done)
}

func (l *clients) references(q symbolQuery, done func([]cc.Location, bool)) {
	l.locations(q, func(ctx context.Context, s cc.LanguageServer, file string, pos buffer.Pos) ([]cc.Location, error) {
		return s.References(ctx, file, pos)
	}, done)
}

func (l *clients) publish(c *client, file string, n uint64, diags []cc.Diagnostic) {
	if l.byKey[c.key+"\x00"+c.root] != c || c.state != serverReady || !c.diagSeq.fresh(file, n) {
		return
	}
	if len(diags) == 0 {
		delete(l.diags, file)
	} else {
		l.diags[file] = diags
		l.p.attachProblems()
	}
	l.revision++
	l.p.h.Redraw()
}

func (l *clients) restartActive() {
	d := l.p.activeCode()
	if d == nil {
		return
	}
	if c := l.clientFor(d); c != nil {
		l.stop(c)
	}
	l.halted = map[string]bool{}
	l.roots = map[string]string{}
	l.ensure(d, false, func(*client) {})
}

func (l *clients) stop(c *client) {
	delete(l.byKey, c.key+"\x00"+c.root)
	for file := range l.diags {
		if _, ok := c.opened[file]; ok {
			delete(l.diags, file)
		}
	}
	l.revision++
	c.state = serverFailed
	if c.cancel != nil {
		c.cancel()
	}
	c.release()
	if s := c.server; s != nil {
		go shutdown(s)
	}
}

func (l *clients) quit(done func()) {
	l.quitting.Store(true)
	var servers []cc.LanguageServer
	var booting []chan struct{}
	for k, c := range l.byKey {
		if c.server != nil {
			servers = append(servers, c.server)
		} else if c.state == serverStarting && c.booted != nil {
			c.cancel()
			booting = append(booting, c.booted)
		}
		c.state = serverFailed
		c.release()
		delete(l.byKey, k)
	}
	if len(servers) == 0 && len(booting) == 0 {
		done()
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), quitTimeout)
		defer cancel()
		var wg sync.WaitGroup
		for _, s := range servers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.Shutdown(ctx)
			}()
		}
		wg.Wait()
		for _, b := range booting {
			select {
			case <-b:
			case <-ctx.Done():
			}
		}
		l.p.h.Post(done)
	}()
}

func (l *clients) deactivate() {
	for _, c := range l.byKey {
		l.stop(c)
	}
}

func (l *clients) stopAll() {
	if l.halted == nil {
		l.halted = map[string]bool{}
	}
	for id, c := range l.byKey {
		l.halted[id] = true
		l.stop(c)
	}
	l.p.h.SetStatusMessage("Language servers stopped")
}

func (l *clients) statusText() string {
	c := l.clientFor(l.p.activeCode())
	if c == nil {
		if root, spec, ok := l.activeRoot(); ok && !l.trusted(root) {
			return spec.Name + " untrusted"
		}
		return ""
	}
	switch c.state {
	case serverStarting:
		return c.spec.Name + " starting…"
	case serverFailed:
		return c.spec.Name + " off"
	}
	return c.spec.Name
}

func (l *clients) statusClicked() {
	c := l.clientFor(l.p.activeCode())
	if c == nil {
		if root, _, ok := l.activeRoot(); ok && !l.trusted(root) {
			l.askTrust(root, true)
		}
		return
	}
	text := c.spec.Name + " is running for " + l.p.rel(c.root)
	switch c.state {
	case serverStarting:
		text = c.spec.Name + " is starting"
	case serverFailed:
		text = c.spec.Name + " is not running: " + c.err + ". Tools › Restart Language Server tries again."
	}
	if c.root == l.p.h.VaultRoot() && c.state == serverReady {
		text = c.spec.Name + " is running for this project"
	}
	l.p.h.SetStatusMessage(text)
}

const (
	hoverWait     = 2 * time.Second
	hoverMaxLines = 200
)

func (l *clients) hoverAt(d plugin.Document, pos buffer.Pos) ([]string, buffer.Range, bool) {
	line := d.Buffer().Line(pos.Line)
	start, end, ok := cc.IdentifierAt(line, pos.Col)
	if !ok {
		return nil, buffer.Range{}, false
	}
	at := buffer.Range{Start: buffer.Pos{Line: pos.Line, Col: start}, End: buffer.Pos{Line: pos.Line, Col: end}}
	version := d.Buffer().Version()
	hc := l.hover
	if hc.docID == d.ID() && hc.version == version && hc.at == at {
		if hc.text == "" {
			return nil, at, false
		}
		return hoverLines(hc.text), at, true
	}
	c := l.clientFor(d)
	if c == nil || c.state != serverReady || c.server == nil {
		return nil, at, false
	}
	l.hover = hoverCache{docID: d.ID(), version: version, at: at, pending: true}
	l.flushAll(c)
	server, file, asked := c.server, d.Path(), time.Now()
	plugin.Async(l.p.h, func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), hoverWait)
		defer cancel()
		return server.Hover(ctx, file, pos)
	}, func(text string, err error) {
		if l.hover.docID != d.ID() || l.hover.version != version || l.hover.at != at {
			return
		}
		l.hover.pending, l.hover.text = false, strings.TrimSpace(text)
		if err != nil || l.hover.text == "" || time.Since(asked) > hoverWait || l.p.h.ActiveDocument() != d {
			return
		}
		if h, ok := l.p.hover(d, pos); ok {
			l.p.h.ShowHover(d, pos, h)
		}
	})
	return nil, at, false
}

func hoverLines(text string) []string {
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > hoverMaxLines {
		lines = append(lines[:hoverMaxLines], "…")
	}
	return lines
}

func serverProblem(err error) string {
	text := plugin.ErrorReason(err)
	if rest, ok := strings.CutPrefix(text, "language server error "); ok {
		if _, msg, found := strings.Cut(rest, ": "); found {
			text = msg
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "it took too long to answer"
	case strings.Contains(text, "no identifier found"):
		return "no name under the cursor"
	case strings.Contains(text, "builtin"):
		if _, name, ok := strings.Cut(text, `"`); ok {
			if name, _, ok = strings.Cut(name, `"`); ok {
				return name + " is built into the language, so it has no references here"
			}
		}
		return "that name is built into the language"
	}
	return text
}
