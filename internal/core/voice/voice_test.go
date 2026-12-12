package voice

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func TestPCMAndWAVRoundTrip(t *testing.T) {
	in := []float32{0, 0.5, -0.5, 1.0, -1.0}
	wav := EncodeWAV(in, SampleRate)
	if len(wav) != 44+len(in)*2 {
		t.Fatalf("wav len = %d, want %d", len(wav), 44+len(in)*2)
	}
	if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		t.Fatalf("invalid WAV header: %q / %q", wav[0:4], wav[8:12])
	}
	if sr := binary.LittleEndian.Uint32(wav[24:28]); sr != SampleRate {
		t.Fatalf("sample rate = %d, want %d", sr, SampleRate)
	}
	got := DecodePCM16LE(wav[44:])
	if len(got) != len(in) {
		t.Fatalf("decoded len = %d, want %d", len(got), len(in))
	}
	for i := range in {
		if math.Abs(float64(got[i]-in[i])) > 0.001 {
			t.Errorf("sample[%d] = %f, want %f", i, got[i], in[i])
		}
	}
}

func TestTrimSilenceDropsSilenceAndShortClips(t *testing.T) {
	silent := make([]float32, SampleRate)
	if got := TrimSilence(silent, SampleRate); got != nil {
		t.Fatalf("silent clip returned %d samples, want nil", len(got))
	}

	short := make([]float32, SampleRate/10)
	for i := range short {
		short[i] = 0.25
	}
	if got := TrimSilence(short, SampleRate); got != nil {
		t.Fatalf("too-short clip returned %d samples, want nil", len(got))
	}

	buf := make([]float32, SampleRate*3)
	for i := SampleRate; i < SampleRate*2; i++ {
		buf[i] = 0.2 * float32(math.Sin(2*math.Pi*440*float64(i)/SampleRate))
	}
	trimmed := TrimSilence(buf, SampleRate)
	if len(trimmed) == 0 || len(trimmed) >= len(buf) {
		t.Fatalf("trimmed len = %d, want 0 < len < %d", len(trimmed), len(buf))
	}
}

func TestDropHallucinationsFiltersArtifactsAndLoops(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Thank you for watching.", ""},
		{"[BLANK_AUDIO]", ""},
		{"hello hello hello hello hello hello hello hello hello", ""},
		{"The quick brown fox.\nThe quick brown fox.", "The quick brown fox."},
		{"Remember to buy milk today.", "Remember to buy milk today."},
	}
	for _, c := range cases {
		if got := DropHallucinations(c.in); got != c.want {
			t.Errorf("DropHallucinations(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCleanForSpeechAndBuildScreenSummaryInput(t *testing.T) {
	raw := "\x1b[32m## **Title**\x1b[0m\n──────────\n│ `hello world` │\n   \n● • ▌"
	got := CleanForSpeech(raw)
	want := "Title\nhello world"
	if got != want {
		t.Fatalf("CleanForSpeech = %q, want %q", got, want)
	}

	long := strings.Repeat("line of text here\n", 400)
	summary := BuildScreenSummaryInput(long, 100)
	if len(summary) > 100 {
		t.Fatalf("summary len = %d, want <= 100", len(summary))
	}
	if !strings.HasPrefix(summary, "line of text here") {
		t.Fatalf("summary not newline-aligned: %q", summary)
	}
}
