package gitstate

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseStatusReadsEveryRecordKind(t *testing.T) {
	raw := strings.Join([]string{
		"# branch.oid 1234567890abcdef1234567890abcdef12345678",
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +2 -1",
		"# stash 3",
		"1 .M N... 100644 100644 100644 aaaa bbbb notes/with space.md",
		"1 A. N... 000000 100644 100644 0000 cccc new.md",
		"2 R. N... 100644 100644 100644 aaaa aaaa R100 renamed é.md",
		"old name.md",
		"u UU N... 100644 100644 100644 100644 a b c clash.md",
		"? line\nbreak.md",
		"? 日本語.md",
		"! ignored.log",
		"1 .M S.M. 160000 160000 160000 aaaa aaaa vendor/lib",
		"",
	}, "\x00")
	s, err := ParseStatus([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	want := Branch{OID: "1234567890abcdef1234567890abcdef12345678", Head: "main", Upstream: "origin/main", Ahead: 2, Behind: 1, Tracking: true}
	if s.Branch != want || s.Stash != 3 {
		t.Fatalf("branch %+v stash %d", s.Branch, s.Stash)
	}
	r, ok := s.Lookup("renamed é.md")
	if !ok || r.Orig != "old name.md" || r.Kind != Renamed || !r.Staged() || r.Unstaged() {
		t.Fatalf("rename %+v", r)
	}
	if e, ok := s.Lookup("line\nbreak.md"); !ok || e.State() != Untrack {
		t.Fatalf("newline name %+v %v", e, ok)
	}
	if e, _ := s.Lookup("notes/with space.md"); e.State() != Modified || e.Staged() || !e.Unstaged() {
		t.Fatalf("spaced %+v", e)
	}
	if e, _ := s.Lookup("vendor/lib"); !e.Submodule {
		t.Fatalf("submodule %+v", e)
	}
	if got := len(s.Conflicts()); got != 1 {
		t.Fatalf("conflicts %d", got)
	}
	if got := len(s.Staged()); got != 2 {
		t.Fatalf("staged %d", got)
	}
	if got := len(s.Untracked()); got != 2 {
		t.Fatalf("untracked %d", got)
	}
	if s.Dirty() != 7 {
		t.Fatalf("dirty %d", s.Dirty())
	}
}

func TestParseStatusDetachedAndInitial(t *testing.T) {
	s, err := ParseStatus([]byte("# branch.oid abcdef0123456789\x00# branch.head (detached)\x00"))
	if err != nil || !s.Branch.Detached || s.Branch.Name() != "abcdef0" {
		t.Fatalf("%+v %v", s.Branch, err)
	}
	s, _ = ParseStatus([]byte("# branch.oid (initial)\x00# branch.head main\x00"))
	if !s.Branch.Initial || s.Branch.Name() != "main" || s.Branch.Tracking {
		t.Fatalf("%+v", s.Branch)
	}
	if _, err := ParseStatus([]byte("1 M bogus\x00")); err == nil {
		t.Fatal("malformed record accepted")
	}
}

func apply(old, cur []string, hunks []Hunk) []string {
	var out []string
	at := 0
	for _, h := range hunks {
		out = append(out, old[at:h.OldStart]...)
		out = append(out, cur[h.NewStart:h.NewStart+h.NewCount]...)
		at = h.OldStart + h.OldCount
	}
	return append(out, old[at:]...)
}

func TestDiffLinesHunksRebuildTheNewText(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alphabet := []string{"a", "b", "c", "d", ""}
	for range 500 {
		old := make([]string, rng.Intn(30))
		for i := range old {
			old[i] = alphabet[rng.Intn(len(alphabet))]
		}
		cur := append([]string(nil), old...)
		for range rng.Intn(6) {
			switch at := rng.Intn(len(cur) + 1); rng.Intn(3) {
			case 0:
				cur = append(cur[:at], append([]string{alphabet[rng.Intn(5)]}, cur[at:]...)...)
			case 1:
				if at < len(cur) {
					cur = append(cur[:at], cur[at+1:]...)
				}
			default:
				if at < len(cur) {
					cur[at] = "x"
				}
			}
		}
		hunks := DiffLines(old, cur)
		if got := apply(old, cur, hunks); !reflect.DeepEqual(nonNil(got), nonNil(cur)) {
			t.Fatalf("old %q cur %q hunks %+v rebuilt %q", old, cur, hunks, got)
		}
		for i := 1; i < len(hunks); i++ {
			if hunks[i].OldStart < hunks[i-1].OldStart+hunks[i-1].OldCount {
				t.Fatalf("overlapping hunks %+v", hunks)
			}
		}
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func TestMarksClassifyAddedModifiedAndDeleted(t *testing.T) {
	old := []string{"one", "two", "three", "four", "five"}
	cur := []string{"zero", "one", "TWO", "three", "five"}
	hunks := DiffLines(old, cur)
	marks := Marks(hunks, len(cur))
	want := []LineMark{MarkAdded, NoMark, MarkModified, NoMark, MarkDeleted}
	if !reflect.DeepEqual(marks, want) {
		t.Fatalf("marks %v hunks %+v", marks, hunks)
	}
	if i, ok := HunkAt(hunks, 4); !ok || !hunks[i].Deleted() {
		t.Fatalf("deleted hunk not found at line 4: %+v", hunks)
	}
	if i, _ := NextHunk(hunks, 2, true); hunks[i].NewStart != 4 {
		t.Fatalf("next from 2 = %+v", hunks[i])
	}
	if i, _ := NextHunk(hunks, 2, false); hunks[i].NewStart != 0 {
		t.Fatalf("previous from 2 = %+v", hunks[i])
	}
	if i, _ := NextHunk(hunks, 4, true); hunks[i].NewStart != 0 {
		t.Fatalf("next wraps to first, got %+v", hunks[i])
	}
}

func TestDeletionAtEndMarksTheLastLine(t *testing.T) {
	marks := Marks(DiffLines([]string{"a", "b", "c"}, []string{"a"}), 1)
	if !reflect.DeepEqual(marks, []LineMark{MarkDeleted}) {
		t.Fatalf("%v", marks)
	}
}

func TestStageHunkTakesOnlyThatHunk(t *testing.T) {
	index := []string{"a", "b", "c", "d", "e"}
	cur := []string{"A", "b", "c", "d", "E", "f"}
	hunks := DiffLines(index, cur)
	if len(hunks) != 2 {
		t.Fatalf("%+v", hunks)
	}
	if got := StageHunk(index, cur, hunks[1]); !reflect.DeepEqual(got, []string{"a", "b", "c", "d", "E", "f"}) {
		t.Fatalf("%q", got)
	}
	if got := StageHunk(index, cur, hunks[0]); !reflect.DeepEqual(got, []string{"A", "b", "c", "d", "e"}) {
		t.Fatalf("%q", got)
	}
}

func TestLargeRewriteFallsBackToOneHunk(t *testing.T) {
	old, cur := make([]string, 5000), make([]string, 5000)
	for i := range old {
		old[i], cur[i] = "old"+string(rune('a'+i%26))+strings.Repeat("x", i%7), "new"+strings.Repeat("y", i)
	}
	hunks := DiffLines(old, cur)
	if got := apply(old, cur, hunks); !reflect.DeepEqual(got, cur) {
		t.Fatal("rebuild failed")
	}
}

func TestSplitTextRoundTripsLineEndings(t *testing.T) {
	for _, in := range []string{"", "a", "a\n", "a\r\nb\r\n", "a\r\nb", "a\n\nb\n"} {
		text := SplitText([]byte(in))
		if got := string(text.Bytes()); got != in {
			t.Fatalf("%q -> %+v -> %q", in, text, got)
		}
		for _, l := range text.Lines {
			if strings.Contains(l, "\r") {
				t.Fatalf("%q kept a CR: %q", in, text.Lines)
			}
		}
	}
	if !SplitText([]byte("PNG\x00\x01")).Binary {
		t.Fatal("binary not detected")
	}
}

func TestWordDiffHighlightsOnlyTheChangedWords(t *testing.T) {
	o, c := WordDiff("the quick brown fox", "the slow brown fox!")
	if !reflect.DeepEqual(o, []Span{{4, 9}}) || !reflect.DeepEqual(c, []Span{{4, 8}, {18, 19}}) {
		t.Fatalf("old %v cur %v", o, c)
	}
	o, c = WordDiff("日本 語", "日本 話")
	if len(o) != 1 || "日本 語"[o[0].Start:o[0].End] != "語" || "日本 話"[c[0].Start:c[0].End] != "話" {
		t.Fatalf("old %v cur %v", o, c)
	}
}

func TestParseBlameSharesCommitsAcrossLines(t *testing.T) {
	sha := "1111111111111111111111111111111111111111"
	zero := "0000000000000000000000000000000000000000"
	raw := sha + " 1 1 2\nauthor Ada Lovelace\nauthor-mail <ada@example.com>\nauthor-time 1700000000\nsummary First notes\nfilename a.md\n\tline one\n" +
		sha + " 2 2\n\tline two\n" +
		zero + " 3 3 1\nauthor Not Committed Yet\nauthor-time 1800000000\nsummary Version of a.md from a.md\nfilename a.md\n\tfresh\n"
	lines := ParseBlame([]byte(raw))
	if len(lines) != 3 || lines[0].Commit != lines[1].Commit || lines[1].Line != 1 || lines[1].Text != "line two" {
		t.Fatalf("%+v", lines)
	}
	if lines[0].Commit.Author != "Ada Lovelace" || lines[0].Commit.Email != "ada@example.com" || lines[0].Commit.Subject != "First notes" {
		t.Fatalf("%+v", lines[0].Commit)
	}
	if !lines[2].Commit.Uncommitted() || lines[0].Commit.Uncommitted() {
		t.Fatal("uncommitted detection wrong")
	}
}

func TestParseLogAndRefs(t *testing.T) {
	commits := ParseLog([]byte("aaa\x1fa1\x1fAda\x1fada@x\x1f1700000000\x1fFix: a, b\x00\nbbb\x1fb1\x1fBo\x1fbo@x\x1f1600000000\x1fInit\x00"))
	if len(commits) != 2 || commits[0].Subject != "Fix: a, b" || commits[1].When.Unix() != 1600000000 {
		t.Fatalf("%+v", commits)
	}
	refs := ParseRefs([]byte("*\x1frefs/heads/main\x1fmain\x1forigin/main\x1f[ahead 1]\x1fabc\x1f1700000000\x1fsubject\n \x1frefs/remotes/origin/HEAD\x1forigin\x1f\x1f\x1fabc\x1f1\x1fs\n \x1frefs/remotes/origin/main\x1forigin/main\x1f\x1f\x1fabc\x1f1\x1fs\n"))
	if len(refs) != 2 || !refs[0].Current || refs[0].Remote || !refs[1].Remote || refs[0].Track != "[ahead 1]" {
		t.Fatalf("%+v", refs)
	}
}

func TestConflictsResolveEachWay(t *testing.T) {
	lines := []string{"top", "<<<<<<< HEAD", "mine", "||||||| base", "orig", "=======", "theirs", "theirs 2", ">>>>>>> feature", "end", "<<<<<<< HEAD", "a", "=======", ">>>>>>> b"}
	cs := FindConflicts(lines)
	if len(cs) != 2 || cs[0].Current != "HEAD" || cs[0].Incoming != "feature" || cs[0].Base != 3 {
		t.Fatalf("%+v", cs)
	}
	if got := cs[0].Resolve(lines, AcceptCurrent); !reflect.DeepEqual(got, []string{"mine"}) {
		t.Fatalf("%q", got)
	}
	if got := cs[0].Resolve(lines, AcceptBoth); !reflect.DeepEqual(got, []string{"mine", "theirs", "theirs 2"}) {
		t.Fatalf("%q", got)
	}
	if got := cs[1].Resolve(lines, AcceptIncoming); len(got) != 0 {
		t.Fatalf("%q", got)
	}
	if c, ok := ConflictAt(cs, 7); !ok || c.Start != 1 {
		t.Fatal("conflict lookup")
	}
	if len(FindConflicts([]string{"<<<<<<<< not", "=======", ">>>>>>>x"})) != 0 {
		t.Fatal("false positive")
	}
}

func TestClassifyGitFailures(t *testing.T) {
	cases := map[string]FailureKind{
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled":              FailAuth,
		"git@github.com: Permission denied (publickey).\r\nfatal: Could not read from remote repository.": FailAuth,
		"remote: HTTP Basic: Access denied\nfatal: Authentication failed for 'https://x/'":                FailAuth,
		"fatal: unable to access 'https://x/': The requested URL returned error: 403":                     FailAuth,
		"fatal: unable to access 'https://x/': Could not resolve host: x":                                 FailNetwork,
		" ! [rejected]        main -> main (fetch first)\nerror: failed to push some refs":                FailRejected,
		"fatal: The current branch topic has no upstream branch.":                                         FailNoUpstream,
		"fatal: Unable to create '/r/.git/index.lock': File exists.":                                      FailIndexLocked,
		"fatal: Not possible to fast-forward, aborting.":                                                  FailDiverged,
		"error: The branch 'x' is not fully merged.":                                                      FailNotFullyMerged,
		"error: Your local changes to the following files would be overwritten by checkout:":              FailOverwrite,
		"fatal: 'origin' does not appear to be a git repository":                                          FailNoRemote,
		"something else entirely": FailUnknown,
	}
	for in, want := range cases {
		if got := Classify(in); got != want {
			t.Errorf("%q: got %d want %d", in, got, want)
		}
	}
	if Friendly(FailAuth, "push") != CredentialsHint {
		t.Fatal("auth message")
	}
}

func TestBranchNameValidation(t *testing.T) {
	for _, bad := range []string{"", "has space", "a..b", "-x", "x.lock", "a/", "a@{b", "x~1"} {
		if ValidBranchName(bad) == "" {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, good := range []string{"feature/x", "fix-1", "日本"} {
		if msg := ValidBranchName(good); msg != "" {
			t.Errorf("%q rejected: %s", good, msg)
		}
	}
}

func TestAutoCommitMessage(t *testing.T) {
	now := time.Date(2026, 12, 8, 14, 3, 0, 0, time.UTC)
	if got := AutoCommitMessage(now, []Entry{{Path: "b.md"}}); got != "vault backup: 2026-12-08 14:03 (b.md)" {
		t.Fatal(got)
	}
	got := AutoCommitMessage(now, []Entry{{Path: "b.md"}, {Path: "a.md"}})
	if got != "vault backup: 2026-12-08 14:03 (2 files)\n\na.md\nb.md" {
		t.Fatalf("%q", got)
	}
}

func TestAgo(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	cases := map[time.Duration]string{30 * time.Second: "just now", time.Minute: "1 minute ago", 3 * time.Hour: "3 hours ago", 50 * 24 * time.Hour: "1 month ago", 800 * 24 * time.Hour: "2 years ago"}
	for d, want := range cases {
		if got := Ago(now, now.Add(-d)); got != want {
			t.Errorf("%v: %q want %q", d, got, want)
		}
	}
}

func TestSplitTextRoundTripsAnyMixOfLineEndings(t *testing.T) {
	rng := rand.New(rand.NewSource(6))
	for range 3000 {
		var b strings.Builder
		for range rng.Intn(6) {
			b.WriteString([]string{"a", "b", ""}[rng.Intn(3)])
			b.WriteString([]string{"\n", "\r\n"}[rng.Intn(2)])
		}
		if rng.Intn(2) == 0 {
			b.WriteString("tail")
		}
		in := b.String()
		if got := string(SplitText([]byte(in)).Bytes()); got != in {
			t.Fatalf("round trip of %q gave %q", in, got)
		}
	}
}

func TestStagingAHunkKeepsUntouchedLineEndings(t *testing.T) {
	base := SplitText([]byte("one\r\ntwo\nthree\r\nfour"))
	h := DiffLines(base.Lines, []string{"one", "TWO", "three", "four"})[0]
	staged := Text{Lines: StageHunk(base.Lines, []string{"one", "TWO", "three", "four"}, h), CRLF: base.CRLF, CRs: StageHunk(base.CRs, []bool{true, true, true, true}, h)}
	if got := string(staged.Bytes()); got != "one\r\nTWO\r\nthree\r\nfour" {
		t.Fatalf("got %q", got)
	}
}
