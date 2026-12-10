package gitstate

import "testing"

func files(m map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) { s, ok := m[name]; return s, ok }
}

func TestUJOperationReadsEachSequencerState(t *testing.T) {
	cases := []struct {
		name     string
		files    map[string]string
		progress string
		skip     bool
	}{
		{"rebase", map[string]string{"rebase-merge/head-name": "refs/heads/feat/x\n", "rebase-merge/onto": "abc\n", "rebase-merge/msgnum": "2\n", "rebase-merge/end": "3\n", "REBASE_HEAD": "f00d\n"}, "Rebasing feat/x 2/3", true},
		{"rebase-apply", map[string]string{"rebase-apply/head-name": "refs/heads/main", "rebase-apply/next": "1", "rebase-apply/last": "4"}, "Rebasing main 1/4", true},
		{"detached rebase", map[string]string{"rebase-merge/head-name": "detached HEAD", "rebase-merge/msgnum": "1", "rebase-merge/end": "1"}, "Rebasing 1/1", true},
		{"merge", map[string]string{"MERGE_HEAD": "deadbeef\n", "MERGE_MSG": "Merge branch 'topic' into main\n\n# Conflicts:\n"}, "Merging topic into trunk", false},
		{"remote merge", map[string]string{"MERGE_HEAD": "deadbeef\n", "MERGE_MSG": "Merge remote-tracking branch 'origin/dev'\n"}, "Merging origin/dev into trunk", false},
		{"cherry-pick", map[string]string{"CHERRY_PICK_HEAD": "0123456789abcdef\n"}, "Cherry-picking 0123456", true},
		{"revert", map[string]string{"REVERT_HEAD": "fedcba9876543210\n"}, "Reverting fedcba9", true},
	}
	for _, c := range cases {
		o := ParseOperation(files(c.files))
		if !o.Active() {
			t.Fatalf("%s: not active", c.name)
		}
		if got := o.Progress("trunk"); got != c.progress {
			t.Errorf("%s: progress %q, want %q", c.name, got, c.progress)
		}
		if o.CanSkip() != c.skip {
			t.Errorf("%s: skip %v", c.name, o.CanSkip())
		}
	}
	if ParseOperation(files(nil)).Active() {
		t.Fatal("no files is no operation")
	}
}

func TestUJOperationSidesFollowWhoseCommitIsHead(t *testing.T) {
	rebase := Operation{Kind: OpRebase, Onto: "main", Author: "Tomás", Subject: "fix typo"}
	if y, th := rebase.Sides(); y != AcceptIncoming || th != AcceptCurrent {
		t.Fatal("in a rebase HEAD is the upstream, so yours is the incoming side")
	}
	if got := rebase.TheirsLabel(); got != "theirs (Tomás, main, being rebased onto)" {
		t.Fatalf("rebase theirs %q", got)
	}
	if got := rebase.YoursLabel("feat"); got != "your commit “fix typo”" {
		t.Fatalf("rebase yours %q", got)
	}
	for _, k := range []OpKind{OpMerge, OpCherryPick} {
		o := Operation{Kind: k, Merging: "topic", Author: "Noor", Commit: "1234567890"}
		if y, th := o.Sides(); y != AcceptCurrent || th != AcceptIncoming {
			t.Fatalf("%v sides", k)
		}
		if got := o.YoursLabel("dev"); got != "yours (dev)" {
			t.Fatalf("%v yours %q", k, got)
		}
	}
	if got := (Operation{Kind: OpMerge, Merging: "topic", Author: "Noor"}).TheirsLabel(); got != "theirs (Noor, topic)" {
		t.Fatalf("merge theirs %q", got)
	}
	if got := (Operation{Kind: OpRebase}).Finished(); got != "Rebase finished" {
		t.Fatalf("finished %q", got)
	}
}
