package voice

import (
	"context"
	"errors"
	"strings"

	corevoice "mdoffice/internal/core/voice"
	"mdoffice/internal/plugin"
)

type speakResult struct {
	seq     uint64
	summary string
	err     error
}

func (p *Plugin) readAloud() {
	if p.backend == nil {
		p.h.Toast(plugin.ToastWarn, "Voice backend is unavailable.")
		return
	}
	doc := p.h.ActiveDocument()
	if doc == nil {
		p.h.Toast(plugin.ToastInfo, "Open a note to read aloud.")
		return
	}
	raw := selectedOrParagraph(doc)
	spoken := corevoice.CleanForSpeech(raw)
	if spoken == "" {
		p.h.Toast(plugin.ToastInfo, "Nothing to read aloud.")
		return
	}
	p.speakText(spoken)
}

func (p *Plugin) readScreen() {
	if p.backend == nil {
		p.h.Toast(plugin.ToastWarn, "Voice backend is unavailable.")
		return
	}
	spoken := corevoice.CleanForSpeech(p.h.ScreenText())
	if spoken == "" {
		p.h.Toast(plugin.ToastInfo, "Nothing on screen to read.")
		return
	}
	p.speakText(spoken)
}

func (p *Plugin) whereAmI() {
	if p.backend == nil {
		p.h.Toast(plugin.ToastWarn, "Voice backend is unavailable.")
		return
	}
	spoken := corevoice.DescribeLocation(p.captureSnapshot())
	if spoken == "" {
		p.h.Toast(plugin.ToastInfo, "Nothing on screen to describe.")
		return
	}
	p.h.SetStatusMessage(spoken)
	p.speakText(spoken)
}

func (p *Plugin) captureSnapshot() corevoice.ScreenSnapshot {
	snap := p.h.ScreenSnapshot()
	if snap.Empty() {
		snap.Fallback = p.h.ScreenText()
	}
	if snap.ActiveNote == nil {
		if doc := p.h.ActiveDocument(); doc != nil && doc.Name() != "" {
			snap.ActiveNote = &corevoice.NoteLocation{Name: doc.Name(), Modified: doc.Modified()}
		}
	}
	return snap
}

func (p *Plugin) summarizeScreen(detail corevoice.SummaryDetail) {
	if p.backend == nil {
		p.h.Toast(plugin.ToastWarn, "Voice backend is unavailable.")
		return
	}
	snap := p.captureSnapshot()
	instructions, input := corevoice.BuildScreenSummary(snap, detail, 0)
	if input == "" {
		p.h.Toast(plugin.ToastInfo, "Nothing on screen to summarize.")
		return
	}
	s := p.h.Settings()
	sumCfg, ok := summaryConfig(s)
	if !ok {
		p.h.Toast(plugin.ToastInfo, "No summary model configured; reading screen location.")
		fallback := corevoice.DescribeLocation(snap)
		if fallback == "" {
			fallback = input
		}
		p.speakText(fallback)
		return
	}
	p.hush()
	ctx, cancel := context.WithCancel(context.Background())
	p.speakCancel = cancel
	p.speakSeq++
	seq := p.speakSeq
	ttsCfg := ttsConfig(s.Voice)
	p.setState(stateSummarizing)

	p.h.Go(func() any {
		summary, err := p.backend.Summarize(ctx, sumCfg, instructions, input)
		if err != nil {
			return speakResult{seq: seq, err: err}
		}
		spoken := corevoice.CleanForSpeech(summary)
		if spoken == "" {
			spoken = input
		}
		p.h.Post(func() {
			if p.speakSeq == seq {
				p.h.SetStatusMessage(spoken)
				p.setState(stateSpeaking)
			}
		})
		err = p.backend.Speak(ctx, ttsCfg, spoken)
		return speakResult{seq: seq, summary: spoken, err: err}
	}, func(res any) {
		p.finishSpeak(res.(speakResult))
	})
}

func (p *Plugin) speakText(text string) {
	p.hush()
	ctx, cancel := context.WithCancel(context.Background())
	p.speakCancel = cancel
	p.speakSeq++
	seq := p.speakSeq
	ttsCfg := ttsConfig(p.h.Settings().Voice)
	p.setState(stateSpeaking)

	p.h.Go(func() any {
		err := p.backend.Speak(ctx, ttsCfg, text)
		return speakResult{seq: seq, err: err}
	}, func(res any) {
		p.finishSpeak(res.(speakResult))
	})
}

func (p *Plugin) finishSpeak(res speakResult) {
	if res.seq != p.speakSeq {
		return
	}
	p.speakCancel = nil
	if p.state == stateSpeaking || p.state == stateSummarizing {
		p.setState(stateIdle)
	}
	if res.err == nil || errors.Is(res.err, context.Canceled) {
		return
	}
	p.h.Toast(plugin.ToastError, "Speech failed: "+plugin.ErrorReason(res.err))
}

func (p *Plugin) hush() {
	if p.speakCancel != nil {
		p.speakCancel()
		p.speakCancel = nil
	}
	p.speakSeq++
	if p.state == stateSpeaking || p.state == stateSummarizing {
		p.setState(stateIdle)
	}
}

func selectedOrParagraph(doc plugin.Document) string {
	b := doc.Buffer()
	if !b.Selection().Empty() {
		return b.SelectedText()
	}
	cur := b.Cursor().Line
	n := b.LineCount()
	if n == 0 || cur < 0 || cur >= n {
		return ""
	}
	if strings.TrimSpace(b.Line(cur)) == "" {
		return b.Text()
	}
	first, last := cur, cur
	for first > 0 && strings.TrimSpace(b.Line(first-1)) != "" {
		first--
	}
	for last+1 < n && strings.TrimSpace(b.Line(last+1)) != "" {
		last++
	}
	lines := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		lines = append(lines, b.Line(i))
	}
	return strings.Join(lines, "\n")
}
