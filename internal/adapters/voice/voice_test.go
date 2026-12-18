package voice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/ports"
)

func TestTranscribeUploadsWAVAndParsesText(t *testing.T) {
	var gotAuth, gotModel, gotLang, gotFile string
	var wavLen int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotModel = r.FormValue("model")
		gotLang = r.FormValue("language")
		f, hdr, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer f.Close()
		gotFile = hdr.Filename
		raw, _ := io.ReadAll(f)
		wavLen = len(raw)
		_, _ = io.WriteString(w, `{"text":"  hello world  "}`)
	}))
	defer srv.Close()

	p := newPort(nil, srv.Client())
	got, err := p.Transcribe(context.Background(), ports.VoiceSTTConfig{
		BaseURL:  srv.URL,
		Model:    "whisper-1",
		APIKey:   "secret",
		Language: "en",
	}, []float32{0.1, -0.1, 0.2, -0.2})
	if err != nil {
		t.Fatalf("Transcribe failed: %v", err)
	}
	if got != "hello world" {
		t.Fatalf("got %q, want hello world", got)
	}
	if gotAuth != "Bearer secret" || gotModel != "whisper-1" || gotLang != "en" || gotFile != "audio.wav" {
		t.Fatalf("unexpected form fields: auth=%q model=%q lang=%q file=%q", gotAuth, gotModel, gotLang, gotFile)
	}
	if wavLen < 44+8 {
		t.Fatalf("expected WAV header + samples, got %d bytes", wavLen)
	}
}

func TestTranscribeFallsBackToWhisperInferenceOn404(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/v1/audio/transcriptions" {
			http.Error(w, "File Not Found", http.StatusNotFound)
			return
		}
		if r.URL.Path != "/inference" {
			http.Error(w, "unexpected path", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"text":"from inference"}`)
	}))
	defer srv.Close()

	p := newPort(nil, srv.Client())
	got, err := p.Transcribe(context.Background(), ports.VoiceSTTConfig{
		BaseURL: srv.URL,
	}, []float32{0.1, -0.1, 0.2, -0.2})
	if err != nil {
		t.Fatalf("Transcribe failed: %v", err)
	}
	if got != "from inference" {
		t.Fatalf("got %q, want from inference", got)
	}
	if len(paths) != 2 || paths[0] != "/v1/audio/transcriptions" || paths[1] != "/inference" {
		t.Fatalf("paths = %v, want [/v1/audio/transcriptions /inference]", paths)
	}

	paths = nil
	got, err = p.Transcribe(context.Background(), ports.VoiceSTTConfig{
		BaseURL: srv.URL + "/inference",
	}, []float32{0.1, -0.1})
	if err != nil || got != "from inference" || len(paths) != 1 || paths[0] != "/inference" {
		t.Fatalf("explicit /inference failed: got=%q err=%v paths=%v", got, err, paths)
	}
}

func TestSummarizePostsChatCompletionAndRefusesRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect/chat/completions" {
			http.Redirect(w, r, "/v1/chat/completions", http.StatusFound)
			return
		}
		if r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		var req struct {
			Model    string              `json:"model"`
			Messages []map[string]string `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Model != "llama3" || len(req.Messages) != 2 {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":" You are editing notes.md. "}}]}`)
	}))
	defer srv.Close()

	p := newPort(nil, srv.Client())
	got, err := p.Summarize(context.Background(), ports.VoiceSummaryConfig{
		BaseURL: srv.URL,
		Model:   "llama3",
	}, "Summarize briefly.", "notes.md\nhello")
	if err != nil {
		t.Fatalf("Summarize failed: %v", err)
	}
	if got != "You are editing notes.md." {
		t.Fatalf("got %q", got)
	}

	_, err = p.Summarize(context.Background(), ports.VoiceSummaryConfig{
		BaseURL: srv.URL + "/redirect",
		Model:   "llama3",
	}, "Summarize.", "text")
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("expected redirect refusal, got %v", err)
	}
}

func TestProbeAndPiperSampleRate(t *testing.T) {
	dir := t.TempDir()
	voicesDir := filepath.Join(dir, "voices")
	if err := os.MkdirAll(voicesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(voicesDir, "en_US-lessac.onnx")
	if err := os.WriteFile(model, []byte("onnx"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(model+".json", []byte(`{"audio":{"sample_rate":16000}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := piperSampleRate(model); got != 16000 {
		t.Fatalf("piperSampleRate = %d, want 16000", got)
	}

	bins := map[string]string{
		"arecord": "/usr/bin/arecord",
		"piper":   "/usr/bin/piper",
		"pw-cat":  "/usr/bin/pw-cat",
	}
	p := newPort(func(name string) (string, error) {
		if path, ok := bins[name]; ok {
			return path, nil
		}
		return "", errors.New("not found")
	}, nil)
	p.goos = "linux"

	caps := p.Probe(dir)
	if caps.Recorder != "arecord" || caps.Speaker != "piper" {
		t.Fatalf("Probe = %+v, want arecord + piper", caps)
	}

	delete(bins, "piper")
	bins["espeak-ng"] = "/usr/bin/espeak-ng"
	caps = p.Probe(dir)
	if caps.Speaker != "espeak" {
		t.Fatalf("fallback Probe = %+v, want espeak", caps)
	}
}

func TestWindowsRecorderAndSpeakerCommandConstruction(t *testing.T) {
	bins := map[string]string{
		"ffmpeg":     `C:\ffmpeg\bin\ffmpeg.exe`,
		"powershell": `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
	}
	p := newPort(func(name string) (string, error) {
		if path, ok := bins[name]; ok {
			return path, nil
		}
		return "", errors.New("not found")
	}, nil)
	p.goos = "windows"

	caps := p.Probe("")
	if caps.Recorder != "ffmpeg" || caps.Speaker != "sapi" {
		t.Fatalf("windows Probe = %+v, want ffmpeg + sapi", caps)
	}

	args := recorderArgs("ffmpeg", "Microphone (USB)")
	wantJoined := "-f dshow -i audio=Microphone (USB) -f s16le -ar 16000 -ac 1 -loglevel error pipe:1"
	if got := strings.Join(args, " "); got != wantJoined {
		t.Fatalf("ffmpeg args = %q, want %q", got, wantJoined)
	}

	defaultArgs := recorderArgs("ffmpeg", "")
	if !strings.Contains(strings.Join(defaultArgs, " "), "audio=default") {
		t.Fatalf("default ffmpeg args = %v, want audio=default", defaultArgs)
	}

	sapiArgs := speakerArgs("sapi", "Microsoft Zira")
	if len(sapiArgs) != 4 || sapiArgs[0] != "-NoProfile" || !strings.Contains(sapiArgs[3], "Console]::In.ReadToEnd()") {
		t.Fatalf("unexpected sapi args: %v", sapiArgs)
	}

	dir := t.TempDir()
	voicesDir := filepath.Join(dir, "voices")
	if err := os.MkdirAll(voicesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(voicesDir, "en.onnx"), []byte("onnx"), 0o644); err != nil {
		t.Fatal(err)
	}
	bins["piper"] = `C:\piper\piper.exe`
	caps = p.Probe(dir)
	if caps.Speaker != "piper" {
		t.Fatalf("windows piper Probe = %+v, want piper", caps)
	}
}
