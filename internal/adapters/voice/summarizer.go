package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	data, err := p.postRequest(ctx, base+"/chat/completions", "application/json", cfg.APIKey, bytes.NewReader(payload), cfg.Timeout, defaultSummaryTimeout, "summary")
	if err != nil {
		return "", err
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
