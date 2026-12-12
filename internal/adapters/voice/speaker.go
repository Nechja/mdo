package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"mdoffice/internal/ports"
)

const defaultPiperRate = 22050

var ErrNoSpeaker = errors.New("no speech engine found (install piper, espeak-ng, spd-say, or macOS say)")

func (p *Port) findSpeaker(backend, piperDir, voice string) (kind, bin string) {
	want := strings.ToLower(strings.TrimSpace(backend))
	if want == "" {
		want = "auto"
	}
	candidates := []string{want}
	if want == "auto" {
		candidates = []string{"piper", "espeak", "spd-say", "say"}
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
		if p.findRawPlayer() == "" {
			return ""
		}
		return bin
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
	var args []string
	switch kind {
	case "espeak":
		if cfg.Voice != "" {
			args = append(args, "-v", cfg.Voice)
		}
		args = append(args, "--stdin")
	case "spd-say":
		args = append(args, "-w")
		if cfg.Voice != "" {
			args = append(args, "-t", cfg.Voice)
		}
		args = append(args, "-e")
	case "say":
		if cfg.Voice != "" {
			args = append(args, "-v", cfg.Voice)
		}
		args = append(args, "-f", "-")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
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
	playerBin := p.findRawPlayer()
	if playerBin == "" {
		return ErrNoSpeaker
	}
	rate := strconv.Itoa(piperSampleRate(modelPath))
	piper := exec.CommandContext(ctx, piperBin, "-m", modelPath, "--output-raw")
	piper.Stdin = strings.NewReader(text + "\n")

	var playerArgs []string
	if filepath.Base(playerBin) == "pw-cat" {
		playerArgs = []string{"--playback", "--raw", "--rate", rate, "--channels", "1", "--format", "s16", "-"}
	} else {
		playerArgs = []string{"-q", "-f", "S16_LE", "-r", rate, "-c", "1", "-t", "raw"}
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
