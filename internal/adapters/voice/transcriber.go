package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	corevoice "mdoffice/internal/core/voice"
	"mdoffice/internal/ports"
)

var errRedirect = errors.New("redirect refused")

type httpStatusError struct {
	label  string
	status int
	body   string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("%s server returned HTTP %d: %s", e.label, e.status, e.body)
}

func refuseRedirect(req *http.Request, _ []*http.Request) error {
	return fmt.Errorf("%w to %s", errRedirect, req.URL.Redacted())
}

func normalizeBaseURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s != "" && !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	s = strings.TrimRight(s, "/")
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("invalid server URL %q", raw)
	}
	if strings.Trim(u.Path, "/") == "" && u.RawQuery == "" {
		s += "/v1"
	}
	return s, nil
}

func (p *Port) postRequest(ctx context.Context, endpoint, contentType, apiKey string, body io.Reader, timeout, fallback time.Duration, label string) ([]byte, error) {
	if timeout <= 0 {
		timeout = fallback
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &httpStatusError{
			label:  label,
			status: resp.StatusCode,
			body:   strings.TrimSpace(string(data)),
		}
	}
	return data, nil
}

func (p *Port) Transcribe(ctx context.Context, cfg ports.VoiceSTTConfig, audio []float32) (string, error) {
	if len(audio) == 0 {
		return "", nil
	}
	base, err := normalizeBaseURL(cfg.BaseURL)
	if err != nil {
		return "", err
	}
	var body bytes.Buffer
	contentType, err := encodeTranscriptionMultipart(&body, cfg, corevoice.EncodeWAV(audio, corevoice.SampleRate))
	if err != nil {
		return "", err
	}
	payload := body.Bytes()
	endpoint, fallback := transcriptionEndpoints(base)
	data, err := p.postRequest(ctx, endpoint, contentType, cfg.APIKey, bytes.NewReader(payload), cfg.Timeout, defaultSTTTimeout, "transcription")
	if err != nil && fallback != "" {
		var statusErr *httpStatusError
		if errors.As(err, &statusErr) && statusErr.status == http.StatusNotFound {
			data, err = p.postRequest(ctx, fallback, contentType, cfg.APIKey, bytes.NewReader(payload), cfg.Timeout, defaultSTTTimeout, "transcription")
		}
	}
	if err != nil {
		return "", err
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("invalid transcription response: %w", err)
	}
	return strings.TrimSpace(out.Text), nil
}

func encodeTranscriptionMultipart(dst *bytes.Buffer, cfg ports.VoiceSTTConfig, wav []byte) (string, error) {
	mw := multipart.NewWriter(dst)
	part, err := mw.CreateFormFile("file", "audio.wav")
	if err != nil {
		return "", err
	}
	if _, err := part.Write(wav); err != nil {
		return "", err
	}
	if cfg.Model != "" {
		_ = mw.WriteField("model", cfg.Model)
	}
	if cfg.Language != "" {
		_ = mw.WriteField("language", cfg.Language)
	}
	if cfg.Prompt != "" {
		_ = mw.WriteField("prompt", cfg.Prompt)
	}
	_ = mw.WriteField("response_format", "json")
	_ = mw.WriteField("temperature", "0")
	if err := mw.Close(); err != nil {
		return "", err
	}
	return mw.FormDataContentType(), nil
}

func transcriptionEndpoints(base string) (primary, fallback string) {
	if strings.HasSuffix(base, "/inference") || strings.HasSuffix(base, "/audio/transcriptions") {
		return base, ""
	}
	root := strings.TrimSuffix(base, "/v1")
	return base + "/audio/transcriptions", root + "/inference"
}
