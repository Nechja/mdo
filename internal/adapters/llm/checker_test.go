package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"mdoffice/internal/ports"
)

type recorded struct {
	path   string
	auth   string
	body   map[string]any
	user   string
	system string
}

type modelServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []recorded
}

func (s *modelServer) seen() []recorded {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recorded(nil), s.requests...)
}

func completion(content string) string {
	b, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": content}}},
	})
	return string(b)
}

func serve(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, req recorded)) *modelServer {
	t.Helper()
	s := &modelServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := recorded{path: r.URL.Path, auth: r.Header.Get("Authorization")}
		raw, _ := io.ReadAll(r.Body)
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &rec.body)
			if msgs, ok := rec.body["messages"].([]any); ok {
				for _, m := range msgs {
					mm, _ := m.(map[string]any)
					content, _ := mm["content"].(string)
					switch mm["role"] {
					case "user":
						rec.user = content
					case "system":
						rec.system = content
					}
				}
			}
		}
		s.mu.Lock()
		s.requests = append(s.requests, rec)
		s.mu.Unlock()
		handler(w, r, rec)
	}))
	t.Cleanup(s.Close)
	return s
}

func answering(t *testing.T, answer func(user string) string) *modelServer {
	return serve(t, func(w http.ResponseWriter, _ *http.Request, req recorded) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, completion(answer(req.user)))
	})
}

