package voice

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	corevoice "mdoffice/internal/core/voice"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

type fakeDoc struct {
	id   int
	name string
	buf  *buffer.Buffer
}

func (d *fakeDoc) ID() int                                        { return d.id }
func (d *fakeDoc) Path() string                                   { return d.name }
func (d *fakeDoc) Name() string                                   { return d.name }
func (d *fakeDoc) Untitled() bool                                 { return false }
func (d *fakeDoc) Modified() bool                                 { return false }
func (d *fakeDoc) Buffer() *buffer.Buffer                         { return d.buf }
func (d *fakeDoc) Markdown() *markdown.Cache                      { return nil }
func (d *fakeDoc) ReplaceLines(first, last int, _ []string) error { return nil }
func (d *fakeDoc) Apply(edits []buffer.Edit) error {
	return d.buf.ApplyEdits(edits)
}

func newTestBuf(text string) *buffer.Buffer {
	b := buffer.New(buffer.Options{})
	_ = b.ApplyEdits([]buffer.Edit{{Text: text}})
	return b
}

type fakeHost struct {
	plugin.Host
	reg         *plugin.Registry
	cfg         settings.Settings
	doc         *fakeDoc
	screen      string
	snapshot    corevoice.ScreenSnapshot
	toasts      []string
	status      string
	copied      string
	deactivates []func()
	mu          sync.Mutex
	uiMu        sync.Mutex
	wg          sync.WaitGroup
}

func newFakeHost(doc *fakeDoc) *fakeHost {
	return &fakeHost{
		reg: plugin.NewRegistry(),
		cfg: settings.Default(),
		doc: doc,
	}
}

func (h *fakeHost) AddCommand(c plugin.Command) { h.reg.AddCommand(ID, c) }
func (h *fakeHost) AddMenuItems(menu string, group int, items ...plugin.MenuItem) {
	h.reg.AddMenuItems(ID, menu, group, items...)
}
func (h *fakeHost) AddStatusSegment(s plugin.StatusSegment) { h.reg.AddStatusSegment(ID, s) }
func (h *fakeHost) AddDeactivateHook(fn func()) {
	h.reg.AddDeactivateHook(ID, fn)
	h.deactivates = append(h.deactivates, fn)
}
func (h *fakeHost) AddQuitHook(fn plugin.QuitHook) { h.reg.AddQuitHook(ID, fn) }
func (h *fakeHost) ActiveDocument() plugin.Document {
	if h.doc == nil {
		return nil
	}
	return h.doc
}
func (h *fakeHost) Documents() []plugin.Document {
	if h.doc == nil {
		return nil
	}
	return []plugin.Document{h.doc}
}
func (h *fakeHost) Settings() settings.Settings { return h.cfg }
func (h *fakeHost) UpdateSettings(change func(*settings.Settings)) error {
	h.mu.Lock()
	change(&h.cfg)
	h.mu.Unlock()
	return nil
}
func (h *fakeHost) AddSettingsListener(fn func(settings.Settings)) {
	h.reg.AddSettingsListener(ID, fn)
}
func (h *fakeHost) Icons() icons.Set                         { return icons.New(icons.KindUnicode) }
func (h *fakeHost) ScreenText() string                       { return h.screen }
func (h *fakeHost) ScreenSnapshot() corevoice.ScreenSnapshot { return h.snapshot }
func (h *fakeHost) Redraw()                                  {}
func (h *fakeHost) SetStatusMessage(text string) {
	h.mu.Lock()
	h.status = text
	h.mu.Unlock()
}
func (h *fakeHost) Toast(_ plugin.ToastLevel, text string) {
	h.mu.Lock()
	h.toasts = append(h.toasts, text)
	h.mu.Unlock()
}
func (h *fakeHost) CopyText(text string) {
	h.mu.Lock()
	h.copied = text
	h.mu.Unlock()
}
func (h *fakeHost) AddKeyInterceptor(priority int, k plugin.KeyInterceptor) {
	h.reg.AddKeyInterceptor(ID, priority, k)
}
func (h *fakeHost) After(_ time.Duration, _ func()) func() { return func() {} }
func (h *fakeHost) runUI(fn func()) {
	h.uiMu.Lock()
	fn()
	h.uiMu.Unlock()
}

func (h *fakeHost) Post(fn func()) { h.runUI(fn) }
func (h *fakeHost) Go(work func() any, done func(any)) {
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		res := work()
		h.runUI(func() { done(res) })
	}()
}

