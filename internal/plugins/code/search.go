package code

import (
	"strings"
	"sync/atomic"
	"time"

	cc "mdoffice/internal/core/code"
	"mdoffice/internal/plugin"
)

const (
	searchDebounce   = 150 * time.Millisecond
	searchHitLimit   = 20_000
	searchFileBytes  = 4 << 20
	searchBatchEvery = 40 * time.Millisecond
)

type searchJob struct {
	seq      int64
	stop     atomic.Bool
	started  time.Time
	next     int
	held     map[int]searchBatch
	finished bool
	limited  bool
}

func (j *searchJob) arrive(b searchBatch) []searchBatch {
	if j.held == nil {
		j.held = map[int]searchBatch{}
	}
	j.held[b.n] = b
	var ready []searchBatch
	for {
		next, ok := j.held[j.next]
		if !ok {
			return ready
		}
		delete(j.held, j.next)
		j.next++
		ready = append(ready, next)
		if next.last {
			j.finished, j.limited = true, next.limited
		}
	}
}

type navState struct {
	searchSeq  int64
	job        *searchJob
	searchSoon func()
	defSeq     int
	refSeq     int
	tracker    tracker
}

func (p *Plugin) registerSearch() {
	p.nav.searchSoon = p.h.Debounce(searchDebounce, p.searchNow)
	p.h.AddCommand(plugin.Command{
		ID: "code.find-in-project", Title: "Find in Project…", Category: "Search",
		Keys:     []string{"alt+shift+f", "ctrl+shift+f"},
		Keywords: []string{"grep", "ripgrep", "find in files", "search in files", "search everywhere"},
		Enabled:  p.projectSearchWanted, Run: p.openSearch,
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.search-project", Title: "Project Files…", Category: "Search", Run: p.openSearch,
	})
	p.h.AddMenuItems(plugin.MenuEdit, 40, plugin.MenuItem{Command: "code.search-project", Title: "Search Project Files…", Visible: p.codeProject})
}

func (p *Plugin) projectSearchWanted() bool {
	return p.codeActive() || p.h.ActiveDocument() == nil && p.codeProject()
}

func (p *Plugin) searchSoon() { p.nav.searchSoon() }

func (p *Plugin) openSearch() {
	r := p.results
	seed := ""
	if d := p.h.ActiveDocument(); d != nil {
		b := d.Buffer()
		if sel := b.Selection().Range(); !sel.Empty() && sel.Start.Line == sel.End.Line {
			seed = b.Line(sel.Start.Line)[sel.Start.Col:sel.End.Col]
		} else if r.input.Value() == "" || r.mode != modeSearch {
			line := b.Line(b.Cursor().Line)
			if s, e, ok := cc.IdentifierAt(line, b.Cursor().Col); ok {
				seed = line[s:e]
			}
		}
	}
	if r.mode != modeSearch {
		r.mode = modeSearch
		r.list.reset()
		r.status, r.problem = "", ""
	}
	if seed != "" && seed != r.input.Value() {
		r.input.SetValue(seed)
		p.searchNow()
	}
	r.input.SelectAll()
	p.showResults()
}

func (p *Plugin) cancelSearch() {
	if p.nav.job != nil {
		p.nav.job.stop.Store(true)
		p.nav.job = nil
	}
}

func (p *Plugin) searchNow() {
	r := p.results
	if r.mode != modeSearch {
		return
	}
	p.cancelSearch()
	r.list.reset()
	r.problem, r.status, r.running = "", "", false
	pattern := r.input.Value()
	if pattern == "" {
		return
	}
	m, err := cc.CompileSearch(pattern, r.opts)
	if err != nil {
		r.problem = "Invalid regular expression: " + strings.TrimPrefix(err.Error(), "error parsing regexp: ")
		return
	}
	p.nav.searchSeq++
	job := &searchJob{seq: p.nav.searchSeq, started: time.Now()}
	p.nav.job = job
	r.running = true
	contextLines := p.intOption(optionContext, 1)
	buffers := p.openBuffers()
	readFile := p.h.FS().ReadFile
	p.index.with(func(files []string) {
		if job.stop.Load() {
			return
		}
		p.h.Go(func() any {
			p.scanFiles(job, m, files, buffers, readFile, contextLines)
			return nil
		}, func(any) {})
	})
}

type searchBatch struct {
	groups  []fileGroup
	n       int
	last    bool
	limited bool
}

func (p *Plugin) scanFiles(job *searchJob, m *cc.Matcher, files []string, buffers map[string][]string, readFile func(string) ([]byte, error), contextLines int) {
	var batch searchBatch
	last := time.Now()
	hits, sent := 0, 0
	flush := func(done bool) {
		b := batch
		b.n, b.last, b.limited = sent, done, hits >= searchHitLimit
		sent++
		batch = searchBatch{}
		p.h.Post(func() { p.acceptSearch(job, b) })
		last = time.Now()
	}
	for _, file := range files {
		if job.stop.Load() {
			return
		}
		var text string
		if lines, ok := buffers[file]; ok {
			text = strings.Join(lines, "\n")
		} else {
			data, err := readFile(file)
			if err != nil || len(data) > searchFileBytes || cc.LooksBinary(data) {
				continue
			}
			text = string(data)
		}
		found := cc.SearchText(m, []byte(text), contextLines, searchHitLimit-hits)
		if len(found) > 0 {
			batch.groups = append(batch.groups, groupOf(file, found))
			hits += len(found)
		}
		if hits >= searchHitLimit {
			break
		}
		if time.Since(last) > searchBatchEvery && len(batch.groups) > 0 {
			flush(false)
		}
	}
	flush(true)
}

func groupOf(file string, hits []cc.Hit) fileGroup {
	g := fileGroup{path: file, before: map[int]string{}, after: map[int]string{}}
	for _, h := range hits {
		g.matches = append(g.matches, match{line: h.Line, text: h.Text, ranges: h.Ranges})
		for i, t := range h.Before {
			g.before[h.Line-len(h.Before)+i] = t
		}
		for i, t := range h.After {
			g.after[h.Line+1+i] = t
		}
	}
	return g
}

func (p *Plugin) acceptSearch(job *searchJob, b searchBatch) {
	r := p.results
	if p.nav.job != job || r.mode != modeSearch {
		return
	}
	for _, ready := range job.arrive(b) {
		r.list.add(ready.groups...)
	}
	if r.list.selected < 0 && r.list.total > 0 {
		r.list.selected = r.list.firstHit()
	}
	r.status = plural(r.list.total, "result") + " in " + plural(len(r.list.groups), "file")
	if r.list.total == 0 {
		r.status = "No results"
	}
	if job.finished {
		r.running = false
		p.nav.job = nil
		if job.limited {
			r.status += " · stopped at " + itoa(searchHitLimit) + "; refine the search"
		}
		if p.index.truncated {
			r.status += " · project too large, some files were not indexed"
		}
	}
	p.h.Redraw()
}
