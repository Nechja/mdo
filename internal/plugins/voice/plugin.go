package voice

import (
	"context"
	"sync"
	"time"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	corevoice "mdoffice/internal/core/voice"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui/keys"
)

const (
	ID = "voice"

	CommandDictate                 = "voice.dictate"
	CommandReadAloud               = "voice.read-aloud"
	CommandReadScreen              = "voice.read-screen"
	CommandSummarizeScreen         = "voice.summarize-screen"
	CommandSummarizeScreenDetailed = "voice.summarize-screen-detailed"
	CommandWhereAmI                = "voice.where-am-i"
	CommandToggleDictateButton     = "voice.show-dictate-button"
	CommandHush                    = "voice.hush"

	defaultTimeout = 30 * time.Second
)

type voiceState int

const (
	stateIdle voiceState = iota
	stateListening
	stateTranscribing
	stateSummarizing
	stateSpeaking
)

type Plugin struct {
	h       plugin.Host
	backend ports.VoiceBackend

	state voiceState

	recCancel context.CancelFunc
	recStop   chan struct{}
	recOnce   sync.Once
	recTimer  func()
	recDocID  int

	speakCancel context.CancelFunc
	speakSeq    uint64
}

func New(backend ports.VoiceBackend) *Plugin {
	return &Plugin{backend: backend}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{
		ID:          ID,
		Name:        "Voice",
		Description: "Voice dictation, read aloud, and screen summary",
	}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.registerCommands()
	p.registerMenus()
	p.registerStatus()
	h.AddSettingsListener(func(settings.Settings) { h.Redraw() })
	h.AddKeyInterceptor(100, p.interceptKey)
	h.AddDeactivateHook(p.stopAll)
	h.AddQuitHook(func(done func()) {
		p.stopAll()
		done()
	})
}

func (p *Plugin) interceptKey(_ plugin.Document, e plugin.KeyEvent) bool {
	if keys.Normalize(e.Key) == "esc" && (p.state == stateSpeaking || p.state == stateSummarizing) {
		p.hush()
		return true
	}
	return false
}

func (p *Plugin) registerCommands() {
	p.h.AddCommand(plugin.Command{
		ID:       CommandDictate,
		Title:    "Toggle Dictation",
		Category: "Tools",
		Keys:     []string{"ctrl+alt+v", "alt+shift+v"},
		Keywords: []string{"dictate", "voice", "speech", "vtt", "microphone", "mic", "transcribe"},
		Run:      p.toggleDictate,
	})
	p.h.AddCommand(plugin.Command{
		ID:       CommandReadAloud,
		Title:    "Read Aloud",
		Category: "Tools",
		Keywords: []string{"speak", "tts", "voice", "read", "aloud", "selection"},
		Enabled:  func() bool { return p.h.ActiveDocument() != nil },
		Run:      p.readAloud,
	})
	p.h.AddCommand(plugin.Command{
		ID:       CommandReadScreen,
		Title:    "Read Screen",
		Category: "Tools",
		Keywords: []string{"screen reader", "tts", "voice", "speak", "accessibility"},
		Run:      p.readScreen,
	})
	p.h.AddCommand(plugin.Command{
		ID:       CommandSummarizeScreen,
		Title:    "Summarize Screen",
		Category: "Tools",
		Keys:     []string{"alt+shift+y", "ctrl+alt+r"},
		Keywords: []string{"screen summary", "summarize", "tts", "voice", "accessibility", "ai"},
		Run:      func() { p.summarizeScreen(corevoice.SummaryQuick) },
	})
	p.h.AddCommand(plugin.Command{
		ID:       CommandSummarizeScreenDetailed,
		Title:    "Summarize Screen (Detailed)",
		Category: "Tools",
		Keys:     []string{"alt+shift+i", "ctrl+alt+shift+r"},
		Keywords: []string{"screen summary", "detailed", "walkthrough", "summarize", "tts", "voice", "accessibility", "ai"},
		Run:      func() { p.summarizeScreen(corevoice.SummaryDetailed) },
	})
	p.h.AddCommand(plugin.Command{
		ID:       CommandWhereAmI,
		Title:    "Where Am I?",
		Category: "Tools",
		Keys:     []string{"alt+shift+w", "ctrl+alt+w"},
		Keywords: []string{"where", "location", "orient", "focus", "cursor", "tts", "voice", "accessibility"},
		Run:      p.whereAmI,
	})
	p.h.AddCommand(plugin.Command{
		ID:       CommandToggleDictateButton,
		Title:    "Show Dictation Button",
		Category: "Tools",
		Keywords: []string{"dictate", "voice", "mic", "button", "status bar"},
		Checked:  func() bool { return p.h.Settings().Voice.ShowDictateButton },
		Run:      p.toggleDictateButton,
	})
	p.h.AddCommand(plugin.Command{
		ID:       CommandHush,
		Title:    "Stop Speaking",
		Category: "Tools",
		Keywords: []string{"hush", "mute", "silence", "stop", "quiet", "tts"},
		Enabled:  func() bool { return p.state == stateSpeaking || p.state == stateSummarizing },
		Run:      p.hush,
	})
}

