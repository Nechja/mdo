package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func sse(w http.ResponseWriter, pieces ...map[string]any) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, p := range pieces {
		b, _ := json.Marshal(p)
		fmt.Fprintf(w, "data: %s\n\n", b)
		w.(http.Flusher).Flush()
	}
	io.WriteString(w, "data: [DONE]\n\n")
}

func delta(field, text string) map[string]any {
	return map[string]any{"choices": []any{map[string]any{"delta": map[string]any{field: text}}}}
}

func TestCheckReadsStreamedRepliesAndIgnoresReasoning(t *testing.T) {
	text := "会議メモ 📝: She dont like it. Fine text."
	s := serve(t, func(w http.ResponseWriter, _ *http.Request, _ recorded) {
		sse(w,
			delta("reasoning", `I think {"issues":[{"original":"Fine text","replacement":"Fine texts"}]} is wrong`),
			delta("content", "<think>more {\"issues\":[]}</think>\n```json\n{\"issues\":[{\"original\":\"She "),
			delta("content", "dont\",\"replacement\":\"She doesn't\",\"message\":\"Agreement\"}]}\n```"),
		)
	})
	issues, err := checker(t, s, nil).Check(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	wantFixes(t, fixes(t, text, issues), []fix{{"She dont", "She doesn't"}})
	if issues[0].Start != strings.Index(text, "She dont") {
		t.Errorf("Start = %d, want the byte offset after the CJK and emoji", issues[0].Start)
	}
}

func TestCheckReportsAnErrorSentInsideTheStream(t *testing.T) {
	s := serve(t, func(w http.ResponseWriter, _ *http.Request, _ recorded) {
		sse(w, delta("content", "{\"issues\":["), map[string]any{"error": map[string]any{"message": "model runner crashed"}})
	})
	_, err := checker(t, s, nil).Check(context.Background(), "Some text.")
	if KindOf(err) != KindServer || !strings.Contains(err.Error(), "model runner crashed") {
		t.Fatalf("err = %v, want a server error naming the crash", err)
	}
}

func TestCheckSendsOnlyParagraphsItHasNotSeen(t *testing.T) {
	s := answering(t, typoModel)
	c := checker(t, s, nil)
	first := "Intro with teh typo.\n\n```\ncode\n```\n\nMiddle is fine.\n\nLast has teh typo too.\n"
	if _, err := c.Check(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	asked := len(s.seen())
	edited := "A new opening line.\n\n" + strings.Replace(first, "Middle is fine.", "Middle is teh changed.", 1)
	issues, err := c.Check(context.Background(), edited)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 3 {
		t.Fatalf("got %d issues, want the two cached ones plus the new one", len(issues))
	}
	for _, is := range issues {
		if edited[is.Start:is.End] != "teh" {
			t.Fatalf("cached issue maps to %q after the text moved", edited[is.Start:is.End])
		}
	}
	var sent []string
	for _, r := range s.seen()[asked:] {
		sent = append(sent, r.user)
	}
	sort.Strings(sent)
	if len(sent) != 2 || !strings.Contains(sent[0], "A new opening line.") || !strings.Contains(sent[1], "Middle is teh changed.") {
		t.Fatalf("second check sent %q; want only the new and the changed paragraph", sent)
	}
	for _, chunk := range sent {
		if strings.Contains(chunk, "Intro with") || strings.Contains(chunk, "Last has") {
			t.Fatalf("an unchanged paragraph was sent again: %q", chunk)
		}
	}
}

func TestCheckStepsDownTheReasoningEffortTheServerRejects(t *testing.T) {
	var mu sync.Mutex
	var efforts []any
	s := serve(t, func(w http.ResponseWriter, _ *http.Request, req recorded) {
		mu.Lock()
		efforts = append(efforts, req.body["reasoning_effort"])
		mu.Unlock()
		if effort, _ := req.body["reasoning_effort"].(string); effort == "none" {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"invalid reasoning_effort \"none\""}}`)
			return
		}
		io.WriteString(w, completion(typoModel(req.user)))
	})
	c := checker(t, s, func(cfg *Config) { cfg.Reasoning = "none" })
	for _, text := range []string{"I saw teh cat.", "I saw teh dog."} {
		issues, err := c.Check(context.Background(), text)
		if err != nil || len(issues) != 1 {
			t.Fatalf("%q: issues=%v err=%v", text, issues, err)
		}
	}
	if got := fmt.Sprint(efforts); got != "[none low low]" {
		t.Fatalf("reasoning_effort sent %s; want none, then low for every later request", got)
	}
}

func TestQueuedRequestStaysAliveWhileTheServerAnswersAnother(t *testing.T) {
	serial := make(chan struct{}, 1)
	s := serve(t, func(w http.ResponseWriter, r *http.Request, req recorded) {
		select {
		case serial <- struct{}{}:
		case <-r.Context().Done():
			return
		}
		defer func() { <-serial }()
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 0; i < 6; i++ {
			b, _ := json.Marshal(delta("reasoning", "hmm "))
			fmt.Fprintf(w, "data: %s\n\n", b)
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
		b, _ := json.Marshal(delta("content", typoModel(req.user)))
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
	})
	c := checker(t, s, func(cfg *Config) {
		cfg.Timeout, cfg.ColdStart, cfg.MaxChunkBytes = 200*time.Millisecond, time.Millisecond, 64
	})
	text := "First paragraph has teh typo in it.\n\n```\nx\n```\n\nSecond paragraph has teh typo too."
	issues, err := c.Check(context.Background(), text)
	if err != nil {
		t.Fatalf("the request queued behind a busy one timed out: %v", err)
	}
	if len(issues) != 2 || len(s.seen()) != 2 {
		t.Fatalf("got %d issues from %d requests, want 2 from 2", len(issues), len(s.seen()))
	}
}

func TestFirstRequestGetsColdStartGraceUntilTheModelHasAnswered(t *testing.T) {
	release := make(chan struct{})
	s := serve(t, func(w http.ResponseWriter, r *http.Request, req recorded) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		io.WriteString(w, completion(typoModel(req.user)))
	})
	c := checker(t, s, func(cfg *Config) {
		cfg.Timeout, cfg.ColdStart, cfg.ColdAfter = 50*time.Millisecond, time.Minute, time.Hour
	})
	if c.Warm() {
		t.Fatal("a new checker claims the model is warm")
	}
	time.AfterFunc(300*time.Millisecond, func() { close(release) })
	if _, err := c.Check(context.Background(), "I saw teh cat."); err != nil {
		t.Fatalf("a slow first answer within the cold-start grace failed: %v", err)
	}
	if !c.Warm() {
		t.Fatal("the checker is not warm after the model answered")
	}

	stalled := hang(t)
	warm := checker(t, stalled, func(cfg *Config) { cfg.Timeout, cfg.ColdStart = 50*time.Millisecond, time.Minute })
	warm.answered()
	began := time.Now()
	if _, err := warm.Check(context.Background(), "I saw teh cat."); KindOf(err) != KindTimeout || time.Since(began) > 5*time.Second {
		t.Fatalf("a warm checker waited %v and got %v; want a prompt timeout", time.Since(began), err)
	}

	cooled := checker(t, stalled, func(cfg *Config) { cfg.ColdAfter = time.Minute })
	cooled.lastAnswer.Store(time.Now().Add(-time.Hour).UnixNano())
	if cooled.Warm() {
		t.Fatal("the checker still counts as warm after the server's idle unload time")
	}
}

func TestLocatorTrimsSyntaxAndDropsFixesThatDuplicateWords(t *testing.T) {
	text := "- call the landlord\n\nThe deadline moved, we wait. I saw a dog. We need data dog food."
	s := answering(t, func(string) string {
		return `{"issues":[
			{"original":"- call the landlord","replacement":"- Call the landlord","message":"capital"},
			{"original":"deadline moved","replacement":"The deadline moved","message":"article that is already there"},
			{"original":"moved, we","replacement":"moved; we","message":"comma splice"},
			{"original":"dog.","replacement":"a dog.","message":"article that is already there"},
			{"original":"dog food","replacement":"a dog food","message":"article after data"}]}`
	})
	issues, err := checker(t, s, nil).Check(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	wantFixes(t, fixes(t, text, issues), []fix{{"call the landlord", "Call the landlord"}, {"moved, we", "moved; we"}, {"dog food", "a dog food"}})
}

func TestCheckAsksForLowEffortWhenAModelThinksDespiteNone(t *testing.T) {
	var mu sync.Mutex
	var efforts []any
	s := serve(t, func(w http.ResponseWriter, _ *http.Request, req recorded) {
		mu.Lock()
		efforts = append(efforts, req.body["reasoning_effort"])
		mu.Unlock()
		sse(w, delta("reasoning", "Let me think about this at length."), delta("content", typoModel(req.user)))
	})
	c := checker(t, s, func(cfg *Config) { cfg.Reasoning = "none" })
	for _, text := range []string{"I saw teh cat.", "I saw teh dog.", "I saw teh bird."} {
		if issues, err := c.Check(context.Background(), text); err != nil || len(issues) != 1 {
			t.Fatalf("%q: issues=%v err=%v", text, issues, err)
		}
	}
	if got := fmt.Sprint(efforts); got != "[none low low]" {
		t.Fatalf("reasoning_effort sent %s; want low once the model was seen thinking", got)
	}
}