type fakeBackend struct {
	mu           sync.Mutex
	recordSample []float32
	transcribed  string
	spoken       []string
	summaryOut   string
	summaryInst  string
	summaryIn    string
	recordReady  chan struct{}
	speakBlock   chan struct{}
	speakStarted chan struct{}
	speakCtxErr  error
}

func (b *fakeBackend) Record(ctx context.Context, _ string, stop <-chan struct{}) ([]float32, error) {
	if b.recordReady != nil {
		close(b.recordReady)
	}
	select {
	case <-stop:
		return b.recordSample, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (b *fakeBackend) Transcribe(_ context.Context, _ ports.VoiceSTTConfig, _ []float32) (string, error) {
	return b.transcribed, nil
}

func (b *fakeBackend) Speak(ctx context.Context, _ ports.VoiceTTSConfig, text string) error {
	b.mu.Lock()
	b.spoken = append(b.spoken, text)
	b.mu.Unlock()
	if b.speakStarted != nil {
		select {
		case b.speakStarted <- struct{}{}:
		default:
		}
	}
	if b.speakBlock != nil {
		select {
		case <-b.speakBlock:
		case <-ctx.Done():
			b.mu.Lock()
			b.speakCtxErr = ctx.Err()
			b.mu.Unlock()
			return ctx.Err()
		}
	}
	return nil
}

func (b *fakeBackend) Summarize(_ context.Context, _ ports.VoiceSummaryConfig, inst, in string) (string, error) {
	b.mu.Lock()
	b.summaryInst = inst
	b.summaryIn = in
	b.mu.Unlock()
	return b.summaryOut, nil
}

func (b *fakeBackend) Probe(_ string) ports.VoiceCapabilities {
	return ports.VoiceCapabilities{Recorder: "arecord", Speaker: "piper"}
}

func loudTone(ms int) []float32 {
	n := corevoice.SampleRate * ms / 1000
	out := make([]float32, n)
	for i := range out {
		out[i] = float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/float64(corevoice.SampleRate)))
	}
	return out
}

func TestDictateInsertsTranscribedTextAtCursor(t *testing.T) {
	doc := &fakeDoc{id: 1, name: "note.md", buf: newTestBuf("Hello ")}
	doc.buf.MoveTo(buffer.Pos{Line: 0, Col: 6}, false)
	h := newFakeHost(doc)
	b := &fakeBackend{
		recordSample: loudTone(400),
		transcribed:  "world from voice",
		recordReady:  make(chan struct{}),
	}
	p := New(b)
	p.Activate(h)

	h.runUI(p.toggleDictate)
	<-b.recordReady
	h.runUI(func() {
		if p.statusText() != "● Listening" {
			t.Fatalf("statusText = %q, want ● Listening", p.statusText())
		}
		p.toggleDictate()
	})
	h.wg.Wait()

	if got := doc.buf.Text(); got != "Hello world from voice" {
		t.Fatalf("buffer text = %q, want %q", got, "Hello world from voice")
	}
	if p.state != stateIdle {
		t.Fatalf("state = %v, want idle", p.state)
	}
}

func TestReadAloudSpeaksCleanedSelectionAndParagraph(t *testing.T) {
	doc := &fakeDoc{id: 1, name: "note.md", buf: newTestBuf("# **Title**\n\nSecond paragraph.")}
	doc.buf.MoveTo(buffer.Pos{Line: 0, Col: 0}, false)
	h := newFakeHost(doc)
	b := &fakeBackend{}
	p := New(b)
	p.Activate(h)

	p.readAloud()
	h.wg.Wait()

	if len(b.spoken) != 1 || b.spoken[0] != "Title" {
		t.Fatalf("spoken = %v, want [Title]", b.spoken)
	}
}

func TestSummarizeScreenWithModelAndFallback(t *testing.T) {
	doc := &fakeDoc{id: 1, name: "notes.md", buf: newTestBuf("hello")}
	h := newFakeHost(doc)
	h.screen = "│ File Edit View │\nHello from the editor"
	b := &fakeBackend{summaryOut: "**You are editing notes.md.**"}
	p := New(b)
	p.Activate(h)

	p.summarizeScreen(corevoice.SummaryQuick)
	h.wg.Wait()
	if len(b.spoken) != 1 || b.spoken[0] == "" {
		t.Fatalf("fallback spoken = %v, want non-empty screen text", b.spoken)
	}

	h.cfg.Voice.SummaryBaseURL = "http://localhost:11434/v1"
	h.cfg.Voice.SummaryModel = "gemma3"
	h.snapshot = corevoice.ScreenSnapshot{
		Focus:      corevoice.FocusInfo{Kind: "editor", Label: "notes.md"},
		ActiveNote: &corevoice.NoteLocation{Name: "notes.md", Line: 2, Column: 1, LineCount: 5},
		Regions:    []corevoice.ScreenRegion{{Kind: "editor", Name: "notes.md", Text: "Hello from the editor"}},
	}
	p.summarizeScreen(corevoice.SummaryDetailed)
	h.wg.Wait()
	if len(b.spoken) != 2 || b.spoken[1] != "You are editing notes.md." {
		t.Fatalf("summary spoken = %v, want cleaned summary", b.spoken)
	}
	if b.summaryInst != corevoice.DetailedSummaryInstructions {
		t.Fatalf("expected detailed instructions, got %q", b.summaryInst)
	}
}

