package ports

import (
	"context"
	"time"
)

type VoiceSTTConfig struct {
	BaseURL  string
	Model    string
	APIKey   string
	Language string
	Prompt   string
	Timeout  time.Duration
}

type VoiceTTSConfig struct {
	Backend  string
	PiperDir string
	Voice    string
}

type VoiceSummaryConfig struct {
	BaseURL string
	Model   string
	APIKey  string
	Timeout time.Duration
}

type VoiceCapabilities struct {
	Recorder string
	Speaker  string
}

type VoiceBackend interface {
	Record(ctx context.Context, device string, stop <-chan struct{}) ([]float32, error)
	Transcribe(ctx context.Context, cfg VoiceSTTConfig, audio []float32) (string, error)
	Speak(ctx context.Context, cfg VoiceTTSConfig, text string) error
	Summarize(ctx context.Context, cfg VoiceSummaryConfig, instructions, text string) (string, error)
	Probe(piperDir string) VoiceCapabilities
}
