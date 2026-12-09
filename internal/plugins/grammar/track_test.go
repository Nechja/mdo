package grammar

import (
	"testing"

	"mdoffice/internal/adapters/llm"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/ports"
)

func span(line, start, end int) buffer.Range {
	return buffer.Range{Start: buffer.Pos{Line: line, Col: start}, End: buffer.Pos{Line: line, Col: end}}
}

func TestIssuesFollowLineChangesAndDropOnEditedLines(t *testing.T) {
	st := &docIssues{issues: []issue{
		{rng: span(1, 0, 3), original: "a"}, {rng: span(4, 2, 6), original: "b"}, {rng: span(8, 1, 2), original: "c"},
		{rng: buffer.Range{Start: buffer.Pos{Line: 5, Col: 3}, End: buffer.Pos{Line: 6, Col: 2}}, original: "d"},
	}}
	st.track(buffer.Change{FirstLine: 4, OldLastLine: 4, NewLastLine: 6}, nil, nil)
	if len(st.issues) != 3 {
		t.Fatalf("kept %d issues, want 3: %+v", len(st.issues), st.issues)
	}
	if st.issues[0].rng != span(1, 0, 3) {
		t.Errorf("an issue above the edit moved: %+v", st.issues[0].rng)
	}
	if st.issues[1].original != "c" || st.issues[1].rng != span(10, 1, 2) {
		t.Errorf("an issue below the edit was not shifted: %+v", st.issues[1])
	}
	if d := st.issues[2]; d.original != "d" || d.rng.Start.Line != 7 || d.rng.End.Line != 8 {
		t.Errorf("a two-line issue below the edit was not shifted: %+v", d)
	}
	if !st.dirty || st.dirtyFrom != 4 || st.dirtyTo != 6 {
		t.Errorf("dirty range = %v %d..%d, want 4..6", st.dirty, st.dirtyFrom, st.dirtyTo)
	}
	st.track(buffer.Change{FirstLine: 1, OldLastLine: 2, NewLastLine: 1}, nil, nil)
	if len(st.issues) != 2 || st.issues[0].rng != span(9, 1, 2) {
		t.Errorf("after deleting a line: %+v", st.issues)
	}
	if st.dirtyFrom != 1 || st.dirtyTo != 5 {
		t.Errorf("dirty range = %d..%d, want 1..5", st.dirtyFrom, st.dirtyTo)
	}
	st.track(buffer.Change{FirstLine: 7, OldLastLine: 7, NewLastLine: 7}, nil, nil)
	if len(st.issues) != 1 || st.issues[0].original != "c" {
		t.Errorf("an edit inside a two-line issue kept it: %+v", st.issues)
	}
}

func TestOwnFixKeepsNeighboursOnTheSameLine(t *testing.T) {
	st := &docIssues{issues: []issue{{rng: span(2, 0, 4)}, {rng: span(2, 8, 15)}, {rng: span(2, 20, 24)}, {rng: span(3, 1, 2)}}}
	st.track(buffer.Change{FirstLine: 2, OldLastLine: 2, NewLastLine: 2}, &ownEdit{line: 2, start: 8, end: 15, delta: -4}, nil)
	want := []buffer.Range{span(2, 0, 4), span(2, 16, 20), span(3, 1, 2)}
	if len(st.issues) != len(want) {
		t.Fatalf("kept %+v, want %+v", st.issues, want)
	}
	for i, w := range want {
		if st.issues[i].rng != w {
			t.Errorf("issue %d at %+v, want %+v", i, st.issues[i].rng, w)
		}
	}
}

func snapshot(lines ...string) *job {
	j := &job{}
	offset := 0
	for i, text := range lines {
		j.lines = append(j.lines, text)
		j.lineMap = append(j.lineMap, i+10)
		j.offsets = append(j.offsets, offset)
		offset += len(text) + 1
		if i > 0 {
			j.text += "\n"
		}
		j.text += text
	}
	return j
}

