package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	corevoice "mdoffice/internal/core/voice"
	"mdoffice/internal/ports"
)

const (
	defaultPiperRate = 22050
	sapiScript       = "Add-Type -AssemblyName System.Speech; $s = New-Object System.Speech.Synthesis.SpeechSynthesizer; if ($env:MDO_TTS_VOICE) { $s.SelectVoice($env:MDO_TTS_VOICE) }; $s.Speak([Console]::In.ReadToEnd())"
	wavPlayScript    = "(New-Object Media.SoundPlayer $env:MDO_WAV_PATH).PlaySync()"
)

var ErrNoSpeaker = errors.New("no speech engine found (install piper, espeak-ng, spd-say, macOS say, or Windows PowerShell)")

func (p *Port) findSpeaker(backend, piperDir, voice string) (kind, bin string) {
	want := strings.ToLower(strings.TrimSpace(backend))
	if want == "" {
		want = "auto"
	}
	candidates := []string{want}
	if want == "auto" {
		if p.goos == "windows" {
			candidates = []string{"piper", "sapi", "espeak"}
		} else {
			candidates = []string{"piper", "espeak", "spd-say", "say"}
		}
	}
	for _, c := range candidates {
		if path := p.resolveSpeaker(c, piperDir, voice); path != "" {
			return c, path
		}
	}
	return "", ""
}

func (p *Port) resolveSpeaker(kind, piperDir, voice string) string {
	switch kind {
	case "piper":
		bin, err := p.lookPath("piper")
		if err != nil {
			return ""
		}
		if findPiperModel(piperDir, voice) == "" {
			return ""
		}
		if p.findRawPlayer() == "" && p.findPowerShell() == "" {
			return ""
		}
		return bin
	case "sapi":
		if p.goos != "windows" {
			return ""
		}
		return p.findPowerShell()
	case "espeak":
		for _, name := range []string{"espeak-ng", "espeak"} {
			if bin, err := p.lookPath(name); err == nil {
				return bin
			}
		}
	case "spd-say":
		if bin, err := p.lookPath("spd-say"); err == nil {
			return bin
		}
	case "say":
		if bin, err := p.lookPath("say"); err == nil {
			return bin
		}
	}
	return ""
}

func (p *Port) findRawPlayer() string {
	for _, name := range []string{"pw-cat", "aplay"} {
		if bin, err := p.lookPath(name); err == nil {
			return bin
		}
	}
	return ""
}

func (p *Port) findPowerShell() string {
	if p.goos != "windows" {
		return ""
	}
	for _, name := range []string{"powershell", "pwsh"} {
		if bin, err := p.lookPath(name); err == nil {
			return bin
		}
	}
	return ""
}

func findPiperModel(piperDir, voice string) string {
	dir := strings.TrimSpace(piperDir)
	if dir == "" {
		return ""
	}
	voicesDir := filepath.Join(dir, "voices")
	if voice != "" {
		name := voice
		if !strings.HasSuffix(name, ".onnx") {
			name += ".onnx"
		}
		for _, candidate := range []string{filepath.Join(voicesDir, name), filepath.Join(dir, name)} {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
		}
		return ""
	}
	entries, err := os.ReadDir(voicesDir)
	if err != nil {
		return ""
	}
	var models []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".onnx") {
			models = append(models, filepath.Join(voicesDir, e.Name()))
		}
	}
	sort.Strings(models)
	if len(models) == 0 {
		return ""
	}
	return models[0]
}

func piperSampleRate(modelPath string) int {
	data, err := os.ReadFile(modelPath + ".json")
	if err != nil {
		return defaultPiperRate
	}
	var meta struct {
		Audio struct {
			SampleRate int `json:"sample_rate"`
		} `json:"audio"`
	}
	if json.Unmarshal(data, &meta) != nil || meta.Audio.SampleRate <= 0 {
		return defaultPiperRate
	}
	return meta.Audio.SampleRate
}

