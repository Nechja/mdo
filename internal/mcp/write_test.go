package mcp

import (
	"context"
	"encoding/json"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	historystore "mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/ports"
)

type tickingClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *tickingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Second)
	return c.now
}

type racingFS struct {
	*memfs.FS
	race       func(p string)
	raceCreate func(p string)
	raceRename func(p string)
}

func (f *racingFS) RenameNoReplace(from, to string) error {
	if race := f.raceRename; race != nil {
		f.raceRename = nil
		race(to)
	}
	return f.FS.RenameNoReplace(from, to)
}

func (f *racingFS) CreateExclusive(p string, data []byte) error {
	if race := f.raceCreate; race != nil {
		f.raceCreate = nil
		race(p)
	}
	return f.FS.CreateExclusive(p, data)
}

func (f *racingFS) WriteFileIf(p string, data []byte, unchanged func(current []byte) bool) error {
	if race := f.race; race != nil {
		f.race = nil
		race(p)
	}
	return f.FS.WriteFileIf(p, data, unchanged)
}

var (
	_ ports.CheckedWriter    = (*racingFS)(nil)
	_ ports.ExclusiveCreator = (*racingFS)(nil)
	_ ports.NoReplaceRenamer = (*racingFS)(nil)
)

type vaultFixture struct {
	t     *testing.T
	fs    *racingFS
	prefs settings.Settings
	env   *Env
	tools map[string]Tool
}

func newVault(t *testing.T, files map[string]string) *vaultFixture {
	t.Helper()
	mapped := map[string]string{}
	for p, text := range files {
		mapped["/vault/"+p] = text
	}
	f := &vaultFixture{t: t, fs: &racingFS{FS: memfs.FromMap(mapped)}, prefs: settings.Default()}
	if err := f.fs.MkdirAll("/vault"); err != nil {
		t.Fatal(err)
	}
	ws := app.NewWorkspace(app.Options{
		FS:       f.fs,
		Clock:    &tickingClock{now: time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)},
		Root:     "/vault",
		Settings: func() settings.Settings { return f.prefs },
		StateDir: "/state",
		History:  historystore.New(memfs.New(), "/state"),
	})
	if err := ws.ScanVault(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.env = &Env{Workspace: ws, Root: "/vault", Write: true}
	f.tools = map[string]Tool{}
	for _, tool := range WriteTools(f.env) {
		f.tools[tool.Name] = tool
	}
	return f
}

func (f *vaultFixture) call(name string, args map[string]any) Result {
	f.t.Helper()
	tool, ok := f.tools[name]
	if !ok {
		f.t.Fatalf("no tool %s", name)
	}
	data, _ := json.Marshal(args)
	r, err := tool.Call(context.Background(), data)
	if err != nil {
		f.t.Fatalf("%s: internal error %v", name, err)
	}
	return r
}

func (f *vaultFixture) ok(name string, args map[string]any) map[string]any {
	f.t.Helper()
	r := f.call(name, args)
	if r.IsError {
		f.t.Fatalf("%s refused: %s", name, r.Content[0].Text)
	}
	out, _ := r.StructuredContent.(map[string]any)
	if out == nil || out["content_hash"] == "" {
		f.t.Fatalf("%s returned no content_hash: %+v", name, r)
	}
	return out
}

func (f *vaultFixture) refused(name string, args map[string]any) string {
	f.t.Helper()
	r := f.call(name, args)
	if !r.IsError {
		f.t.Fatalf("%s was not refused: %s", name, r.Content[0].Text)
	}
	return r.Content[0].Text
}

