package proofing

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

type reply int

const (
	replyIssues reply = iota
	replyGarbage
	replyMissingModel
	replyStreamedThinking
)

type fakeModelServer struct {
	t      testing.TB
	srv    *httptest.Server
	mu     sync.Mutex
	models []string
	key    string
	reply  reply
	gate   chan struct{}
	lists  chan struct{}
	chats  int
	texts  []string
	auths  []string
	tags   string
	only   string
	effort []string
}

type knownIssue struct{ original, replacement, message string }

var knownIssues = []knownIssue{
	{"She dont", "She doesn't", "Subject-verb agreement"},
	{"their going", "they're going", "Their versus they're"},
	{"could of", "could have", "Use “have” after could"},
}

func newFakeModelServer(t testing.TB, models ...string) *fakeModelServer {
	t.Helper()
	f := &fakeModelServer{t: t, models: models}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", f.listModels)
	mux.HandleFunc("/v1/chat/completions", f.chat)
	mux.HandleFunc("/api/tags", f.listTags)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(func() {
		f.release()
		f.releaseLists()
		f.srv.Close()
	})
	return f
}

func (f *fakeModelServer) base() string { return f.srv.URL + "/v1" }

func (f *fakeModelServer) efforts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.effort...)
}

func (f *fakeModelServer) holdOnly(marker string) {
	f.mu.Lock()
	f.only = marker
	f.mu.Unlock()
	f.hold()
}

func (f *fakeModelServer) sentSince(n int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.texts[n:]...)
}

func (f *fakeModelServer) host() string { return strings.TrimPrefix(f.srv.URL, "http://") }

func (f *fakeModelServer) hold() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gate = make(chan struct{})
}

func (f *fakeModelServer) release() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gate != nil {
		close(f.gate)
		f.gate = nil
	}
}

func (f *fakeModelServer) holdLists() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists = make(chan struct{})
}

func (f *fakeModelServer) releaseLists() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.lists != nil {
		close(f.lists)
		f.lists = nil
	}
}

func (f *fakeModelServer) answer(r reply) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reply = r
}

func (f *fakeModelServer) chatCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.chats
}

func (f *fakeModelServer) sent() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.texts, "\n")
}

func (f *fakeModelServer) lastAuth() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.auths) == 0 {
		return ""
	}
	return f.auths[len(f.auths)-1]
}

func (f *fakeModelServer) authorized(w http.ResponseWriter, r *http.Request) bool {
	f.mu.Lock()
	key := f.key
	f.auths = append(f.auths, r.Header.Get("Authorization"))
	f.mu.Unlock()
	if key == "" || r.Header.Get("Authorization") == "Bearer "+key {
		return true
	}
	w.WriteHeader(http.StatusUnauthorized)
	fmt.Fprint(w, `{"error":{"message":"invalid api key"}}`)
	return false
}

func wait(gate chan struct{}, r *http.Request) {
	if gate == nil {
		return
	}
	select {
	case <-gate:
	case <-r.Context().Done():
	}
}

func (f *fakeModelServer) listModels(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	gate := f.lists
	f.mu.Unlock()
	wait(gate, r)
	if !f.authorized(w, r) {
		return
	}
	type entry struct {
		ID string `json:"id"`
	}
	data := []entry{}
	for _, m := range f.models {
		data = append(data, entry{ID: m})
	}
	json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
}

func (f *fakeModelServer) chat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Effort   *string `json:"reasoning_effort"`
		Model    string  `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	text := req.Messages[len(req.Messages)-1].Content
	f.mu.Lock()
	f.chats++
	f.texts = append(f.texts, text)
	effort := "absent"
	if req.Effort != nil {
		effort = *req.Effort
	}
	f.effort = append(f.effort, effort)
	gate, mode := f.gate, f.reply
	if f.only != "" && !strings.Contains(text, f.only) {
		gate = nil
	}
	f.mu.Unlock()
	wait(gate, r)
	if !f.authorized(w, r) {
		return
	}
	switch mode {
	case replyMissingModel:
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, `{"error":{"message":"model '%s' not found"}}`, req.Model)
		return
	case replyGarbage:
		f.reply200(w, "What a lovely piece of writing! I would not change a thing.")
		return
	}
	type issue struct {
		Original    string `json:"original"`
		Replacement string `json:"replacement"`
		Message     string `json:"message"`
	}
	issues := []issue{}
	for _, k := range knownIssues {
		if strings.Contains(text, k.original) {
			issues = append(issues, issue{k.original, k.replacement, k.message})
		}
	}
	content, _ := json.Marshal(map[string]any{"issues": issues})
	if mode == replyStreamedThinking {
		f.stream(w, "<think>\nThe user wrote {\"issues\":[]} maybe.\n</think>\nHere you go:\n```json\n"+string(content)+"\n```")
		return
	}
	f.reply200(w, string(content))
}

func (f *fakeModelServer) stream(w http.ResponseWriter, content string) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	for len(content) > 0 {
		n := min(7, len(content))
		for n < len(content) && !utf8.RuneStart(content[n]) {
			n++
		}
		piece, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"delta": map[string]string{"content": content[:n]}}}})
		fmt.Fprintf(w, "data: %s\n\n", piece)
		if flusher != nil {
			flusher.Flush()
		}
		content = content[n:]
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func (f *fakeModelServer) listTags(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	tags := f.tags
	f.mu.Unlock()
	if tags == "" {
		http.NotFound(w, r)
		return
	}
	fmt.Fprint(w, tags)
}

func (f *fakeModelServer) reply200(w http.ResponseWriter, content string) {
	json.NewEncoder(w).Encode(map[string]any{
		"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": content}}},
	})
}

func closedPort(t testing.TB) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	return addr
}

func modelConfig(base, model string, extra ...string) string {
	return "[grammar]\nenabled = true\nprovider = \"openai-compatible\"\nbase_url = \"" + base + "\"\nmodel = \"" + model + "\"\n" + strings.Join(extra, "")
}