func speakerArgs(kind, voice string) []string {
	switch kind {
	case "sapi":
		return []string{"-NoProfile", "-NonInteractive", "-Command", sapiScript}
	case "espeak":
		var args []string
		if voice != "" {
			args = append(args, "-v", voice)
		}
		return append(args, "--stdin")
	case "spd-say":
		args := []string{"-w"}
		if voice != "" {
			args = append(args, "-t", voice)
		}
		return append(args, "-e")
	case "say":
		var args []string
		if voice != "" {
			args = append(args, "-v", voice)
		}
		return append(args, "-f", "-")
	}
	return nil
}

func (p *Port) Speak(ctx context.Context, cfg ports.VoiceTTSConfig, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	kind, bin := p.findSpeaker(cfg.Backend, cfg.PiperDir, cfg.Voice)
	if bin == "" {
		return ErrNoSpeaker
	}
	if kind == "piper" {
		return p.speakPiper(ctx, bin, findPiperModel(cfg.PiperDir, cfg.Voice), text)
	}
	cmd := exec.CommandContext(ctx, bin, speakerArgs(kind, cfg.Voice)...)
	if kind == "sapi" && cfg.Voice != "" {
		cmd.Env = append(os.Environ(), "MDO_TTS_VOICE="+cfg.Voice)
	}
	cmd.Stdin = strings.NewReader(text + "\n")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%s failed: %s", kind, msg)
		}
		return err
	}
	return nil
}

func (p *Port) speakPiper(ctx context.Context, piperBin, modelPath, text string) error {
	rate := piperSampleRate(modelPath)
	playerBin := p.findRawPlayer()
	if playerBin == "" {
		ps := p.findPowerShell()
		if ps == "" {
			return ErrNoSpeaker
		}
		return speakPiperWindows(ctx, piperBin, ps, modelPath, rate, text)
	}
	rateStr := strconv.Itoa(rate)
	piper := exec.CommandContext(ctx, piperBin, "-m", modelPath, "--output-raw")
	piper.Stdin = strings.NewReader(text + "\n")

	var playerArgs []string
	if filepath.Base(playerBin) == "pw-cat" {
		playerArgs = []string{"--playback", "--raw", "--rate", rateStr, "--channels", "1", "--format", "s16", "-"}
	} else {
		playerArgs = []string{"-q", "-f", "S16_LE", "-r", rateStr, "-c", "1", "-t", "raw"}
	}
	player := exec.CommandContext(ctx, playerBin, playerArgs...)

	pipe, err := piper.StdoutPipe()
	if err != nil {
		return err
	}
	player.Stdin = pipe
	if err := player.Start(); err != nil {
		return err
	}
	if err := piper.Start(); err != nil {
		_ = player.Process.Kill()
		_ = player.Wait()
		return err
	}
	piperErr := piper.Wait()
	playerErr := player.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if piperErr != nil {
		return piperErr
	}
	return playerErr
}

func speakPiperWindows(ctx context.Context, piperBin, psBin, modelPath string, rate int, text string) error {
	piper := exec.CommandContext(ctx, piperBin, "-m", modelPath, "--output-raw")
	piper.Stdin = strings.NewReader(text + "\n")
	stdout, err := piper.StdoutPipe()
	if err != nil {
		return err
	}
	if err := piper.Start(); err != nil {
		return err
	}
	raw, readErr := io.ReadAll(io.LimitReader(stdout, maxRecordBytes))
	waitErr := piper.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if readErr != nil {
		return readErr
	}
	if waitErr != nil {
		return waitErr
	}
	tmp, err := os.CreateTemp("", "mdo-piper-*.wav")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	wav := corevoice.EncodeWAV(corevoice.DecodePCM16LE(raw), rate)
	if _, err := tmp.Write(wav); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	play := exec.CommandContext(ctx, psBin, "-NoProfile", "-NonInteractive", "-Command", wavPlayScript)
	play.Env = append(os.Environ(), "MDO_WAV_PATH="+tmpPath)
	return play.Run()
}
