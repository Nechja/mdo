package voice

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"mdoffice/internal/core/buffer"
	corevoice "mdoffice/internal/core/voice"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const maxDictateDuration = 60 * time.Second

type dictateResult struct {
	text      string
	empty     bool
	cancelled bool
	err       error
}

func (p *Plugin) toggleDictate() {
	if p.state == stateListening {
		p.stopDictation()
		return
	}
	if p.state == stateTranscribing {
		p.h.Toast(plugin.ToastInfo, "Already transcribing dictation.")
		return
	}
	if p.backend == nil {
		p.h.Toast(plugin.ToastWarn, "Voice backend is unavailable.")
		return
	}
	doc := p.h.ActiveDocument()
	if doc == nil {
		p.h.Toast(plugin.ToastInfo, "Open a note to dictate into.")
		return
	}
	p.hush()
	p.startDictation(doc)
}

func (p *Plugin) startDictation(doc plugin.Document) {
	cfg := p.h.Settings().Voice
	ctx, cancel := context.WithCancel(context.Background())
	stop := make(chan struct{})
	p.recCancel = cancel
	p.recStop = stop
	p.recOnce = sync.Once{}
	p.recDocID = doc.ID()
	p.recTimer = p.h.After(maxDictateDuration, p.stopDictation)
	p.setState(stateListening)
	p.h.SetStatusMessage("Listening… run Toggle Dictation again to finish")

	p.h.Go(func() any {
		return p.runDictation(ctx, cfg.STTDevice, sttConfig(cfg), stop)
	}, func(res any) {
		p.finishDictation(res.(dictateResult))
	})
}

func (p *Plugin) runDictation(ctx context.Context, device string, stt ports.VoiceSTTConfig, stop <-chan struct{}) dictateResult {
	samples, err := p.backend.Record(ctx, device, stop)
	if ctx.Err() != nil {
		return dictateResult{cancelled: true}
	}
	if err != nil {
		return dictateResult{err: err}
	}
	trimmed := corevoice.TrimSilence(samples, corevoice.SampleRate)
	if len(trimmed) == 0 {
		return dictateResult{empty: true}
	}
	p.h.Post(func() {
		if p.state == stateListening {
			p.setState(stateTranscribing)
		}
	})
	text, err := p.backend.Transcribe(ctx, stt, trimmed)
	if ctx.Err() != nil {
		return dictateResult{cancelled: true}
	}
	if err != nil {
		return dictateResult{err: err}
	}
	cleaned := corevoice.DropHallucinations(text)
	if strings.TrimSpace(cleaned) == "" {
		return dictateResult{empty: true}
	}
	return dictateResult{text: cleaned}
}

func (p *Plugin) stopDictation() {
	if p.recTimer != nil {
		p.recTimer()
		p.recTimer = nil
	}
	if p.recStop != nil {
		p.recOnce.Do(func() { close(p.recStop) })
	}
	if p.state == stateListening {
		p.setState(stateTranscribing)
	}
}

func (p *Plugin) abortDictation() {
	if p.recTimer != nil {
		p.recTimer()
		p.recTimer = nil
	}
	if p.recCancel != nil {
		p.recCancel()
		p.recCancel = nil
	}
	if p.recStop != nil {
		p.recOnce.Do(func() { close(p.recStop) })
		p.recStop = nil
	}
	if p.state == stateListening || p.state == stateTranscribing {
		p.setState(stateIdle)
	}
}

func (p *Plugin) finishDictation(res dictateResult) {
	if p.recTimer != nil {
		p.recTimer()
		p.recTimer = nil
	}
	p.recCancel = nil
	p.recStop = nil
	if p.state == stateListening || p.state == stateTranscribing {
		p.setState(stateIdle)
	}
	if res.cancelled || errors.Is(res.err, context.Canceled) {
		return
	}
	if res.err != nil {
		p.h.Toast(plugin.ToastError, "Dictation failed: "+plugin.ErrorReason(res.err))
		return
	}
	if res.empty {
		p.h.SetStatusMessage("No speech detected")
		return
	}
	doc := p.targetDoc(p.recDocID)
	if doc == nil {
		p.h.Toast(plugin.ToastWarn, "Target note was closed; copied dictation to clipboard.")
		p.h.CopyText(res.text)
		return
	}
	sel := doc.Buffer().Selection().Range()
	if err := doc.Apply([]buffer.Edit{{Range: sel, Text: res.text}}); err != nil {
		p.h.Toast(plugin.ToastError, "Could not insert dictation: "+plugin.ErrorReason(err))
		return
	}
	p.h.SetStatusMessage("Inserted dictation")
}

func (p *Plugin) targetDoc(id int) plugin.Document {
	if d := p.h.ActiveDocument(); d != nil && d.ID() == id {
		return d
	}
	for _, d := range p.h.Documents() {
		if d.ID() == id {
			return d
		}
	}
	return p.h.ActiveDocument()
}