func (p *Plugin) registerMenus() {
	p.h.AddMenuItems(plugin.MenuTools, 25, plugin.Submenu("Voice",
		plugin.CommandItem(CommandDictate),
		plugin.CommandItem(CommandReadAloud),
		plugin.CommandItem(CommandReadScreen),
		plugin.CommandItem(CommandSummarizeScreen),
		plugin.CommandItem(CommandSummarizeScreenDetailed),
		plugin.CommandItem(CommandWhereAmI),
		plugin.Separator(),
		plugin.CommandItem(CommandToggleDictateButton),
		plugin.CommandItem(CommandHush),
	))
}

func (p *Plugin) registerStatus() {
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID:       "voice.state",
		Side:     plugin.SideRight,
		Priority: plugin.StatusPriorityGrammar,
		Role:     theme.StatusAccent,
		HasRole:  true,
		Text:     p.statusText,
		OnClick:  p.statusClicked,
	})
}

func (p *Plugin) statusText() string {
	ascii := p.h.Icons().Kind() == icons.KindASCII
	switch p.state {
	case stateListening:
		if ascii {
			return "* Listening"
		}
		return "● Listening"
	case stateTranscribing:
		if ascii {
			return "... Transcribing"
		}
		return "… Transcribing"
	case stateSummarizing:
		if ascii {
			return "... Summarizing"
		}
		return "… Summarizing"
	case stateSpeaking:
		if ascii {
			return "Speaking"
		}
		return "🔊 Speaking"
	default:
		if p.h != nil && p.h.Settings().Voice.ShowDictateButton {
			if ascii {
				return "Mic"
			}
			return "🎤 Dictate"
		}
		return ""
	}
}

func (p *Plugin) statusClicked() {
	switch p.state {
	case stateIdle:
		if p.h != nil && p.h.Settings().Voice.ShowDictateButton {
			p.toggleDictate()
		}
	case stateListening:
		p.stopDictation()
	case stateSpeaking, stateSummarizing:
		p.hush()
	}
}

func (p *Plugin) toggleDictateButton() {
	on := !p.h.Settings().Voice.ShowDictateButton
	if err := p.h.UpdateSettings(func(s *settings.Settings) { s.Voice.ShowDictateButton = on }); err != nil {
		p.h.Toast(plugin.ToastError, "Could not update setting: "+plugin.ErrorReason(err))
		return
	}
	p.h.Redraw()
}

func (p *Plugin) setState(next voiceState) {
	p.state = next
	p.h.Redraw()
}

func (p *Plugin) stopAll() {
	p.abortDictation()
	p.hush()
}

func sttConfig(v settings.Voice) ports.VoiceSTTConfig {
	return ports.VoiceSTTConfig{
		BaseURL:  v.STTBaseURL,
		Model:    v.STTModel,
		APIKey:   v.STTAPIKey,
		Language: v.STTLanguage,
		Timeout:  defaultTimeout,
	}
}

func ttsConfig(v settings.Voice) ports.VoiceTTSConfig {
	return ports.VoiceTTSConfig{
		Backend:  settings.NormalizeTTSBackend(v.TTSBackend),
		PiperDir: v.PiperDir,
		Voice:    v.TTSVoice,
	}
}

func summaryConfig(s settings.Settings) (ports.VoiceSummaryConfig, bool) {
	base := s.Voice.SummaryBaseURL
	model := s.Voice.SummaryModel
	key := s.Voice.SummaryAPIKey
	if base == "" {
		base = s.Grammar.BaseURL
		if model == "" {
			model = s.Grammar.Model
		}
		if key == "" {
			key = s.Grammar.APIKey
		}
	}
	if base == "" || model == "" {
		return ports.VoiceSummaryConfig{}, false
	}
	return ports.VoiceSummaryConfig{
		BaseURL: base,
		Model:   model,
		APIKey:  key,
		Timeout: s.Grammar.Timeout(),
	}, true
}