func TestWhereAmISpeaksLocationWithoutModel(t *testing.T) {
	doc := &fakeDoc{id: 1, name: "plan.md", buf: newTestBuf("# Goals\n\nShip slice 1")}
	h := newFakeHost(doc)
	h.snapshot = corevoice.ScreenSnapshot{
		Focus:      corevoice.FocusInfo{Kind: "editor"},
		ActiveNote: &corevoice.NoteLocation{Name: "plan.md", Modified: true, Line: 3, Column: 1, LineCount: 3, Heading: "Goals"},
	}
	b := &fakeBackend{}
	p := New(b)
	p.Activate(h)

	p.whereAmI()
	h.wg.Wait()
	if len(b.spoken) != 1 || b.spoken[0] == "" {
		t.Fatalf("whereAmI spoken = %v, want non-empty orientation", b.spoken)
	}
}

func TestDictateButtonSettingAndClick(t *testing.T) {
	doc := &fakeDoc{id: 1, name: "note.md", buf: newTestBuf("")}
	h := newFakeHost(doc)
	b := &fakeBackend{
		recordSample: loudTone(400),
		transcribed:  "clicked dictation",
		recordReady:  make(chan struct{}),
	}
	p := New(b)
	p.Activate(h)

	if got := p.statusText(); got != "" {
		t.Fatalf("statusText while hidden = %q, want empty", got)
	}
	p.toggleDictateButton()
	if !h.cfg.Voice.ShowDictateButton {
		t.Fatalf("expected ShowDictateButton to be enabled")
	}
	if got := p.statusText(); got != "🎤 Dictate" {
		t.Fatalf("statusText while shown = %q, want 🎤 Dictate", got)
	}

	h.runUI(p.statusClicked)
	<-b.recordReady
	h.runUI(p.statusClicked)
	h.wg.Wait()
	if got := doc.buf.Text(); got != "clicked dictation" {
		t.Fatalf("buffer text = %q, want clicked dictation", got)
	}
}

func TestHushAndDeactivateCancelActiveSpeech(t *testing.T) {
	doc := &fakeDoc{id: 1, name: "note.md", buf: newTestBuf("Long text to read.")}
	h := newFakeHost(doc)
	b := &fakeBackend{
		speakBlock:   make(chan struct{}),
		speakStarted: make(chan struct{}, 1),
	}
	p := New(b)
	p.Activate(h)

	h.runUI(p.readAloud)
	<-b.speakStarted
	h.runUI(p.hush)
	h.wg.Wait()

	if b.speakCtxErr != context.Canceled {
		t.Fatalf("speakCtxErr = %v, want context.Canceled", b.speakCtxErr)
	}

	b.speakCtxErr = nil
	h.runUI(p.readAloud)
	<-b.speakStarted
	h.runUI(func() { h.reg.Disable(ID) })
	h.wg.Wait()

	if b.speakCtxErr != context.Canceled {
		t.Fatalf("after disable: speakCtxErr = %v, want context.Canceled", b.speakCtxErr)
	}
}

func TestEscHushesOnlyWhenSpeaking(t *testing.T) {
	doc := &fakeDoc{id: 1, name: "note.md", buf: newTestBuf("Long text to read.")}
	h := newFakeHost(doc)
	b := &fakeBackend{
		speakBlock:   make(chan struct{}),
		speakStarted: make(chan struct{}, 1),
	}
	p := New(b)
	p.Activate(h)

	if h.reg.InterceptKey(doc, plugin.KeyEvent{Key: "esc"}) {
		t.Fatalf("Esc intercepted while idle")
	}
	h.runUI(p.readAloud)
	<-b.speakStarted
	var consumed bool
	h.runUI(func() { consumed = h.reg.InterceptKey(doc, plugin.KeyEvent{Key: "esc"}) })
	h.wg.Wait()
	if !consumed || b.speakCtxErr != context.Canceled {
		t.Fatalf("Esc while speaking: consumed=%v err=%v", consumed, b.speakCtxErr)
	}
}
