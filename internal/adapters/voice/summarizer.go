package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"mdoffice/internal/ports"
)

func (p *Port) Summarize(ctx context.Context, cfg ports.VoiceSummaryConfig, instructions, text string) (string, error) {
	base, err := normalizeBaseURL(cfg.BaseURL)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return "", fmt.Errorf("no summary model configured")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultSummaryTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	payload, err := json.Marshal(map[string]any{
		"model":       cfg.Model,
		"temperature": 0.2,
		"stream":      false,
		"messages": []map[string]string{
			{"role": "system", "content": instructions},
			{"role": "user", "content": text},
		},
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("summary server returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}

	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("invalid summary response: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("summary server returned no choices")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}
