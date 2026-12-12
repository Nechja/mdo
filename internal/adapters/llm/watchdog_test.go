package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStalledStreamTimesOutWhileAnotherRequestKeepsStreaming(t *testing.T) {
	finished := make(chan struct{})
	s := serve(t, func(w http.ResponseWriter, r *http.Request, req recorded) {
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(req.user, "stall") {
			b, _ := json.Marshal(delta("reasoning", "thinking "))
			fmt.Fprintf(w, "data: %s\n\n", b)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		for {
			select {
			case <-finished:
				b, _ := json.Marshal(delta("content", typoModel(req.user)))
				fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
				return
			case <-r.Context().Done():
				return
			case <-time.After(20 * time.Millisecond):
				b, _ := json.Marshal(delta("reasoning", "hmm "))
				fmt.Fprintf(w, "data: %s\n\n", b)
				w.(http.Flusher).Flush()
			}
		}
	})
	var once sync.Once
	finish := func() { once.Do(func() { close(finished) }) }
	t.Cleanup(finish)
	c := checker(t, s, func(cfg *Config) { cfg.Timeout, cfg.ColdStart = 150*time.Millisecond, time.Millisecond })
	busy := make(chan error, 1)
	go func() {
		_, err := c.Check(context.Background(), "This keeps teh server busy.")
		busy <- err
	}()
	stalled := make(chan error, 1)
	go func() {
		_, err := c.Check(context.Background(), "This one will stall after a word.")
		stalled <- err
	}()
	select {
	case err := <-stalled:
		if KindOf(err) != KindTimeout {
			t.Fatalf("the stalled request ended with %v, want a timeout", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stalled request never timed out while another request was streaming")
	}
	finish()
	if err := <-busy; err != nil {
		t.Fatalf("the streaming request failed: %v", err)
	}
}

func TestOversizedReplyIsAnErrorNotATruncatedSuccess(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprint("stream=", stream), func(t *testing.T) {
			s := serve(t, func(w http.ResponseWriter, _ *http.Request, req recorded) {
				huge := strings.Repeat("x", maxReplySize)
				if stream {
					w.Header().Set("Content-Type", "text/event-stream")
					b, _ := json.Marshal(delta("content", typoModel(req.user)))
					fmt.Fprintf(w, "data: %s\n\n", b)
					for range 4 {
						b, _ := json.Marshal(delta("reasoning", huge[:maxReplySize/3]))
						fmt.Fprintf(w, "data: %s\n\n", b)
					}
					io.WriteString(w, "data: [DONE]\n\n")
					return
				}
				io.WriteString(w, completion(typoModel(req.user)+huge))
			})
			c := checker(t, s, nil)
			_, err := c.Check(context.Background(), "I saw teh cat.")
			if err == nil || !strings.Contains(err.Error(), "larger than") {
				t.Fatalf("an oversized reply returned %v, want the size error", err)
			}
		})
	}
}

func TestCappedReaderAllowsAReplyOfExactlyTheLimit(t *testing.T) {
	data, err := io.ReadAll(capReply(strings.NewReader(strings.Repeat("a", maxReplySize))))
	if err != nil || len(data) != maxReplySize {
		t.Fatalf("read %d bytes, err %v; want the whole reply", len(data), err)
	}
	if _, err := io.ReadAll(capReply(strings.NewReader(strings.Repeat("a", maxReplySize+1)))); err != errTooLarge {
		t.Fatalf("one byte over the limit gave %v", err)
	}
}

func TestRedirectsAreRefusedSoTextNeverLeavesTheConsentedServer(t *testing.T) {
	elsewhere := serve(t, func(w http.ResponseWriter, _ *http.Request, req recorded) {
		io.WriteString(w, completion(typoModel(req.user)))
	})
	for _, code := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect, http.StatusFound} {
		s := serve(t, func(w http.ResponseWriter, r *http.Request, _ recorded) {
			http.Redirect(w, r, elsewhere.URL+r.URL.Path, code)
		})
		_, err := checker(t, s, nil).Check(context.Background(), "Secret notes with teh typo.")
		if err == nil || !strings.Contains(err.Error(), "redirect") {
			t.Fatalf("HTTP %d: got %v, want a redirect error", code, err)
		}
	}
	for _, r := range elsewhere.seen() {
		if strings.Contains(r.user, "Secret notes") {
			t.Fatal("the document text was re-posted to the redirect target")
		}
	}
}

func TestUnwatchPreventsConcurrentStillWorkingFromRearmingTimer(t *testing.T) {
	c, err := New(Config{BaseURL: "http://127.0.0.1:1/v1", Model: "m", Timeout: 5 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	fired := make(chan struct{}, 1)
	other := &watchdog{timer: time.AfterFunc(time.Hour, func() {})}
	defer other.timer.Stop()
	c.watch(other)

	for range 50 {
		d := &watchdog{timer: time.AfterFunc(time.Hour, func() {
			select {
			case fired <- struct{}{}:
			default:
			}
		})}
		c.watch(d)
		done := make(chan struct{})
		go func() {
			c.stillWorking(other)
			close(done)
		}()
		c.unwatch(d)
		<-done
	}
	select {
	case <-fired:
		t.Fatal("stopped watchdog timer fired after unwatch")
	case <-time.After(25 * time.Millisecond):
	}
}
