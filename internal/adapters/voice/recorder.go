package voice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"time"

	corevoice "mdoffice/internal/core/voice"
)

const stopGrace = 500 * time.Millisecond

var ErrNoRecorder = errors.New("no audio recorder found (install arecord, pw-record, sox, or ffmpeg)")

func (p *Port) findRecorder() (name, bin string) {
	candidates := []string{"arecord", "pw-record", "rec"}
	if p.goos == "windows" {
		candidates = []string{"ffmpeg", "sox", "rec"}
	}
	for _, candidate := range candidates {
		if path, err := p.lookPath(candidate); err == nil {
			return candidate, path
		}
	}
	return "", ""
}

func recorderArgs(name, device string) []string {
	rate := strconv.Itoa(corevoice.SampleRate)
	switch name {
	case "arecord":
		args := []string{"-q"}
		if device != "" {
			args = append(args, "-D", device)
		}
		return append(args, "-f", "S16_LE", "-r", rate, "-c", "1", "-t", "raw")
	case "pw-record":
		args := []string{"--rate", rate, "--channels", "1", "--format", "s16"}
		if device != "" {
			args = append(args, "--target", device)
		}
		return append(args, "-")
	case "ffmpeg":
		input := "audio=default"
		if device != "" {
			input = "audio=" + device
		}
		return []string{"-f", "dshow", "-i", input, "-f", "s16le", "-ar", rate, "-ac", "1", "-loglevel", "error", "pipe:1"}
	case "sox":
		return []string{"-q", "-d", "-t", "raw", "-r", rate, "-b", "16", "-c", "1", "-e", "signed-integer", "-L", "-"}
	default:
		return []string{"-q", "-t", "raw", "-r", rate, "-b", "16", "-c", "1", "-e", "signed-integer", "-L", "-"}
	}
}

func (p *Port) Record(ctx context.Context, device string, stop <-chan struct{}) ([]float32, error) {
	name, bin := p.findRecorder()
	if bin == "" {
		return nil, ErrNoRecorder
	}
	cmd := exec.Command(bin, recorderArgs(name, device)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stdin io.WriteCloser
	if name == "ffmpeg" {
		stdin, _ = cmd.StdinPipe()
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", name, err)
	}

	stopped := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-stop:
			stopRecorder(cmd, stdin)
		case <-ctx.Done():
			stopRecorder(cmd, stdin)
		case <-done:
		}
	}()

	raw, readErr := io.ReadAll(io.LimitReader(stdout, maxRecordBytes))
	waitErr := cmd.Wait()
	close(done)
	<-stopped
	if stdin != nil {
		_ = stdin.Close()
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if readErr != nil && len(raw) == 0 {
		return nil, readErr
	}
	if len(raw) == 0 && waitErr != nil {
		msg := bytes.TrimSpace(stderr.Bytes())
		if len(msg) > 0 {
			return nil, fmt.Errorf("%s failed: %s", name, msg)
		}
		return nil, fmt.Errorf("%s failed: %w", name, waitErr)
	}
	return corevoice.DecodePCM16LE(raw), nil
}

func stopRecorder(cmd *exec.Cmd, stdin io.WriteCloser) {
	if stdin != nil {
		_, _ = io.WriteString(stdin, "q\n")
		_ = stdin.Close()
	}
	if cmd.Process == nil {
		return
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		_ = cmd.Process.Kill()
		return
	}
	time.AfterFunc(stopGrace, func() {
		_ = cmd.Process.Kill()
	})
}