func (f *vaultFixture) disk(rel string) string {
	f.t.Helper()
	data, err := f.fs.ReadFile("/vault/" + rel)
	if err != nil {
		f.t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func (f *vaultFixture) put(rel, text string) {
	f.t.Helper()
	if err := f.fs.WriteFile("/vault/"+rel, []byte(text)); err != nil {
		f.t.Fatal(err)
	}
}

func (f *vaultFixture) hash(rel string) string { return ContentHash([]byte(f.disk(rel))) }

func (f *vaultFixture) kept(rel string) []string {
	f.t.Helper()
	var out []string
	for _, v := range f.env.Workspace.Versions("/vault/" + rel) {
		data, err := f.env.Workspace.ReadVersion("/vault/"+rel, v)
		if err != nil {
			f.t.Fatal(err)
		}
		out = append(out, string(data))
	}
	return out
}

func (f *vaultFixture) expectKept(rel, text string) {
	f.t.Helper()
	for _, k := range f.kept(rel) {
		if k == text {
			return
		}
	}
	f.t.Fatalf("history of %s lacks %q; has %q", rel, text, f.kept(rel))
}

func (f *vaultFixture) expectDisk(rel, want string) {
	f.t.Helper()
	if got := f.disk(rel); got != want {
		f.t.Fatalf("%s on disk:\n got %q\nwant %q", rel, got, want)
	}
}

func TestWriteToolsAreMarkedAsWrites(t *testing.T) {
	f := newVault(t, nil)
	destructive := map[string]bool{"replace_in_note": true, "restore_version": true, "rename_note": true}
	if len(f.tools) != 7 {
		t.Fatalf("got %d write tools", len(f.tools))
	}
	for name, tool := range f.tools {
		if tool.Annotations.ReadOnlyHint {
			t.Errorf("%s claims to be read-only", name)
		}
		if tool.Annotations.DestructiveHint != destructive[name] {
			t.Errorf("%s destructive=%v", name, tool.Annotations.DestructiveHint)
		}
		if !json.Valid(tool.InputSchema) {
			t.Errorf("%s has an invalid schema", name)
		}
		if strings.Contains(name, "delete") {
			t.Errorf("%s deletes", name)
		}
	}
}

func TestCreateNoteMakesFoldersAndNeverOverwrites(t *testing.T) {
	f := newVault(t, map[string]string{"kept.md": "original\n"})
	out := f.ok("create_note", map[string]any{"path": "projects/ideas/plan", "text": "# Plan\nfirst step"})
	f.expectDisk("projects/ideas/plan.md", "# Plan\nfirst step\n")
	if out["content_hash"] != f.hash("projects/ideas/plan.md") || out["path"] != "projects/ideas/plan.md" {
		t.Fatalf("result %+v", out)
	}
	f.refused("create_note", map[string]any{"path": "kept.md", "text": "replacement"})
	f.expectDisk("kept.md", "original\n")
	same := f.ok("create_note", map[string]any{"path": "kept.md", "text": "replacement", "if_missing": false})
	f.expectDisk("kept.md", "original\n")
	if same["created"] != false || same["content_hash"] != f.hash("kept.md") {
		t.Fatalf("result %+v", same)
	}
}

func TestCreateNoteUsesTheFilenameRules(t *testing.T) {
	f := newVault(t, nil)
	for _, name := range []string{"what?.md", "a:b.md", "notes/CON.md", "trailing. ", "x<y"} {
		f.refused("create_note", map[string]any{"path": name, "text": "x"})
	}
	entries, _ := f.fs.ReadDir("/vault")
	if len(entries) != 0 {
		t.Fatalf("refused names left files: %d", len(entries))
	}
}

func TestWriteToolsRefuseUnsafePaths(t *testing.T) {
	f := newVault(t, map[string]string{"note.md": "- [ ] a\n", ".git/config": "[core]\n", ".hidden.md": "x\n", "id_rsa": "x\n", "key.md": "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n"})
	f.fs.WriteFile("/outside.md", []byte("outside\n"))
	bad := []string{"../outside.md", "/outside.md", "/vault/note.md", "~/note.md", ".git/config", ".hidden.md", "id_rsa", "sub/../../outside.md", ".mdo/x.md", ""}
	for _, p := range bad {
		f.refused("append_to_note", map[string]any{"path": p, "text": "added"})
		f.refused("create_note", map[string]any{"path": p, "text": "added"})
		f.refused("rename_note", map[string]any{"path": "note.md", "new_path": p})
	}
	f.refused("append_to_note", map[string]any{"path": "key.md", "text": "added"})
	f.refused("rename_note", map[string]any{"path": "key.md", "new_path": "plain.md"})
	f.expectDisk("note.md", "- [ ] a\n")
	f.expectDisk(".git/config", "[core]\n")
	f.expectDisk("key.md", "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n")
	if data, _ := f.fs.ReadFile("/outside.md"); string(data) != "outside\n" {
		t.Fatalf("outside file changed: %q", data)
	}
}

func TestAppendKeepsHistoryAndAppendsAtEndOrSection(t *testing.T) {
	before := "# Trip\n\n## Packing\n- tent\n\n## Route\nnorth\n"
	f := newVault(t, map[string]string{"trip.md": before})
	f.ok("append_to_note", map[string]any{"path": "trip.md", "text": "- stove\n- map", "heading": "Packing"})
	f.expectDisk("trip.md", "# Trip\n\n## Packing\n- tent\n- stove\n- map\n\n## Route\nnorth\n")
	f.expectKept("trip.md", before)
	out := f.ok("append_to_note", map[string]any{"path": "trip.md", "text": "then east"})
	f.expectDisk("trip.md", "# Trip\n\n## Packing\n- tent\n- stove\n- map\n\n## Route\nnorth\nthen east\n")
	if out["content_hash"] != f.hash("trip.md") {
		t.Fatal("content_hash does not match the bytes on disk")
	}
	f.refused("append_to_note", map[string]any{"path": "trip.md", "text": "x", "heading": "Nowhere"})
}

func TestAppendWithoutFinalNewline(t *testing.T) {
	f := newVault(t, map[string]string{"n.md": "line one"})
	f.ok("append_to_note", map[string]any{"path": "n.md", "text": "line two"})
	f.expectDisk("n.md", "line one\nline two\n")
}

func TestStaleExpectedHashIsRefused(t *testing.T) {
	f := newVault(t, map[string]string{"n.md": "one\n"})
	stale := f.hash("n.md")
	f.put("n.md", "one\nedited elsewhere\n")
	f.refused("append_to_note", map[string]any{"path": "n.md", "text": "two", "expected_hash": stale})
	f.refused("replace_in_note", map[string]any{"path": "n.md", "old_text": "one", "new_text": "1", "expected_hash": stale})
	f.expectDisk("n.md", "one\nedited elsewhere\n")
}

func TestChangedMeanwhileIsRefusedForEveryEdit(t *testing.T) {
	cases := []struct {
		name string
		args map[string]any
	}{
		{"append_to_note", map[string]any{"path": "n.md", "text": "added"}},
		{"add_task", map[string]any{"path": "n.md", "text": "call back"}},
		{"set_task", map[string]any{"path": "n.md", "line": 2, "done": true, "text": "water plants"}},
		{"replace_in_note", map[string]any{"path": "n.md", "old_text": "title", "new_text": "heading"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			original := "# title\n- [ ] water plants\n"
			f := newVault(t, map[string]string{"n.md": original})
			c.args["expected_hash"] = f.hash("n.md")
			if c.name == "add_task" {
				delete(c.args, "expected_hash")
			}
			f.fs.race = func(p string) { f.fs.FS.WriteFile(p, []byte("their edit\n")) }
			f.refused(c.name, c.args)
			f.expectDisk("n.md", "their edit\n")
			f.expectKept("n.md", original)
		})
	}
}

func TestHistoryOffRefusesEveryWrite(t *testing.T) {
	f := newVault(t, map[string]string{"n.md": "- [ ] a\n", "m.md": "[n](n.md)\n"})
	f.prefs.History.Enabled = false
	h := f.hash("n.md")
	calls := []struct {
		name string
		args map[string]any
	}{
		{"create_note", map[string]any{"path": "new.md", "text": "x"}},
		{"append_to_note", map[string]any{"path": "n.md", "text": "x"}},
		{"add_task", map[string]any{"path": "n.md", "text": "x"}},
		{"add_task", map[string]any{"text": "x"}},
		{"set_task", map[string]any{"path": "n.md", "line": 1, "done": true, "text": "a"}},
		{"replace_in_note", map[string]any{"path": "n.md", "old_text": "a", "new_text": "b", "expected_hash": h}},
		{"restore_version", map[string]any{"path": "n.md", "version_id": "x", "expected_hash": h}},
		{"rename_note", map[string]any{"path": "n.md", "new_path": "o.md"}},
	}
	for _, c := range calls {
		if msg := f.refused(c.name, c.args); !strings.Contains(msg, "Local History") {
			t.Errorf("%s refused without naming Local History: %s", c.name, msg)
		}
	}
	f.expectDisk("n.md", "- [ ] a\n")
	f.expectDisk("m.md", "[n](n.md)\n")
	if _, err := f.fs.Stat("/vault/new.md"); err == nil {
		t.Fatal("create_note wrote with history off")
	}
	if _, err := f.fs.Stat("/vault/o.md"); err == nil {
		t.Fatal("rename_note renamed with history off")
	}
}

func TestCRLFNoteKeepsItsLineEndings(t *testing.T) {
	before := "## List\r\n- [ ] one\r\n\r\n## Later\r\nsome\r\n"
	f := newVault(t, map[string]string{"w.md": before})
	f.ok("add_task", map[string]any{"path": "w.md", "text": "two", "heading": "List"})
	f.expectDisk("w.md", "## List\r\n- [ ] one\r\n- [ ] two\r\n\r\n## Later\r\nsome\r\n")
	f.ok("set_task", map[string]any{"path": "w.md", "line": 3, "done": true, "text": "two"})
	f.expectDisk("w.md", "## List\r\n- [ ] one\r\n- [x] two\r\n\r\n## Later\r\nsome\r\n")
	f.ok("replace_in_note", map[string]any{"path": "w.md", "old_text": "Later\nsome", "new_text": "Soon\nmore", "expected_hash": f.hash("w.md")})
	f.expectDisk("w.md", "## List\r\n- [ ] one\r\n- [x] two\r\n\r\n## Soon\r\nmore\r\n")
	f.ok("append_to_note", map[string]any{"path": "w.md", "text": "end"})
	f.expectDisk("w.md", "## List\r\n- [ ] one\r\n- [x] two\r\n\r\n## Soon\r\nmore\r\nend\r\n")
	f.ok("replace_in_note", map[string]any{"path": "w.md", "old_text": "more", "new_text": "more\nextra", "expected_hash": f.hash("w.md")})
	f.expectDisk("w.md", "## List\r\n- [ ] one\r\n- [x] two\r\n\r\n## Soon\r\nmore\r\nextra\r\nend\r\n")
	f.expectKept("w.md", before)
}

func TestBOMNoteKeepsItsByteOrderMark(t *testing.T) {
	before := "\ufeff# Inbox\n- [ ] first\n"
	f := newVault(t, map[string]string{"b.md": before})
	f.ok("add_task", map[string]any{"path": "b.md", "text": "second", "heading": "Inbox"})
	f.expectDisk("b.md", "\ufeff# Inbox\n- [ ] first\n- [ ] second\n")
	out := f.ok("replace_in_note", map[string]any{"path": "b.md", "old_text": "# Inbox", "new_text": "# Box", "expected_hash": f.hash("b.md")})
	f.expectDisk("b.md", "\ufeff# Box\n- [ ] first\n- [ ] second\n")
	if out["line"] != float64(1) && out["line"] != 1 {
		t.Fatalf("line %v", out["line"])
	}
	f.ok("set_task", map[string]any{"path": "b.md", "line": 2, "done": true, "text": "first"})
	f.expectDisk("b.md", "\ufeff# Box\n- [x] first\n- [ ] second\n")
	f.expectKept("b.md", before)
}

func TestUTF16NoteKeepsItsEncoding(t *testing.T) {
	utf16 := func(s string) string {
		out := []byte{0xFF, 0xFE}
		for _, r := range s {
			out = append(out, byte(r), byte(r>>8))
		}
		return string(out)
	}
	f := newVault(t, map[string]string{"u.md": utf16("# U\n")})
	f.ok("append_to_note", map[string]any{"path": "u.md", "text": "more"})
	f.expectDisk("u.md", utf16("# U\nmore\n"))
}

func TestSetTask(t *testing.T) {
	before := "# Day\n- [ ] water plants\n* [x] post letter\n1. [ ] numbered\n"
	f := newVault(t, map[string]string{"d.md": before})
	f.ok("set_task", map[string]any{"path": "d.md", "line": 2, "done": true, "text": "water plants"})
	f.ok("set_task", map[string]any{"path": "d.md", "line": 3, "done": false, "text": "post letter"})
	f.ok("set_task", map[string]any{"path": "d.md", "line": 4, "done": true, "text": "numbered"})
	f.expectDisk("d.md", "# Day\n- [x] water plants\n* [ ] post letter\n1. [x] numbered\n")
	f.expectKept("d.md", before)
}

func TestSetTaskRefusesAStaleLine(t *testing.T) {
	f := newVault(t, map[string]string{"d.md": "# Day\n- [ ] water plants\n- [ ] post letter\n"})
	f.put("d.md", "# Day\n- [ ] inserted above\n- [ ] water plants\n- [ ] post letter\n")
	f.refused("set_task", map[string]any{"path": "d.md", "line": 2, "done": true, "text": "water plants"})
	f.refused("set_task", map[string]any{"path": "d.md", "line": 1, "done": true, "text": "Day"})
	f.refused("set_task", map[string]any{"path": "d.md", "line": 9, "done": true, "text": "water plants"})
	f.expectDisk("d.md", "# Day\n- [ ] inserted above\n- [ ] water plants\n- [ ] post letter\n")
}

func TestReplaceInNote(t *testing.T) {
	before := "alpha\nbeta gamma\ndelta\n"
	f := newVault(t, map[string]string{"r.md": before})
	out := f.ok("replace_in_note", map[string]any{"path": "r.md", "old_text": "gamma", "new_text": "GAMMA", "expected_hash": f.hash("r.md")})
	f.expectDisk("r.md", "alpha\nbeta GAMMA\ndelta\n")
	if out["line"] != 2 && out["line"] != float64(2) {
		t.Fatalf("line %v", out["line"])
	}
	f.expectKept("r.md", before)
}

func TestReplaceInNoteNeedsExactlyOneMatch(t *testing.T) {
	before := "same\nother\nsame\n"
	f := newVault(t, map[string]string{"r.md": before})
	h := f.hash("r.md")
	if msg := f.refused("replace_in_note", map[string]any{"path": "r.md", "old_text": "missing", "new_text": "x", "expected_hash": h}); !strings.Contains(msg, "does not occur") {
		t.Fatalf("zero matches: %s", msg)
	}
	if msg := f.refused("replace_in_note", map[string]any{"path": "r.md", "old_text": "same", "new_text": "x", "expected_hash": h}); !strings.Contains(msg, "2 times") {
		t.Fatalf("two matches: %s", msg)
	}
	f.refused("replace_in_note", map[string]any{"path": "r.md", "old_text": "other", "new_text": "x"})
	f.expectDisk("r.md", before)
	if len(f.kept("r.md")) != 0 {
		t.Fatalf("refused replaces left history: %q", f.kept("r.md"))
	}
}

func TestRestoreVersionCanBeUndone(t *testing.T) {
	first := "first draft\n"
	f := newVault(t, map[string]string{"v.md": first})
	f.ok("replace_in_note", map[string]any{"path": "v.md", "old_text": "first", "new_text": "second", "expected_hash": f.hash("v.md")})
	second := f.disk("v.md")
	versionOf := func(text string) string {
		for _, v := range f.env.Workspace.Versions("/vault/v.md") {
			data, _ := f.env.Workspace.ReadVersion("/vault/v.md", v)
			if string(data) == text {
				return v.ID
			}
		}
		t.Fatalf("no version holds %q; history %q", text, f.kept("v.md"))
		return ""
	}
	f.refused("restore_version", map[string]any{"path": "v.md", "version_id": versionOf(first), "expected_hash": ContentHash([]byte(first))})
	f.expectDisk("v.md", second)
	f.ok("restore_version", map[string]any{"path": "v.md", "version_id": versionOf(first), "expected_hash": f.hash("v.md")})
	f.expectDisk("v.md", first)
	f.ok("restore_version", map[string]any{"path": "v.md", "version_id": versionOf(second), "expected_hash": f.hash("v.md")})
	f.expectDisk("v.md", second)
	f.refused("restore_version", map[string]any{"path": "v.md", "version_id": "no-such-version", "expected_hash": f.hash("v.md")})
}

func TestRenameUpdatesBacklinks(t *testing.T) {
	f := newVault(t, map[string]string{
		"ideas.md":      "# Ideas\n",
		"index.md":      "See [ideas](ideas.md) and [[ideas]].\n",
		"crlf.md":       "\ufeffLink: [i](ideas.md)\r\nend\r\n",
		"unrelated.md":  "nothing here\n",
		"sub/nested.md": "[up](../ideas.md)\n",
	})
	out := f.ok("rename_note", map[string]any{"path": "ideas.md", "new_path": "archive/old-ideas.md"})
	f.expectDisk("archive/old-ideas.md", "# Ideas\n")
	if _, err := f.fs.Stat("/vault/ideas.md"); err == nil {
		t.Fatal("old file is still there")
	}
	index := f.disk("index.md")
	if !strings.Contains(index, "archive/old-ideas.md") || strings.Contains(index, "(ideas.md)") {
		t.Fatalf("index.md links not updated: %q", index)
	}
	crlf := f.disk("crlf.md")
	if !strings.HasPrefix(crlf, "\ufeffLink: [i](archive/old-ideas.md)\r\n") || !strings.HasSuffix(crlf, "end\r\n") {
		t.Fatalf("crlf.md: %q", crlf)
	}
	if nested := f.disk("sub/nested.md"); !strings.Contains(nested, "../archive/old-ideas.md") {
		t.Fatalf("nested: %q", nested)
	}
	f.expectDisk("unrelated.md", "nothing here\n")
	f.expectKept("index.md", "See [ideas](ideas.md) and [[ideas]].\n")
	f.expectKept("crlf.md", "\ufeffLink: [i](ideas.md)\r\nend\r\n")
	f.expectKept("archive/old-ideas.md", "# Ideas\n")
	if n, _ := out["updated_links"].(int); n < 3 {
		t.Fatalf("updated_links %v", out["updated_links"])
	}
}

func TestRenameWithoutLinkUpdates(t *testing.T) {
	f := newVault(t, map[string]string{"a.md": "A\n", "b.md": "[a](a.md)\n"})
	f.ok("rename_note", map[string]any{"path": "a.md", "new_path": "c.md", "update_links": false})
	f.expectDisk("c.md", "A\n")
	f.expectDisk("b.md", "[a](a.md)\n")
	f.expectKept("c.md", "A\n")
}

func TestRenameRefusesAnExistingTarget(t *testing.T) {
	f := newVault(t, map[string]string{"a.md": "A\n", "b.md": "B\n", "l.md": "[a](a.md)\n"})
	f.refused("rename_note", map[string]any{"path": "a.md", "new_path": "b.md"})
	f.refused("rename_note", map[string]any{"path": "missing.md", "new_path": "z.md"})
	f.refused("rename_note", map[string]any{"path": "a.md", "new_path": "bad?.md"})
	f.expectDisk("a.md", "A\n")
	f.expectDisk("b.md", "B\n")
	f.expectDisk("l.md", "[a](a.md)\n")
}

func TestRenameRefusesATargetThatAppearsMeanwhile(t *testing.T) {
	for _, updateLinks := range []bool{true, false} {
		f := newVault(t, map[string]string{"draft.md": "draft text\n", "l.md": "[d](draft.md)\n"})
		f.fs.raceRename = func(p string) {
			if err := f.fs.FS.WriteFile(p, []byte("arrived from sync\n")); err != nil {
				t.Fatal(err)
			}
		}
		text := f.refused("rename_note", map[string]any{"path": "draft.md", "new_path": "final.md", "update_links": updateLinks})
		if !strings.Contains(text, "already exists") {
			t.Errorf("update_links=%v: refusal %q", updateLinks, text)
		}
		f.expectDisk("draft.md", "draft text\n")
		f.expectDisk("final.md", "arrived from sync\n")
		f.expectDisk("l.md", "[d](draft.md)\n")
	}
}

func TestAddTaskGoesToTodaysDailyNoteFromTheTemplate(t *testing.T) {
	f := newVault(t, map[string]string{"templates/day.md": "# {{date:YYYY-MM-DD}}\n\n## Tasks\n\n## Notes\n"})
	f.prefs.Plugins = map[string]settings.Plugin{"daily": {Enabled: true, Options: map[string]any{
		"folder": "journal", "format": "YYYY-MM-DD", "template": "templates/day",
	}}}
	today := time.Now().Format("2006-01-02")
	out := f.ok("add_task", map[string]any{"text": "book dentist", "heading": "Tasks"})
	rel := "journal/" + today + ".md"
	if out["path"] != rel {
		t.Fatalf("task went to %v, want %s", out["path"], rel)
	}
	f.expectDisk(rel, "# "+today+"\n\n## Tasks\n- [ ] book dentist\n\n## Notes\n")
	f.ok("add_task", map[string]any{"text": "buy stamps"})
	f.expectDisk(rel, "# "+today+"\n\n## Tasks\n- [ ] book dentist\n\n## Notes\n- [ ] buy stamps\n")
	f.expectDisk("templates/day.md", "# {{date:YYYY-MM-DD}}\n\n## Tasks\n\n## Notes\n")
}

func TestAddTaskToANamedNote(t *testing.T) {
	f := newVault(t, map[string]string{"todo.md": "# Todo\n- [ ] old\n"})
	out := f.ok("add_task", map[string]any{"path": "todo.md", "text": "new one"})
	f.expectDisk("todo.md", "# Todo\n- [ ] old\n- [ ] new one\n")
	if out["line"] != 3 {
		t.Fatalf("line %v", out["line"])
	}
	f.refused("add_task", map[string]any{"path": "todo.md", "text": "two\nlines"})
	f.refused("add_task", map[string]any{"path": "missing.md", "text": "x"})
	f.expectKept("todo.md", "# Todo\n- [ ] old\n")
}

func TestReplaceInNoteWithALink(t *testing.T) {
	before := "Source: https://a.example/b?c=d#e\n"
	f := newVault(t, map[string]string{"l.md": before})
	f.ok("replace_in_note", map[string]any{"path": "l.md", "old_text": "https://a.example/b?c=d#e", "new_text": "https://z.example/y: \\new/", "expected_hash": f.hash("l.md")})
	f.expectDisk("l.md", "Source: https://z.example/y: \\new/\n")
	f.expectKept("l.md", before)
}

func TestSetTaskByHashAlone(t *testing.T) {
	f := newVault(t, map[string]string{"d.md": "# Day\n- [ ] water plants\n"})
	f.refused("set_task", map[string]any{"path": "d.md", "line": 2, "done": true})
	f.refused("set_task", map[string]any{"path": "d.md", "line": 1, "done": true, "expected_hash": f.hash("d.md")})
	f.ok("set_task", map[string]any{"path": "d.md", "line": 2, "done": true, "expected_hash": f.hash("d.md")})
	f.expectDisk("d.md", "# Day\n- [x] water plants\n")
}

func TestCreateNoteNeverOverwritesAFileThatAppearsMeanwhile(t *testing.T) {
	for _, c := range []struct {
		name string
		args map[string]any
		file string
	}{
		{"new note", map[string]any{"path": "inbox/idea", "text": "# Idea\nmine"}, "inbox/idea.md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newVault(t, nil)
			f.fs.raceCreate = func(p string) {
				f.fs.FS.MkdirAll(path.Dir(p))
				f.fs.FS.WriteFile(p, []byte("their text\n"))
			}
			if msg := f.refused("create_note", c.args); !strings.Contains(msg, "already exists") {
				t.Fatalf("refusal %q", msg)
			}
			f.expectDisk(c.file, "their text\n")
		})
	}
	f := newVault(t, nil)
	f.fs.raceCreate = func(p string) { f.fs.FS.WriteFile(p, []byte("their text\n")) }
	out := f.ok("create_note", map[string]any{"path": "plan.md", "text": "mine", "if_missing": false})
	if out["created"] != false || out["content_hash"] != f.hash("plan.md") {
		t.Fatalf("result %+v", out)
	}
	f.expectDisk("plan.md", "their text\n")
}

func TestDailyNoteWithTheSameNameAppearingMeanwhileIsKept(t *testing.T) {
	f := newVault(t, nil)
	f.prefs.Plugins = map[string]settings.Plugin{"daily": {Enabled: true, Options: map[string]any{"folder": "days", "format": "YYYY-MM-DD"}}}
	f.fs.raceCreate = func(p string) {
		f.fs.FS.MkdirAll(path.Dir(p))
		f.fs.FS.WriteFile(p, []byte("# Written in the app\n"))
	}
	f.refused("add_task", map[string]any{"text": "water plants"})
	f.expectDisk("days/"+time.Now().Format("2006-01-02")+".md", "# Written in the app\n")
}

func TestCreateNoteLeavesNothingWhenRefused(t *testing.T) {
	f := newVault(t, nil)
	f.prefs.History.Enabled = false
	f.refused("create_note", map[string]any{"path": "a/b.md", "text": "x"})
	f.refused("add_task", map[string]any{"text": "x"})
	if entries, _ := f.fs.ReadDir("/vault"); len(entries) != 0 {
		t.Fatalf("a refused create left %d entries", len(entries))
	}
}

func codeProject(t *testing.T, files map[string]string, personal string) *vaultFixture {
	t.Helper()
	files["go.mod"] = "module example.com/tool\n"
	files["main.go"] = "package main\n"
	f := newVault(t, files)
	f.env.CodeProject = true
	f.prefs.Plugins = map[string]settings.Plugin{"daily": {Enabled: true, Options: map[string]any{"folder": "journal", "format": "YYYY-MM-DD"}}}
	f.prefs.Vault.Root = personal
	return f
}

func noJournal(t *testing.T, f *vaultFixture) {
	t.Helper()
	for _, dir := range []string{"/vault/journal", "journal", "/journal"} {
		if _, err := f.fs.Stat(dir); err == nil {
			t.Fatalf("a daily note folder appeared at %s", dir)
		}
	}
}

func TestCodeProjectKeepsTodaysNoteOutOfTheRepo(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	t.Run("personal notes folder", func(t *testing.T) {
		f := codeProject(t, map[string]string{}, "/notes")
		f.fs.MkdirAll("/notes")
		if msg := f.refused("add_task", map[string]any{"text": "fix the build"}); !strings.Contains(msg, "/notes/journal/"+today+".md") {
			t.Fatalf("refusal does not name the personal note: %s", msg)
		}
		reads := ReadTools(f.env)
		for _, tool := range reads {
			if tool.Name != "daily_note" {
				continue
			}
			r, err := tool.Call(context.Background(), json.RawMessage(`{}`))
			if err != nil || !r.IsError || !strings.Contains(r.Content[0].Text, "code project") {
				t.Fatalf("daily_note in a code project: %+v %v", r, err)
			}
		}
		noJournal(t, f)
		if _, err := f.fs.Stat("/notes/journal"); err == nil {
			t.Fatal("wrote outside the served folder")
		}
	})
	t.Run("no notes folder", func(t *testing.T) {
		f := codeProject(t, map[string]string{}, "")
		if msg := f.refused("add_task", map[string]any{"text": "fix the build"}); !strings.Contains(msg, "code project") {
			t.Fatalf("refusal %s", msg)
		}
		noJournal(t, f)
	})
	t.Run("repo already keeps daily notes", func(t *testing.T) {
		f := codeProject(t, map[string]string{"journal/2026-01-02.md": "# Old day\n"}, "/notes")
		f.fs.MkdirAll("/notes")
		out := f.ok("add_task", map[string]any{"text": "fix the build"})
		if out["path"] != "journal/"+today+".md" {
			t.Fatalf("task went to %v", out["path"])
		}
		if !strings.Contains(f.disk("journal/"+today+".md"), "- [ ] fix the build\n") {
			t.Fatalf("today's note %q", f.disk("journal/"+today+".md"))
		}
	})
	t.Run("not a code project", func(t *testing.T) {
		f := codeProject(t, map[string]string{}, "/notes")
		f.env.CodeProject = false
		f.fs.MkdirAll("/notes")
		if out := f.ok("add_task", map[string]any{"text": "fix the build"}); out["path"] != "journal/"+today+".md" {
			t.Fatalf("task went to %v", out["path"])
		}
	})
}

func TestEveryOpenTaskCanBeChecked(t *testing.T) {
	note := "# Tasks\n\n- [ ] plain\n  * [ ] nested star\n1. [ ] ordered\n2) [ ] paren\n> - [ ] quoted\n+ [ ]\ttabbed\n- [x] done\n"
	f := newVault(t, map[string]string{"t.md": note})
	tasks := ReadTools(f.env)
	var open Tool
	for _, tool := range tasks {
		if tool.Name == "open_tasks" {
			open = tool
		}
	}
	r, err := open.Call(context.Background(), json.RawMessage(`{}`))
	if err != nil || r.IsError {
		t.Fatalf("open_tasks %+v %v", r, err)
	}
	data, _ := json.Marshal(r.StructuredContent)
	var listed struct {
		Tasks []struct {
			Line int    `json:"line"`
			Task string `json:"task"`
		} `json:"tasks"`
	}
	json.Unmarshal(data, &listed)
	if len(listed.Tasks) != 6 {
		t.Fatalf("open tasks %+v", listed.Tasks)
	}
	for _, task := range listed.Tasks {
		f.ok("set_task", map[string]any{"path": "t.md", "line": task.Line, "done": true, "text": task.Task})
	}
	f.expectDisk("t.md", "# Tasks\n\n- [x] plain\n  * [x] nested star\n1. [x] ordered\n2) [x] paren\n> - [x] quoted\n+ [x]\ttabbed\n- [x] done\n")
}

func TestHeadingsInsideCodeAreNotSections(t *testing.T) {
	f := newVault(t, map[string]string{"c.md": "# Setup\n\n```sh\n# Setup\necho hi\n```\n\n## Next\nlater\n"})
	f.ok("append_to_note", map[string]any{"path": "c.md", "heading": "Setup", "text": "step two"})
	f.expectDisk("c.md", "# Setup\n\n```sh\n# Setup\necho hi\n```\n\n## Next\nlater\nstep two\n")
	f.ok("append_to_note", map[string]any{"path": "c.md", "heading": "next", "text": "by slug"})
	f.expectDisk("c.md", "# Setup\n\n```sh\n# Setup\necho hi\n```\n\n## Next\nlater\nstep two\nby slug\n")
}