func TestJobPlacesResultsWhereTheirLinesAreNow(t *testing.T) {
	j := snapshot("She dont like it.", "", "We could of won.", "And then we", "went home.")
	second := len("She dont like it.") + 2
	could := ports.GrammarIssue{Start: second + 3, End: second + 11, Message: "m", Replacement: "could have"}
	got, ok := j.place(could)
	if !ok || got.rng != span(12, 3, 11) || got.original != "could of" || got.replacement != "could have" {
		t.Fatalf("placed %+v %v", got, ok)
	}
	j.track(buffer.Change{FirstLine: 10, OldLastLine: 10, NewLastLine: 12})
	if _, ok := j.place(ports.GrammarIssue{Start: 0, End: 8}); ok {
		t.Errorf("a result on an edited line was placed")
	}
	if got, ok := j.place(could); !ok || got.rng != span(14, 3, 11) {
		t.Errorf("a result below an insertion landed at %+v %v", got.rng, ok)
	}
	third := second + len("We could of won.") + 1
	across := ports.GrammarIssue{Start: third + 9, End: third + len("And then we") + 5}
	if got, ok := j.place(across); !ok || got.rng.Start != (buffer.Pos{Line: 15, Col: 9}) || got.rng.End != (buffer.Pos{Line: 16, Col: 4}) {
		t.Errorf("a two-line result landed at %+v %v", got.rng, ok)
	}
	j.track(buffer.Change{FirstLine: 16, OldLastLine: 16, NewLastLine: 16})
	if _, ok := j.place(across); ok {
		t.Errorf("a result reaching into an edited line was placed")
	}
	for _, bad := range []ports.GrammarIssue{{Start: -1, End: 3}, {Start: 5, End: 5}, {Start: 0, End: len(j.text) + 1}} {
		if _, ok := j.place(bad); ok {
			t.Errorf("an out-of-range result %+v was placed", bad)
		}
	}
	if !j.alive() {
		t.Errorf("the job should still have unedited lines")
	}
	j.track(buffer.Change{FirstLine: 0, OldLastLine: 40, NewLastLine: 0})
	if j.alive() {
		t.Errorf("the job outlived the replacement of every line")
	}
}

func TestIsLoopback(t *testing.T) {
	cases := map[string]bool{
		"http://localhost:11434/v1": true, "http://127.0.0.1:8080/v1": true, "http://[::1]:1234/v1": true,
		"127.0.0.1:11434": true, "http://dev.localhost/v1": true, "http://127.5.5.5/v1": true,
		"http://192.168.1.20:11434/v1": false, "https://api.example.com/v1": false, "http://localhost.example.com/v1": false,
		"http://grammar-box.lan:11434/v1": false, "": false, "http://0.0.0.0:11434/v1": false,
	}
	for base, want := range cases {
		if got := isLoopback(base); got != want {
			t.Errorf("isLoopback(%q) = %v, want %v", base, got, want)
		}
	}
}

func TestParseProbeTargetsSkipsMalformedEntries(t *testing.T) {
	got := parseProbeTargets([]any{"Ollama = http://127.0.0.1:1/v1", "broken", 7, "=http://x", "Box=", "LM Studio=http://h:2/v1?a=b"})
	want := []llm.ProbeTarget{{Name: "Ollama", BaseURL: "http://127.0.0.1:1/v1"}, {Name: "LM Studio", BaseURL: "http://h:2/v1?a=b"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("target %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if parseProbeTargets("Ollama=http://x") != nil || parseProbeTargets(nil) != nil {
		t.Errorf("a non-list option produced targets")
	}
}

func TestSummary(t *testing.T) {
	cases := []struct {
		placed, skipped int
		want            string
	}{
		{0, 0, "Grammar: no issues found"}, {1, 0, "Grammar: 1 issue"}, {3, 0, "Grammar: 3 issues"},
		{2, 1, "Grammar: 2 issues (1 result on edited lines skipped)"},
	}
	for _, c := range cases {
		if got := summary(c.placed, c.skipped); got != c.want {
			t.Errorf("summary(%d,%d) = %q, want %q", c.placed, c.skipped, got, c.want)
		}
	}
}

func TestABatchedEditSpanningSeveralLinesKeepsIssuesWhoseTextIsUntouched(t *testing.T) {
	lines := []string{"She dont like X.", "", "I think their going home.", "", "We could of X."}
	st := &docIssues{issues: []issue{
		{rng: span(0, 4, 8), original: "dont"}, {rng: span(2, 8, 19), original: "their going"}, {rng: span(4, 9, 11), original: "of"},
		{rng: span(2, 0, 5), original: "stale"},
	}}
	st.track(buffer.Change{FirstLine: 0, OldLastLine: 4, NewLastLine: 4}, nil, func(i int) string { return lines[i] })
	if len(st.issues) != 3 {
		t.Fatalf("kept %+v, want the three issues whose text is still there", st.issues)
	}
	st.track(buffer.Change{FirstLine: 0, OldLastLine: 4, NewLastLine: 5}, nil, func(i int) string { return lines[min(i, 4)] })
	if len(st.issues) != 0 {
		t.Fatalf("a batched edit that changes the line count must drop the issues inside it: %+v", st.issues)
	}
}
