package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type Model struct {
	ID   string
	Size string
}

func (c *Checker) ListModels(ctx context.Context) ([]string, error) {
	models, err := c.Models(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(models))
	for i, m := range models {
		names[i] = m.ID
	}
	return names, nil
}

func (c *Checker) Models(ctx context.Context) ([]Model, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	status, body, err := c.do(ctx, ctx, http.MethodGet, "/models", nil, min(c.cfg.Timeout, metaTimeout))
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, c.statusError(status, body)
	}
	var env struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.Data == nil {
		return nil, &Error{Kind: KindServer, Message: "no model list at " + c.base + " (should the URL end in /v1?)", Err: err}
	}
	tags := c.ollamaTags(ctx)
	models := make([]Model, 0, len(env.Data))
	for _, m := range env.Data {
		tag := tags[m.ID]
		if m.ID == "" || tag.embedding || strings.Contains(strings.ToLower(m.ID), "embed") {
			continue
		}
		models = append(models, Model{ID: m.ID, Size: tag.size})
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	return models, nil
}

type ollamaTag struct {
	size      string
	embedding bool
}

func (c *Checker) ollamaTags(ctx context.Context) map[string]ollamaTag {
	root, found := strings.CutSuffix(c.base, "/v1")
	if !found {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, min(c.cfg.Timeout, metaTimeout))
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+"/api/tags", nil)
	if err != nil {
		return nil
	}
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var env struct {
		Models []struct {
			Name    string `json:"name"`
			Details struct {
				Families      []string `json:"families"`
				Family        string   `json:"family"`
				ParameterSize string   `json:"parameter_size"`
			} `json:"details"`
		} `json:"models"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, maxReplySize)).Decode(&env) != nil {
		return nil
	}
	tags := map[string]ollamaTag{}
	for _, m := range env.Models {
		tag := ollamaTag{size: m.Details.ParameterSize}
		for _, family := range append(m.Details.Families, m.Details.Family) {
			tag.embedding = tag.embedding || strings.Contains(strings.ToLower(family), "bert")
		}
		tags[m.Name] = tag
	}
	return tags
}

func (c *Checker) Ping(ctx context.Context) error {
	models, err := c.ListModels(ctx)
	if err != nil || c.cfg.Model == "" {
		return err
	}
	for _, m := range models {

		if m == c.cfg.Model || m == c.cfg.Model+":latest" || m+":latest" == c.cfg.Model {
			return nil
		}
	}
	return &Error{Kind: KindModelNotFound, Message: c.modelNotFoundMessage()}
}

type ProbeTarget struct {
	Name    string
	BaseURL string
	APIKey  string
}

type Server struct {
	Name    string
	BaseURL string
	Models  []Model
}

func DefaultProbeTargets() []ProbeTarget {
	return []ProbeTarget{
		{Name: "Ollama", BaseURL: "http://localhost:11434/v1"},
		{Name: "LM Studio", BaseURL: "http://localhost:1234/v1"},
		{Name: "llama.cpp", BaseURL: "http://localhost:8080/v1"},
	}
}

func Detect(ctx context.Context, targets []ProbeTarget) []Server {
	if targets == nil {
		targets = DefaultProbeTargets()
	}
	found := make([]*Server, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Go(func() {
			c, err := New(Config{BaseURL: t.BaseURL, APIKey: t.APIKey, Timeout: 1500 * time.Millisecond})
			if err != nil {
				return
			}
			models, err := c.Models(ctx)
			if err != nil {
				return
			}
			found[i] = &Server{Name: t.Name, BaseURL: c.BaseURL(), Models: models}
		})
	}
	wg.Wait()
	var out []Server
	for _, s := range found {
		if s != nil {
			out = append(out, *s)
		}
	}
	return out
}