func checker(t *testing.T, s *modelServer, mod func(*Config)) *Checker {
	t.Helper()
	cfg := Config{BaseURL: s.URL + "/v1", Model: "llama3.2", Timeout: 5 * time.Second}
	if mod != nil {
		mod(&cfg)
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type fix struct{ original, replacement string }

func fixes(t *testing.T, text string, issues []ports.GrammarIssue) []fix {
	t.Helper()
	var out []fix
	prevEnd := 0
	for _, is := range issues {
		if is.Start < prevEnd || is.End <= is.Start || is.End > len(text) {
			t.Fatalf("range [%d,%d) is out of order, empty or out of bounds", is.Start, is.End)
		}
		if is.Message == "" {
			t.Errorf("issue at %d has no message", is.Start)
		}
		prevEnd = is.End
		out = append(out, fix{text[is.Start:is.End], is.Replacement})
	}
	return out
}

func wantFixes(t *testing.T, got, want []fix) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestCheckWellBehavedJSONAndRequestShape(t *testing.T) {
	text := "Ünïcödé first. She dont like it.\n\nTheir going home."
	s := answering(t, func(string) string {
		return `{"issues":[
			{"original":"She dont","replacement":"She doesn't","message":"Agreement"},
			{"original":"Their going","replacement":"They're going","message":"Wrong word"}]}`
	})
	c := checker(t, s, func(cfg *Config) { cfg.APIKey = "sekrit" })
	issues, err := c.Check(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	wantFixes(t, fixes(t, text, issues), []fix{{"She dont", "She doesn't"}, {"Their going", "They're going"}})
	if issues[0].Message != "Agreement" {
		t.Errorf("message = %q", issues[0].Message)
	}

	reqs := s.seen()
	if len(reqs) != 1 {
		t.Fatalf("made %d requests, want 1", len(reqs))
	}
	r := reqs[0]
	if r.path != "/v1/chat/completions" {
		t.Errorf("path = %q", r.path)
	}
	if r.auth != "Bearer sekrit" {
		t.Errorf("Authorization = %q", r.auth)
	}
	if r.body["model"] != "llama3.2" {
		t.Errorf("model = %v", r.body["model"])
	}
	if temp, ok := r.body["temperature"].(float64); !ok || temp != 0 {
		t.Errorf("temperature = %v, want explicit 0", r.body["temperature"])
	}
	if r.body["stream"] != true {
		t.Errorf("stream = %v, want true", r.body["stream"])
	}
	if rf, _ := r.body["response_format"].(map[string]any); rf["type"] != "json_object" {
		t.Errorf("response_format = %v", r.body["response_format"])
	}
	if r.user != text {
		t.Errorf("user message = %q, want the text verbatim", r.user)
	}
	if r.system == "" {
		t.Error("no system prompt sent")
	}
	if c.Name() != s.Listener.Addr().String()+"/llama3.2" {
		t.Errorf("Name() = %q", c.Name())
	}
}

func TestNoAuthorizationHeaderWithoutKey(t *testing.T) {
	s := answering(t, func(string) string { return `{"issues":[]}` })
	if _, err := checker(t, s, nil).Check(context.Background(), "Fine text."); err != nil {
		t.Fatal(err)
	}
	if got := s.seen()[0].auth; got != "" {
		t.Errorf("Authorization = %q, want none", got)
	}
}

func TestCheckTolerantParsing(t *testing.T) {
	text := "I has a cat. It are nice."
	want := []fix{{"I has", "I have"}, {"It are", "It is"}}
	answers := map[string]string{
		"fenced array in prose with trailing commas": "Sure! Here are the issues [1] I found:\n\n```json\n[\n  {\"original\": \"I has\", \"replacement\": \"I have\", \"message\": \"Agreement\",},\n  {\"original\": \"It are\", \"replacement\": \"It is\"},\n]\n```\nLet me know if you need more.",
		"think block with decoy json":                "<think>\nThe user wants {\"issues\":[{\"original\":\"a cat\",\"replacement\":\"the cat\"}]} maybe? No.\n</think>\n\n{\"issues\":[{\"original\":\"I has\",\"replacement\":\"I have\",\"message\":\"x\"},{\"original\":\"It are\",\"replacement\":\"It is\",\"message\":\"y\"}]}",
		"closing think tag only":                     "reasoning [about] {things}</think>{\"issues\":[{\"original\":\"I has\",\"replacement\":\"I have\"},{\"original\":\"It are\",\"replacement\":\"It is\"}]}",
		"renamed keys":                               `{"Corrections":[{"Original":"I has","Correction":"I have","Explanation":"x"},{"text":"It are","suggestion":"It is"}]}`,
		"truncated mid-array":                        `{"issues":[{"original":"I has","replacement":"I have","message":"x"},{"original":"It are","replacement":"It is","message":"y"},{"original":"nice","repl`,
		"one object per line":                        "{\"original\":\"I has\",\"replacement\":\"I have\"}\n{\"original\":\"It are\",\"replacement\":\"It is\"}",
		"junk items among good":                      `[{"original":"I has","replacement":"I have"},{"message":"no original"},{"original":42},{"original":"It are","replacement":"It is"}]`,
		"brackets inside strings":                    `{"issues":[{"original":"I has","replacement":"I have","message":"use } and ] \"carefully\""},{"original":"It are","replacement":"It is"}]}`,
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			s := answering(t, func(string) string { return answer })
			issues, err := checker(t, s, nil).Check(context.Background(), text)
			if err != nil {
				t.Fatal(err)
			}
			wantFixes(t, fixes(t, text, issues), want)
		})
	}
}

func TestCheckCleanAnswers(t *testing.T) {
	for _, answer := range []string{`{"issues":[]}`, `[]`, `{}`, "```json\n{\"issues\": null}\n```"} {
		s := answering(t, func(string) string { return answer })
		issues, err := checker(t, s, nil).Check(context.Background(), "All good here.")
		if err != nil || len(issues) != 0 {
			t.Errorf("answer %q: issues=%v err=%v, want none", answer, issues, err)
		}
	}
}

func TestCheckGarbageOutput(t *testing.T) {
	for _, answer := range []string{
		"I'm sorry, I can't help with that.",
		"The text looks fine [1] to me.",
		`{"error":"cannot comply"}`,
		"<think>still thinking about {\"issues\":[]}",
		"",
	} {
		s := answering(t, func(string) string { return answer })
		issues, err := checker(t, s, nil).Check(context.Background(), "Some text.")
		if KindOf(err) != KindBadOutput {
			t.Errorf("answer %q: err = %v, want KindBadOutput", answer, err)
		}
		if len(issues) != 0 {
			t.Errorf("answer %q: issues = %v, want none", answer, issues)
		}
	}
}

func TestCheckDropsUnusableIssues(t *testing.T) {
	text := "She dont know. Run `she dont` or see [the docs](http://x.y/she-dont) and [[She dont]]."
	s := answering(t, func(string) string {
		return `{"issues":[
			{"original":"He don't knows","replacement":"He doesn't know","message":"hallucinated"},
			{"original":"know","replacement":"know","message":"no-op"},
			{"original":"She dont","replacement":"She doesn't","message":"real"},
			{"original":"dont know","replacement":"doesn't know","message":"overlaps the accepted one"},
			{"original":"she dont","replacement":"she doesn't","message":"inside inline code"},
			{"original":"http://x.y/she-dont","replacement":"http://x.y/she-doesnt","message":"a URL"},
			{"original":"[the docs](http://x.y/she-dont)","replacement":"[the docs](http://x.y/she-does-not)","message":"rewrites a link target"},
			{"original":"She dont","replacement":"She doesn't","message":"only the wikilink is left"},
			{"original":"","replacement":"x","message":"empty"}]}`
	})
	issues, err := checker(t, s, nil).Check(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	wantFixes(t, fixes(t, text, issues), []fix{{"She dont", "She doesn't"}})
	if issues[0].Start != 0 {
		t.Errorf("Start = %d, want 0", issues[0].Start)
	}
}

func TestCheckTrimsMarkdownOffTheEdgesOfAFix(t *testing.T) {
	text := "They was using `fmt.Println` wrong."
	s := answering(t, func(string) string {
		return `{"issues":[{"original":"They was using ` + "`fmt.Println`" + `","replacement":"They were using ` + "`fmt.Println`" + `","message":"agreement"}]}`
	})
	issues, err := checker(t, s, nil).Check(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	wantFixes(t, fixes(t, text, issues), []fix{{"They was using", "They were using"}})
}

func TestCheckRepeatedAndOutOfOrderQuotes(t *testing.T) {
	text := "Go to tehran. I saw teh cat and teh dog.\nThen teh bird   flew\naway over their. Over their it sat."
	s := answering(t, func(string) string {
		return `{"issues":[
			{"original":"teh","replacement":"the","message":"typo"},
			{"original":"teh","replacement":"the","message":"typo"},
			{"original":"over their","replacement":"over there","message":"wrong word"},
			{"original":"teh","replacement":"the","message":"typo, reported late"},
			{"original":"teh","replacement":"the","message":"a fourth that does not exist"},
			{"original":" bird flew away ","replacement":"bird flew off","message":"reflowed quote"}]}`
	})
	issues, err := checker(t, s, nil).Check(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	got := fixes(t, text, issues)
	wantFixes(t, got, []fix{
		{"teh", "the"}, {"teh", "the"}, {"teh", "the"},
		{"bird   flew\naway", "bird flew off"}, {"over their", "over there"},
	})
	first := strings.Index(text, " teh ") + 1
	if issues[0].Start != first {
		t.Errorf("first teh at %d, want %d (not inside tehran)", issues[0].Start, first)
	}
}

func TestCheckServerErrors(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		body     string
		kind     ErrorKind
		contains string
	}{
		{"ollama missing model", 404, `{"error":{"message":"model \"llama3.2\" not found, try pulling it first","type":"api_error"}}`, KindModelNotFound, "ollama pull llama3.2"},
		{"bare 404 json", 404, `{"error":"not found"}`, KindModelNotFound, "model llama3.2 not found"},
		{"400 unknown model", 400, `{"error":{"message":"The model 'llama3.2' does not exist"}}`, KindModelNotFound, "llama3.2"},
		{"wrong path", 404, "404 page not found\n", KindServer, "/v1"},
		{"bad key", 401, `{"error":{"message":"invalid api key"}}`, KindAuth, "API key"},
		{"server blew up", 500, `{"error":{"message":"CUDA out of memory"}}`, KindServer, "CUDA out of memory"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := serve(t, func(w http.ResponseWriter, _ *http.Request, _ recorded) {
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			})
			issues, err := checker(t, s, nil).Check(context.Background(), "Some text.")
			if KindOf(err) != tc.kind {
				t.Fatalf("err = %v (kind %d), want kind %d", err, KindOf(err), tc.kind)
			}
			if !strings.Contains(err.Error(), tc.contains) {
				t.Errorf("message %q does not mention %q", err, tc.contains)
			}
			if issues != nil {
				t.Errorf("issues = %v, want nil", issues)
			}
		})
	}
}

func TestCheckFallsBackWhenJSONModeRejected(t *testing.T) {
	s := serve(t, func(w http.ResponseWriter, _ *http.Request, req recorded) {
		if _, has := req.body["response_format"]; has {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"'response_format.type' must be 'json_schema' or 'text'"}}`)
			return
		}
		io.WriteString(w, completion(`[{"original":"I has","replacement":"I have","message":"x"}]`))
	})
	c := checker(t, s, nil)
	for round, text := range []string{"I has a cat.", "I has a dog."} {
		issues, err := c.Check(context.Background(), text)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		wantFixes(t, fixes(t, text, issues), []fix{{"I has", "I have"}})
	}

	if n := len(s.seen()); n != 3 {
		t.Errorf("made %d requests, want 3", n)
	}
}

func TestCheckConnectionRefused(t *testing.T) {
	s := answering(t, func(string) string { return "[]" })
	url := s.URL + "/v1"
	s.Close()
	c, err := New(Config{BaseURL: url, Model: "llama3.2"})
	if err != nil {
		t.Fatal(err)
	}
	issues, err := c.Check(context.Background(), "Some text.")
	if KindOf(err) != KindUnreachable {
		t.Fatalf("err = %v, want KindUnreachable", err)
	}
	if !strings.Contains(err.Error(), "no model server at "+url) || !strings.Contains(err.Error(), "running?") {
		t.Errorf("message = %q", err)
	}
	if issues != nil {
		t.Errorf("issues = %v", issues)
	}
	if err := c.Ping(context.Background()); KindOf(err) != KindUnreachable {
		t.Errorf("Ping err = %v, want KindUnreachable", err)
	}
}

func TestUnreachableHintNamesOllamaOnItsPort(t *testing.T) {

	c, err := New(Config{BaseURL: "localhost:11434/v1/", Model: "llama3.2", HTTPClient: &http.Client{
		Transport: &http.Transport{DialContext: (&refusingDialer{}).DialContext},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if c.Name() != "ollama/llama3.2" {
		t.Errorf("Name() = %q", c.Name())
	}
	_, err = c.Check(context.Background(), "Some text.")
	if want := "no model server at http://localhost:11434/v1 (is Ollama running?)"; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

type refusingDialer struct{}

func (*refusingDialer) DialContext(_ context.Context, network, _ string) (net.Conn, error) {
	return nil, &net.OpError{Op: "dial", Net: network, Err: syscall.ECONNREFUSED}
}

func hang(t *testing.T) *modelServer {
	release := make(chan struct{})
	s := serve(t, func(w http.ResponseWriter, r *http.Request, _ recorded) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})

	t.Cleanup(func() { close(release) })
	return s
}

func TestCheckCancelStopsOutstandingRequests(t *testing.T) {
	s := hang(t)
	text := strings.Repeat("A paragraph of prose that is long enough to matter.\n\n", 40)
	c := checker(t, s, func(cfg *Config) { cfg.MaxChunkBytes = 200; cfg.Timeout = time.Minute })
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	issues, err := c.Check(ctx, text)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if issues != nil {
		t.Errorf("issues = %v", issues)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("Check took %v to notice cancellation", elapsed)
	}

	if n := len(s.seen()); n > DefaultConcurrency {
		t.Errorf("%d requests were started, want at most %d", n, DefaultConcurrency)
	}
}

func TestCheckTimeout(t *testing.T) {
	s := hang(t)
	c := checker(t, s, func(cfg *Config) { cfg.Timeout = 80 * time.Millisecond; cfg.ColdStart = time.Millisecond })
	_, err := c.Check(context.Background(), "Some text.")
	if KindOf(err) != KindTimeout {
		t.Fatalf("err = %v, want KindTimeout", err)
	}
	if !strings.Contains(err.Error(), "llama3.2") || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("message = %q", err)
	}
}

func typoModel(user string) string {
	type item struct {
		Original    string `json:"original"`
		Replacement string `json:"replacement"`
		Message     string `json:"message"`
	}
	items := []item{}
	for _, w := range strings.Fields(user) {
		if strings.Trim(w, ".,") == "teh" {
			items = append(items, item{"teh", "the", "typo"})
		}
	}
	b, _ := json.Marshal(map[string]any{"issues": items})
	return string(b)
}

func longDocument() (text string, typos int) {
	var b strings.Builder
	b.WriteString("---\ntitle: teh title\n---\n\n# Ünïcödé heading with teh typo\n\n")
	typos++
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "Paragraph %d — «naïve café» 日本語. I saw teh cat near teh house.\nIt was fine on line two.\n\n", i)
		typos += 2
		if i%10 == 3 {
			b.WriteString("```sh\necho teh code\n\necho more teh code\n```\n\n")
		}
		if i%15 == 7 {
			b.WriteString("| teh | table |\n|-----|-------|\n| teh | cell  |\n\n")
		}
	}
	b.WriteString(strings.Repeat("One very long paragraph with teh typo and no break at all. ", 30))
	typos += 30
	return b.String(), typos
}

func TestCheckChunkedDocument(t *testing.T) {
	text, typos := longDocument()
	var inFlight, peak atomic.Int32
	overlapped := make(chan struct{})
	var overlap sync.Once
	patience, giveUp := context.WithTimeout(context.Background(), 5*time.Second)
	defer giveUp()
	s := serve(t, func(w http.ResponseWriter, r *http.Request, req recorded) {
		n := inFlight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		if n >= 2 {
			overlap.Do(func() { close(overlapped) })
		}
		select {
		case <-overlapped:
		case <-patience.Done():
		case <-r.Context().Done():
		}
		inFlight.Add(-1)
		io.WriteString(w, completion(typoModel(req.user)))
	})
	const limit, workers = 500, 3
	c := checker(t, s, func(cfg *Config) { cfg.MaxChunkBytes = limit; cfg.Concurrency = workers })
	issues, err := c.Check(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fixes(t, text, issues) {
		if f.original != "teh" || f.replacement != "the" {
			t.Fatalf("issue maps to %q -> %q", f.original, f.replacement)
		}
	}
	if len(issues) != typos {
		t.Errorf("found %d typos, want %d", len(issues), typos)
	}

	reqs := s.seen()
	if len(reqs) < 10 {
		t.Errorf("only %d requests for a %d-byte document with a %d-byte limit", len(reqs), len(text), limit)
	}
	if p := peak.Load(); p > workers || p < 2 {
		t.Errorf("peak concurrency %d, want 2..%d", p, workers)
	}
	for _, r := range reqs {
		if len(r.user) > limit {
			t.Errorf("chunk of %d bytes exceeds the limit", len(r.user))
		}
		if !strings.Contains(text, r.user) {
			t.Errorf("chunk is not a verbatim slice of the document: %q", r.user)
		}
		for _, private := range []string{"echo", "title:", "| teh"} {
			if strings.Contains(r.user, private) {
				t.Errorf("chunk leaks non-prose %q to the model: %q", private, r.user)
			}
		}
	}
}

func TestCheckPartialResultsWhenOneChunkIsGarbage(t *testing.T) {
	text := "I saw teh cat.\n\n" + strings.Repeat("x", 80) + " POISON here.\n\nThen teh dog."
	s := answering(t, func(user string) string {
		if strings.Contains(user, "POISON") {
			return "As an AI, I refuse."
		}
		return typoModel(user)
	})
	c := checker(t, s, func(cfg *Config) { cfg.MaxChunkBytes = 64 })
	issues, err := c.Check(context.Background(), text)
	if KindOf(err) != KindBadOutput {
		t.Fatalf("err = %v, want KindBadOutput", err)
	}
	wantFixes(t, fixes(t, text, issues), []fix{{"teh", "the"}, {"teh", "the"}})
}

func TestCheckMakesNoRequestWithoutProse(t *testing.T) {
	s := answering(t, func(string) string { return "[]" })
	c := checker(t, s, nil)
	for _, text := range []string{"", "  \n\n", "---\ntitle: x\n---\n\n```\ncode\n```\n"} {
		if issues, err := c.Check(context.Background(), text); err != nil || issues != nil {
			t.Errorf("%q: issues=%v err=%v", text, issues, err)
		}
	}
	if n := len(s.seen()); n != 0 {
		t.Errorf("made %d requests, want 0", n)
	}
}

func TestSplitRespectsLimitAndRunes(t *testing.T) {

	text := strings.Repeat("日本語🎉", 200)
	mask := make([]bool, len(text))
	chunks := split(text, mask, 64)
	pos := 0
	for _, ch := range chunks {
		if ch.start != pos {
			t.Fatalf("gap or overlap at %d (chunk starts at %d)", pos, ch.start)
		}
		piece := text[ch.start:ch.end]
		if len(piece) > 64 || len(piece) == 0 {
			t.Fatalf("chunk of %d bytes", len(piece))
		}
		if strings.ToValidUTF8(piece, "") != piece {
			t.Fatalf("chunk splits a rune: %q", piece)
		}
		pos = ch.end
	}
	if pos != len(text) {
		t.Fatalf("chunks cover %d of %d bytes", pos, len(text))
	}
}

func TestListModelsPingAndDetect(t *testing.T) {
	models := serve(t, func(w http.ResponseWriter, r *http.Request, _ recorded) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `{"object":"list","data":[{"id":"qwen3:4b"},{"id":"llama3.2:latest"}]}`)
	})
	website := serve(t, func(w http.ResponseWriter, _ *http.Request, _ recorded) {
		io.WriteString(w, "<html>some dev server on a well-known port</html>")
	})
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()

	c := checker(t, models, func(cfg *Config) { cfg.APIKey = "k" })
	got, err := c.ListModels(context.Background())
	if err != nil || fmt.Sprint(got) != "[llama3.2:latest qwen3:4b]" {
		t.Fatalf("ListModels = %v, %v", got, err)
	}
	if auth := models.seen()[0].auth; auth != "Bearer k" {
		t.Errorf("ListModels Authorization = %q", auth)
	}
	if err := c.Ping(context.Background()); err != nil {
		t.Errorf("Ping with installed model (listed with :latest): %v", err)
	}
	missing := checker(t, models, func(cfg *Config) { cfg.Model = "mistral" })
	if err := missing.Ping(context.Background()); KindOf(err) != KindModelNotFound {
		t.Errorf("Ping with missing model: %v, want KindModelNotFound", err)
	}
	if _, err := checker(t, website, nil).ListModels(context.Background()); KindOf(err) != KindServer {
		t.Errorf("ListModels against a non-model server: %v, want KindServer", err)
	}

	servers := Detect(context.Background(), []ProbeTarget{
		{Name: "Dead", BaseURL: dead.URL + "/v1"},
		{Name: "Website", BaseURL: website.URL + "/v1"},
		{Name: "Alive", BaseURL: models.URL + "/v1/"},
	})
	if len(servers) != 1 || servers[0].Name != "Alive" || servers[0].BaseURL != models.URL+"/v1" ||
		fmt.Sprint(servers[0].Models) != "[{llama3.2:latest } {qwen3:4b }]" {
		t.Errorf("Detect = %+v", servers)
	}
}

func TestModelsHideEmbeddingModelsAndShowOllamaSizes(t *testing.T) {
	s := serve(t, func(w http.ResponseWriter, r *http.Request, _ recorded) {
		switch r.URL.Path {
		case "/v1/models":
			io.WriteString(w, `{"data":[{"id":"nomic-embed-text:latest"},{"id":"gemma4:e4b"},{"id":"bge-m3:latest"},{"id":"custom:1b"}]}`)
		case "/api/tags":
			io.WriteString(w, `{"models":[{"name":"gemma4:e4b","details":{"family":"gemma4","parameter_size":"8.0B"}},`+
				`{"name":"bge-m3:latest","details":{"families":["bert"],"parameter_size":"567M"}},`+
				`{"name":"nomic-embed-text:latest","details":{"family":"nomic-bert"}}]}`)
		default:
			http.NotFound(w, r)
		}
	})
	c, err := New(Config{BaseURL: s.URL})
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL() != s.URL+"/v1" {
		t.Errorf("BaseURL() = %q, want /v1 appended to a bare host", c.BaseURL())
	}
	models, err := c.Models(context.Background())
	if err != nil || fmt.Sprint(models) != "[{custom:1b } {gemma4:e4b 8.0B}]" {
		t.Fatalf("Models = %v, %v", models, err)
	}

	plain := serve(t, func(w http.ResponseWriter, r *http.Request, _ recorded) {
		io.WriteString(w, `{"data":[{"id":"text-embedding-3-small"},{"id":"gpt-4o-mini"}]}`)
	})
	models, err = checker(t, plain, func(cfg *Config) { cfg.BaseURL = plain.URL + "/api/openai" }).Models(context.Background())
	if err != nil || fmt.Sprint(models) != "[{gpt-4o-mini }]" {
		t.Fatalf("Models without Ollama tags = %v, %v", models, err)
	}
}

func TestNewRejectsBadURLsAndCheckNeedsModel(t *testing.T) {
	for _, bad := range []string{"", "   ", "ftp://host/v1", "http://"} {
		if _, err := New(Config{BaseURL: bad}); KindOf(err) != KindConfig {
			t.Errorf("New(%q) err = %v, want KindConfig", bad, err)
		}
	}
	c, err := New(Config{BaseURL: "http://127.0.0.1:1/v1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Check(context.Background(), "Some text."); KindOf(err) != KindConfig {
		t.Errorf("Check without model: %v, want KindConfig", err)
	}
}
