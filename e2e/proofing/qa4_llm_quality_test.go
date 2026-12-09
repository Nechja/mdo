package proofing

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/adapters/llm"
)

const defaultLLMModel = "gemma4:e4b"

func llmServer(t testing.TB) string {
	t.Helper()
	url := strings.TrimSpace(os.Getenv("MDO_E2E_LLM_URL"))
	if url == "" {
		t.Skip("MDO_E2E_LLM_URL is not set; real-model tests are opt-in")
	}
	return url
}

func llmModel() string {
	if m := strings.TrimSpace(os.Getenv("MDO_E2E_LLM_MODEL")); m != "" {
		return m
	}
	return defaultLLMModel
}

func llmModels() []string {
	var out []string
	for _, m := range strings.Split(os.Getenv("MDO_E2E_LLM_MODELS"), ",") {
		if m = strings.TrimSpace(m); m != "" {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		out = []string{llmModel()}
	}
	return out
}

func llmReasoning() string {
	if os.Getenv("MDO_E2E_LLM_THINKING") == "1" {
		return ""
	}
	return "none"
}

type llmRun struct {
	model       string
	cold, total time.Duration
	score       llmScore
	err         error
}

func runCorpus(t *testing.T, base, model string) llmRun {
	t.Helper()
	c, err := llm.New(llm.Config{BaseURL: base, Model: model, Timeout: 30 * time.Second, Reasoning: llmReasoning()})
	if err != nil {
		t.Fatal(err)
	}
	run := llmRun{model: model}
	ctx := context.Background()
	began := time.Now()
	if _, err := c.Check(ctx, "She dont like apples."); err != nil {
		run.err = err
		return run
	}
	run.cold = time.Since(began)
	doc, placed := corpusDocument(llmCorpus)
	began = time.Now()
	issues, err := c.Check(ctx, doc)
	run.total = time.Since(began)
	if err != nil && llm.KindOf(err) != llm.KindBadOutput {
		run.err = err
		return run
	}
	if err != nil {
		t.Logf("%s: %v", model, err)
	}
	run.score = scoreCorpus(doc, placed, issues)
	return run
}

func (r llmRun) row() string {
	s := r.score
	if r.err != nil {
		return fmt.Sprintf("| %s | error: %v |", r.model, r.err)
	}
	return fmt.Sprintf("| %s | %d/%d (%.0f%%) | %.0f%% | %d | %d | %d | %d/%d | %d | %.1fs | %.1fs |",
		r.model, s.found, s.expected, 100*s.recall(), 100*s.precision(), s.cleanIssues, s.syntaxHits, s.badSpans,
		s.fixesRight, s.found, s.keepBroken, r.cold.Seconds(), r.total.Seconds())
}

func TestQA4LLMCorpusQuality(t *testing.T) {
	base := llmServer(t)
	var rows []string
	for _, model := range llmModels() {
		run := runCorpus(t, base, model)
		rows = append(rows, run.row())
		s := run.score
		for _, m := range s.misses {
			t.Logf("%s missed %s", model, m)
		}
		for _, fp := range s.falsePositives {
			t.Logf("%s false positive %s", model, fp)
		}
		for _, w := range s.syntax {
			t.Logf("%s touched syntax %s", model, w)
		}
		for _, w := range s.wrongFixes {
			t.Logf("%s wrong fix %s", model, w)
		}
		if run.err != nil {
			t.Errorf("%s: %v", model, run.err)
			continue
		}
		if s.syntaxHits > 0 || s.keepBroken > 0 || s.badSpans > 0 {
			t.Errorf("%s touched markdown syntax %d times, broke %d protected fragments, %d bad spans", model, s.syntaxHits, s.keepBroken, s.badSpans)
		}
		if s.recall() < 0.8 {
			t.Errorf("%s recall %.0f%% is below the 80%% floor", model, 100*s.recall())
		}
		if s.precision() < 0.85 {
			t.Errorf("%s precision %.0f%% is below the 85%% floor", model, 100*s.precision())
		}
		if s.cleanIssues > 2 {
			t.Errorf("%s flagged %d issues in clean paragraphs", model, s.cleanIssues)
		}
		if s.found > 0 && float64(s.fixesRight)/float64(s.found) < 0.7 {
			t.Errorf("%s: only %d of %d found errors have a fix that corrects them", model, s.fixesRight, s.found)
		}
	}
	t.Logf("\n| model | recall | precision | clean FPs | syntax hits | bad spans | right fixes | protected broken | cold | corpus |\n|---|---|---|---|---|---|---|---|---|---|\n%s", strings.Join(rows, "\n"))
}

func TestQA4LLMReasoningModelWorksWithinTheDefaultTimeout(t *testing.T) {
	base := llmServer(t)
	model := strings.TrimSpace(os.Getenv("MDO_E2E_LLM_REASONING_MODEL"))
	if model == "" {
		model = "deepseek-r1:8b"
	}
	c, err := llm.New(llm.Config{BaseURL: base, Model: model, Timeout: 30 * time.Second, Reasoning: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Ping(context.Background()); err != nil {
		t.Skipf("%s is not available: %v", model, err)
	}
	cases := []llmCase{llmCorpus[1], llmCorpus[3], llmCorpus[23], llmCorpus[37]}
	doc, placed := corpusDocument(cases)
	began := time.Now()
	issues, err := c.Check(context.Background(), doc)
	took := time.Since(began)
	if err != nil {
		t.Fatalf("%s failed after %v: %v", model, took, err)
	}
	s := scoreCorpus(doc, placed, issues)
	t.Logf("%s: found %d/%d, %d issues, %d in clean text, %d syntax hits, %v", model, s.found, s.expected, s.issues, s.cleanIssues, s.syntaxHits, took)
	for _, m := range append(append(s.misses, s.falsePositives...), s.wrongFixes...) {
		t.Logf("%s: %s", model, m)
	}
	if s.found < s.expected-1 || s.syntaxHits > 0 || s.badSpans > 0 {
		t.Errorf("%s found %d of %d errors with %d syntax hits and %d bad spans", model, s.found, s.expected, s.syntaxHits, s.badSpans)
	}
}
