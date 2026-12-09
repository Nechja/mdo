package testplugin

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

const (
	grammarCheckTime = 400 * time.Millisecond
	debounceTime     = 300 * time.Millisecond
	timerDelay       = 150 * time.Millisecond
)

type grammarIssue struct {
	line, start, end int
}

type grammarState struct {
	docID   int
	version uint64
	issues  []grammarIssue
	checked bool
}

func (p *Plugin) registerAsync() {
	p.documentCommand("grammar-check", "Check Grammar Slowly", p.checkGrammar)
	p.command("post-from-goroutine", "Post From a Goroutine", p.postFromGoroutine)
	p.command("post-order", "Post Many Times From a Goroutine", p.postInOrder)
	p.command("tea-command", "Run a Bubble Tea Command", p.runTeaCommand)
	p.command("timers", "Start a Timer and Cancel Another", p.startTimers)
	countChanges := p.h.Debounce(debounceTime, func() { p.counters.debounceRuns++ })
	p.h.AddDocumentListener(func(e plugin.DocumentEvent) {
		if e.Kind == plugin.DocumentChanged {
			countChanges()
		}
	})
}

func repeatedWords(lines []string) []grammarIssue {
	var issues []grammarIssue
	for i, line := range lines {
		for _, start := range wordStarts(line, repeatedWordPair) {
			issues = append(issues, grammarIssue{line: i, start: start, end: start + len(repeatedWordPair)})
		}
	}
	return issues
}

func (p *Plugin) checkGrammar(d plugin.Document) {
	snapshot := strings.Split(d.Buffer().Text(), "\n")
	docID, version := d.ID(), d.Buffer().Version()
	finished := p.h.Busy("Checking grammar")
	plugin.Async(p.h, func() ([]grammarIssue, error) {
		time.Sleep(grammarCheckTime)
		return repeatedWords(snapshot), nil
	}, func(issues []grammarIssue, _ error) {
		finished()
		p.grammar = grammarState{docID: docID, version: version, issues: issues, checked: true}
		p.h.Toast(plugin.ToastInfo, "Grammar: "+plural(len(issues), "issue"))
	})
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func (p *Plugin) grammarSquiggles(d plugin.Document, line int) plugin.LineDecorations {
	g := p.grammar
	if !g.checked || g.docID != d.ID() || g.version != d.Buffer().Version() {
		return plugin.LineDecorations{}
	}
	var out plugin.LineDecorations
	for _, issue := range g.issues {
		if issue.line == line {
			out.Spans = append(out.Spans, plugin.SpanDecoration{Start: issue.start, End: issue.end, Role: theme.DiagGrammar})
			out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: grammarAnnotation, Role: theme.DiagGrammar})
		}
	}
	return out
}

func (p *Plugin) postFromGoroutine() {
	go func() {
		time.Sleep(timerDelay)
		p.h.Post(func() { p.events.add("posted from a goroutine") })
	}()
}

type teaResult struct{ text string }

func (p *Plugin) runTeaCommand() {
	p.h.Command(func() tea.Msg { return teaResult{text: "tea command delivered"} }, func(msg tea.Msg) {
		if result, ok := msg.(teaResult); ok {
			p.events.add("%s", result.text)
		}
	})
}

func (p *Plugin) startTimers() {
	cancel := p.h.After(timerDelay, func() { p.events.add("cancelled timer fired") })
	cancel()
	p.h.After(timerDelay, func() { p.events.add("timer fired") })
}

func (p *Plugin) runActivationDemo() {
	if on, _ := p.h.Options().Value(startupOption); on != true {
		return
	}
	p.h.Toast(plugin.ToastInfo, "Toast during Activate")
	p.h.After(timerDelay, func() { p.events.add("timer from Activate fired") })
	p.h.Go(func() any { return "async from Activate" }, func(result any) { p.events.add("%v finished", result) })
	p.h.Post(func() { p.events.add("post from Activate ran") })
	p.h.ShowPanel(eventsPanelID)
	p.h.Pick(plugin.PickOptions{
		Title: "Picked during Activate", Items: []plugin.PickItem{{Label: "First choice"}, {Label: "Second choice"}},
		OnAccept: func(item plugin.PickItem) { p.events.add("startup pick %s", item.Label) },
	})
}

func (p *Plugin) postInOrder() {
	const posts = 500
	var seen []int
	go func() {
		for i := range posts {
			p.h.Post(func() { seen = append(seen, i) })
		}
		p.h.Post(func() {
			ordered := len(seen) == posts
			for i, v := range seen {
				ordered = ordered && v == i
			}
			p.h.SetStatusMessage(fmt.Sprintf("%d posts arrived in order: %v", len(seen), ordered))
		})
	}()
}
