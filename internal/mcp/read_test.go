package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/app"
	corehistory "mdoffice/internal/core/history"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/ports"
)

type fixedClock struct{ now time.Time }

func (c *fixedClock) Now() time.Time { return c.now }

const fakeKey = "-----BEGIN OPENSSH PRIVATE KEY-----\nnot a real key\n-----END OPENSSH PRIVATE KEY-----\n"

func readFixture(t *testing.T, files map[string]string, tweak func(*settings.Settings)) (*Env, ports.FS, *fixedClock) {
	t.Helper()
	all := map[string]string{}
	for name, body := range files {
		all["/vault/"+name] = body
	}
	fsys := memfs.FromMap(all)
	if err := fsys.MkdirAll("/vault"); err != nil {
		t.Fatal(err)
	}
	prefs := settings.Default()
	prefs.History.Enabled = true
	if tweak != nil {
		tweak(&prefs)
	}
	clock := &fixedClock{now: time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)}
	w := app.NewWorkspace(app.Options{FS: fsys, Clock: clock, Root: "/vault", Settings: func() settings.Settings { return prefs },
		StateDir: "/state", History: history.New(fsys, "/state")})
	return &Env{Workspace: w, Root: "/vault"}, fsys, clock
}

func toolNamed(t *testing.T, env *Env, name string) Tool {
	t.Helper()
	for _, tool := range ReadTools(env) {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("no read tool %s", name)
	return Tool{}
}

func callRead(t *testing.T, env *Env, name string, args any) (Result, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	res, err := toolNamed(t, env, name).Call(context.Background(), raw)
	if err != nil {
		t.Fatalf("%s: internal error %v", name, err)
	}
	if res.IsError {
		return res, nil
	}
	data, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if len(res.Content) == 0 || !strings.Contains(res.Content[len(res.Content)-1].Text, "{") {
		t.Fatalf("%s: text content should carry the JSON, got %+v", name, res.Content)
	}
	return res, out
}

func mustCall(t *testing.T, env *Env, name string, args any) map[string]any {
	t.Helper()
	res, out := callRead(t, env, name, args)
	if res.IsError {
		t.Fatalf("%s %v failed: %s", name, args, res.Content[0].Text)
	}
	return out
}

func mustFail(t *testing.T, env *Env, name string, args any, want string) string {
	t.Helper()
	res, _ := callRead(t, env, name, args)
	if !res.IsError {
		t.Fatalf("%s %v should fail", name, args)
	}
	text := res.Content[0].Text
	if !strings.Contains(text, want) {
		t.Fatalf("%s %v: refusal %q should mention %q", name, args, text, want)
	}
	return text
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func paths(items []any) []string {
	var out []string
	for _, it := range items {
		out = append(out, obj(it)["path"].(string))
	}
	return out
}

var vaultNotes = map[string]string{
	"plan.md":              "---\ntitle: Garden Plan\ntags: [garden, spring]\n---\n# Plan\n\nIntro about tomatoes.\n\n## Seeds\n\nBuy basil and tomatoes.\n- [ ] order seed trays\n\n### Detail\n\nDeep detail.\n\n## Water\n\nDrip line.\n- [x] fix hose\n",
	"journal/visit.md":     "# Visit\n\nSee [[plan]] and [plan seeds](../plan.md#seeds).\nAlso [[missing note]].\n- [ ] call the nursery\n",
	"ideas.md":             "# Ideas\n\nTomatoes on the balcony, linked to [[plan#Water]].\n",
	"budget.md":            "# Budget\n\n| Item | Qty | Price | Total |\n|---|---|---|---|\n| Pots | 2 | 3 | =B2*C2 |\n| Soil | 4 | 5 | =B3*C3 |\n| Sum | | | =SUM(D2:D3) |\n\n| A | B |\n|---|---|\n| 1 | =A2+10 |\n",
	"crlf.md":              "# Top\r\n\r\nfirst\r\n\r\n## Inner\r\n\r\nsecond tomatoes\r\n",
	"leak.md":              "# Notes\n\ntomatoes\n- [ ] leak task\n\n" + fakeKey,
	"drafts/hidden-ish.md": "# Draft\n\ntomatoes in drafts, see [[plan]]\n- [ ] draft task\n",
	".secret/notes.md":     "# Dot\n\ntomatoes\n",
	"id_ed25519":           fakeKey,
	"server.pem":           "certificate body",
}

func vaultEnv(t *testing.T) (*Env, ports.FS, *fixedClock) {
	return readFixture(t, vaultNotes, func(s *settings.Settings) { s.Vault.Ignore = []string{"drafts/"} })
}

func TestReadToolsAreReadOnlyWithSchemas(t *testing.T) {
	env, _, _ := vaultEnv(t)
	tools := ReadTools(env)
	var names []string
	for _, tool := range tools {
		names = append(names, tool.Name)
		if !tool.Annotations.ReadOnlyHint || tool.Annotations.DestructiveHint {
			t.Errorf("%s must be read-only", tool.Name)
		}
		for _, schema := range []json.RawMessage{tool.InputSchema, tool.OutputSchema} {
			var parsed map[string]any
			if err := json.Unmarshal(schema, &parsed); err != nil || parsed["type"] != "object" {
				t.Errorf("%s: bad schema %s (%v)", tool.Name, schema, err)
			}
		}
	}
	want := []string{"search_notes", "list_notes", "read_note", "note_outline", "links", "open_tasks", "daily_note", "table_values", "note_history"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools %v, want %v", names, want)
	}
}

func TestReadToolOutputsCarryRequiredKeys(t *testing.T) {
	env, _, _ := vaultEnv(t)
	if err := env.Workspace.KeepVersion("/vault/plan.md", []byte("old plan\n"), corehistory.Saved); err != nil {
		t.Fatal(err)
	}
	cases := map[string]any{
		"search_notes": map[string]any{"query": "tomatoes"},
		"list_notes":   map[string]any{},
		"read_note":    map[string]any{"path": "plan.md"},
		"note_outline": map[string]any{"path": "plan.md"},
		"links":        map[string]any{"path": "plan.md"},
		"open_tasks":   map[string]any{},
		"daily_note":   map[string]any{"date": "2026-03-04"},
		"table_values": map[string]any{"path": "budget.md"},
		"note_history": map[string]any{"path": "plan.md"},
	}
	for name, args := range cases {
		out := mustCall(t, env, name, args)
		var schema struct {
			Required []string `json:"required"`
		}
		if err := json.Unmarshal(toolNamed(t, env, name).OutputSchema, &schema); err != nil {
			t.Fatal(err)
		}
		for _, key := range schema.Required {
			if _, ok := out[key]; !ok {
				t.Errorf("%s output lacks required %q: %v", name, key, out)
			}
		}
	}
}

func TestSearchNotesFindsTextAndTitles(t *testing.T) {
	env, _, _ := vaultEnv(t)
	out := mustCall(t, env, "search_notes", map[string]any{"query": "tomatoes"})
	got := paths(list(out["results"]))
	slices.Sort(got)
	if want := []string{"crlf.md", "drafts/hidden-ish.md", "ideas.md", "plan.md"}; !slices.Equal(got, want) {
		t.Fatalf("search paths %v, want %v", got, want)
	}
	for _, it := range list(out["results"]) {
		m := obj(it)
		if m["path"] == "ideas.md" {
			if m["line"] != float64(3) || !strings.Contains(m["snippet"].(string), "Tomatoes on the balcony") || m["match"] != "text" {
				t.Fatalf("ideas hit %v", m)
			}
		}
		if m["path"] == "plan.md" && m["title"] != "Garden Plan" {
			t.Fatalf("plan title %v", m["title"])
		}
	}
	byTitle := mustCall(t, env, "search_notes", map[string]any{"query": "Garden Plan"})
	if r := list(byTitle["results"]); len(r) == 0 || obj(r[0])["path"] != "plan.md" {
		t.Fatalf("title search %v", byTitle)
	}
	mustFail(t, env, "search_notes", map[string]any{"query": "  "}, "query")
}

func TestSearchNotesTruncates(t *testing.T) {
	env, _, _ := vaultEnv(t)
	out := mustCall(t, env, "search_notes", map[string]any{"query": "tomatoes", "limit": 1})
	if len(list(out["results"])) != 1 || out["truncated"] != true {
		t.Fatalf("limit 1 should truncate: %v", out)
	}
	full := mustCall(t, env, "search_notes", map[string]any{"query": "tomatoes", "limit": 50})
	if full["truncated"] != false {
		t.Fatalf("all results fit: %v", full)
	}
}

func TestListNotesFollowsVisibilityAndPages(t *testing.T) {
	env, _, _ := vaultEnv(t)
	out := mustCall(t, env, "list_notes", map[string]any{})
	got := paths(list(out["entries"]))
	want := []string{"journal", "budget.md", "crlf.md", "ideas.md", "leak.md", "plan.md"}
	if !slices.Equal(got, want) {
		t.Fatalf("entries %v, want %v", got, want)
	}
	first := obj(list(out["entries"])[0])
	if first["type"] != "folder" {
		t.Fatalf("journal should be a folder: %v", first)
	}
	for _, it := range list(out["entries"]) {
		if m := obj(it); m["path"] == "plan.md" && (m["type"] != "note" || m["title"] != "Garden Plan") {
			t.Fatalf("plan entry %v", m)
		}
	}
	page := mustCall(t, env, "list_notes", map[string]any{"limit": 2})
	if !slices.Equal(paths(list(page["entries"])), want[:2]) || page["truncated"] != true || page["next_cursor"] != "2" {
		t.Fatalf("first page %v", page)
	}
	next := mustCall(t, env, "list_notes", map[string]any{"limit": 2, "cursor": "2"})
	if !slices.Equal(paths(list(next["entries"])), want[2:4]) {
		t.Fatalf("second page %v", next)
	}
	sub := mustCall(t, env, "list_notes", map[string]any{"folder": "journal"})
	if !slices.Equal(paths(list(sub["entries"])), []string{"journal/visit.md"}) {
		t.Fatalf("journal %v", sub)
	}
	mustFail(t, env, "list_notes", map[string]any{"folder": ".secret"}, "hidden")
}

func TestReadNoteWholeAndHeadingSections(t *testing.T) {
	env, _, _ := vaultEnv(t)
	out := mustCall(t, env, "read_note", map[string]any{"path": "plan.md"})
	if out["text"] != vaultNotes["plan.md"] || out["title"] != "Garden Plan" || out["truncated"] != false {
		t.Fatalf("whole note %v", out)
	}
	if tags := list(out["tags"]); len(tags) != 2 || tags[0] != "garden" || tags[1] != "spring" {
		t.Fatalf("tags %v", out["tags"])
	}
	if out["content_hash"] != ContentHash([]byte(vaultNotes["plan.md"])) || !strings.HasPrefix(out["content_hash"].(string), "sha256:") {
		t.Fatalf("hash %v", out["content_hash"])
	}
	if _, err := time.Parse(time.RFC3339Nano, out["mtime"].(string)); err != nil {
		t.Fatalf("mtime %v", out["mtime"])
	}
	seeds := mustCall(t, env, "read_note", map[string]any{"path": "plan.md", "heading": "Seeds"})
	want := "## Seeds\n\nBuy basil and tomatoes.\n- [ ] order seed trays\n\n### Detail\n\nDeep detail.\n\n"
	if seeds["text"] != want || seeds["line"] != float64(9) || seeds["end_line"] != float64(17) {
		t.Fatalf("seeds section %q line %v end %v", seeds["text"], seeds["line"], seeds["end_line"])
	}
	bySlug := mustCall(t, env, "read_note", map[string]any{"path": "plan.md", "heading": "water"})
	if bySlug["text"] != "## Water\n\nDrip line.\n- [x] fix hose\n" || bySlug["content_hash"] != out["content_hash"] {
		t.Fatalf("water section %q", bySlug["text"])
	}
	crlf := mustCall(t, env, "read_note", map[string]any{"path": "crlf.md", "heading": "## Inner"})
	if crlf["text"] != "## Inner\n\nsecond tomatoes\n" || crlf["content_hash"] != ContentHash([]byte(vaultNotes["crlf.md"])) {
		t.Fatalf("crlf section %q", crlf["text"])
	}
	mustFail(t, env, "read_note", map[string]any{"path": "plan.md", "heading": "Nowhere"}, "no heading")
	mustFail(t, env, "read_note", map[string]any{"path": "nope.md"}, "no note")
	mustFail(t, env, "read_note", map[string]any{"path": "journal"}, "folder")
}

func TestReadNoteTruncatesLongNotes(t *testing.T) {
	long := strings.Repeat("é line of filler text\n", maxNoteText/10)
	env, _, _ := readFixture(t, map[string]string{"long.md": long}, nil)
	out := mustCall(t, env, "read_note", map[string]any{"path": "long.md"})
	text := out["text"].(string)
	if out["truncated"] != true || len(text) > maxNoteText || !strings.HasPrefix(long, text) || out["bytes"] != float64(len(long)) {
		t.Fatalf("truncated=%v len=%d", out["truncated"], len(text))
	}
	if out["content_hash"] != ContentHash([]byte(long)) {
		t.Fatal("hash must cover the whole file")
	}
}

func TestReadRefusesUnsafePaths(t *testing.T) {
	env, _, _ := vaultEnv(t)
	cases := map[string]string{
		"../outside.md":        "climbs out",
		"journal/../../etc.md": "climbs out",
		"/etc/passwd":          "absolute",
		"~/notes.md":           "absolute",
		".git/config":          ".git",
		"journal/.git/HEAD":    ".git",
		".mdo":                 ".mdo",
		".secret/notes.md":     "hidden",
		"id_ed25519":           "key or credentials",
		"server.pem":           "key or credentials",
		"leak.md":              "private key",
		`journal\..\..\x.md`:   "climbs out",
	}
	for p, want := range cases {
		for _, tool := range []string{"read_note", "note_outline", "table_values", "links", "note_history"} {
			if tool == "note_history" && p == "leak.md" {
				continue
			}
			text := mustFail(t, env, tool, map[string]any{"path": p}, want)
			if strings.Contains(text, "not a real key") {
				t.Fatalf("%s leaked key text", tool)
			}
		}
	}
}

func TestIgnoredNotesAreFoundLikeFindAnything(t *testing.T) {
	files := map[string]string{}
	for name, body := range vaultNotes {
		files[name] = body
	}
	files[".git/HEAD"] = "ref: refs/heads/main\n"
	files[".gitignore"] = "build/\n"
	files["build/out.md"] = "# Output\n\ntomatoes from the build, see [[plan]]\n- [ ] build task\n"
	env, _, _ := readFixture(t, files, func(s *settings.Settings) { s.Vault.Ignore = []string{"drafts/"} })
	for range 2 {
		found := paths(list(mustCall(t, env, "search_notes", map[string]any{"query": "tomatoes"})["results"]))
		for _, want := range []string{"drafts/hidden-ish.md", "build/out.md"} {
			if !slices.Contains(found, want) {
				t.Fatalf("search did not find ignored %s: %v", want, found)
			}
		}
	}
	tasks := paths(list(mustCall(t, env, "open_tasks", map[string]any{})["tasks"]))
	back := paths(list(mustCall(t, env, "links", map[string]any{"path": "plan.md"})["backlinks"]))
	for _, want := range []string{"drafts/hidden-ish.md", "build/out.md"} {
		if !slices.Contains(tasks, want) || !slices.Contains(back, want) {
			t.Fatalf("ignored %s missing: tasks %v backlinks %v", want, tasks, back)
		}
		if out := mustCall(t, env, "read_note", map[string]any{"path": want}); out["path"] != want {
			t.Fatalf("read_note %s: %v", want, out)
		}
	}
	listed := paths(list(mustCall(t, env, "list_notes", map[string]any{})["entries"]))
	if slices.Contains(listed, "drafts") || !slices.Contains(listed, "build") {
		t.Fatalf("list_notes differs from the file tree: %v", listed)
	}
}

func TestReadSkipsHiddenAndSecretNotes(t *testing.T) {
	env, _, _ := vaultEnv(t)
	for _, q := range []string{"tomatoes", "leak", "draft", "Dot"} {
		out := mustCall(t, env, "search_notes", map[string]any{"query": q})
		for _, p := range paths(list(out["results"])) {
			if p == "leak.md" || strings.HasPrefix(p, ".secret/") {
				t.Fatalf("search %q returned %s", q, p)
			}
		}
	}
	tasks := mustCall(t, env, "open_tasks", map[string]any{})
	for _, p := range paths(list(tasks["tasks"])) {
		if p == "leak.md" || strings.HasPrefix(p, ".secret/") {
			t.Fatalf("open_tasks returned %s", p)
		}
	}
	links := mustCall(t, env, "links", map[string]any{"path": "plan.md"})
	for _, p := range paths(list(links["backlinks"])) {
		if p == "leak.md" || strings.HasPrefix(p, ".secret/") {
			t.Fatalf("backlinks include %s", p)
		}
	}
	data, _ := json.Marshal([]any{tasks, links})
	if strings.Contains(string(data), "not a real key") || strings.Contains(string(data), "leak task") {
		t.Fatal("secret note content leaked")
	}
	mustFail(t, env, "read_note", map[string]any{"path": "leak.md"}, "private key")
	mustFail(t, env, "read_note", map[string]any{"path": ".secret/notes.md"}, "hidden")
}

func TestReadRefusesSymlinkOutOfVault(t *testing.T) {
	base := t.TempDir()
	root, outside := filepath.Join(base, "vault"), filepath.Join(base, "outside")
	for _, dir := range []string{root, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "private.md"), []byte("# Private\n\nfar away words\n- [ ] outside task\n[[home]]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "home.md"), []byte("# Home\n\n- [ ] home task\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "private.md"), filepath.Join(root, "away.md")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "home.md"), filepath.Join(root, "inside.md")); err != nil {
		t.Fatal(err)
	}
	slashRoot := filepath.ToSlash(root)
	prefs := settings.Default()
	w := app.NewWorkspace(app.Options{FS: osfs.New(root), Root: slashRoot, Settings: func() settings.Settings { return prefs }})
	env := &Env{Workspace: w, Root: slashRoot}
	for _, p := range []string{"away.md", "elsewhere/private.md", "elsewhere"} {
		if _, err := VaultPath(env, p); !IsRefusal(err) || !strings.Contains(err.Error(), "outside") {
			t.Fatalf("VaultPath(%s) = %v, want refusal", p, err)
		}
		text := mustFail(t, env, "read_note", map[string]any{"path": p}, "outside")
		if strings.Contains(text, "far away") {
			t.Fatal("leaked outside text")
		}
	}
	abs, err := VaultPath(env, "inside.md")
	if err != nil || abs != slashRoot+"/inside.md" {
		t.Fatalf("link inside the vault should pass: %v %v", abs, err)
	}
	if out := mustCall(t, env, "read_note", map[string]any{"path": "inside.md"}); out["text"] != "# Home\n\n- [ ] home task\n" {
		t.Fatalf("inside link text %v", out["text"])
	}
	far := mustCall(t, env, "search_notes", map[string]any{"query": "far away"})
	if len(list(far["results"])) != 0 {
		t.Fatalf("search reached outside the vault: %v", far)
	}
	home := mustCall(t, env, "search_notes", map[string]any{"query": "home task"})
	if got := paths(list(home["results"])); !slices.Contains(got, "home.md") {
		t.Fatalf("search should find home.md on osfs: %v", got)
	}
	tasks := mustCall(t, env, "open_tasks", map[string]any{})
	taskPaths := paths(list(tasks["tasks"]))
	if !slices.Contains(taskPaths, "home.md") {
		t.Fatalf("open_tasks should list home.md on osfs: %v", taskPaths)
	}
	links := mustCall(t, env, "links", map[string]any{"path": "home.md"})
	for _, p := range append(taskPaths, paths(list(links["backlinks"]))...) {
		if p == "away.md" || strings.HasPrefix(p, "elsewhere") {
			t.Fatalf("outside note %s surfaced", p)
		}
	}
	data, _ := json.Marshal([]any{far, home, tasks, links, mustCall(t, env, "list_notes", map[string]any{})})
	if strings.Contains(string(data), "far away words") || strings.Contains(string(data), "outside task") {
		t.Fatalf("outside content leaked: %s", data)
	}
}

func TestNoteOutlineLevelsAndLines(t *testing.T) {
	env, _, _ := vaultEnv(t)
	out := mustCall(t, env, "note_outline", map[string]any{"path": "plan.md"})
	var got []string
	for _, h := range list(out["headings"]) {
		m := obj(h)
		got = append(got, strings.Repeat("#", int(m["level"].(float64)))+m["text"].(string)+"@"+strconv.Itoa(int(m["line"].(float64)))+"/"+m["slug"].(string))
	}
	want := []string{"#Plan@5/plan", "##Seeds@9/seeds", "###Detail@14/detail", "##Water@18/water"}
	if !slices.Equal(got, want) {
		t.Fatalf("outline %v, want %v", got, want)
	}
}

func TestLinksOutgoingAndBacklinks(t *testing.T) {
	env, _, _ := vaultEnv(t)
	visit := mustCall(t, env, "links", map[string]any{"path": "journal/visit.md"})
	out := list(visit["outgoing"])
	if len(out) != 3 {
		t.Fatalf("outgoing %v", out)
	}
	wiki, md, missing := obj(out[0]), obj(out[1]), obj(out[2])
	if wiki["kind"] != "wiki" || wiki["path"] != "plan.md" || wiki["resolved"] != true || wiki["line"] != float64(3) {
		t.Fatalf("wiki link %v", wiki)
	}
	if md["kind"] != "markdown" || md["path"] != "plan.md" || md["heading"] != "seeds" || md["target_line"] != float64(9) {
		t.Fatalf("markdown link %v", md)
	}
	if missing["resolved"] != false || missing["create_path"] != "missing note.md" || missing["line"] != float64(4) {
		t.Fatalf("missing link %v", missing)
	}
	plan := mustCall(t, env, "links", map[string]any{"path": "plan.md"})
	var back []string
	for _, b := range list(plan["backlinks"]) {
		m := obj(b)
		back = append(back, m["path"].(string)+":"+strconv.Itoa(int(m["line"].(float64))))
	}
	slices.Sort(back)
	if want := []string{"drafts/hidden-ish.md:3", "ideas.md:3", "journal/visit.md:3", "journal/visit.md:3"}; !slices.Equal(back, want) {
		t.Fatalf("backlinks %v, want %v", back, want)
	}
	for _, b := range list(plan["backlinks"]) {
		if m := obj(b); m["path"] == "ideas.md" && !strings.Contains(m["context"].(string), "[[plan#Water]]") {
			t.Fatalf("context %v", m)
		}
	}
}

func TestOpenTasksAcrossNotes(t *testing.T) {
	env, _, _ := vaultEnv(t)
	out := mustCall(t, env, "open_tasks", map[string]any{})
	var got []string
	for _, it := range list(out["tasks"]) {
		m := obj(it)
		got = append(got, m["path"].(string)+":"+strconv.Itoa(int(m["line"].(float64)))+":"+m["task"].(string))
	}
	want := []string{"drafts/hidden-ish.md:4:draft task", "journal/visit.md:5:call the nursery", "plan.md:12:order seed trays"}
	if !slices.Equal(got, want) || out["total"] != float64(3) {
		t.Fatalf("tasks %v, want %v", got, want)
	}
	inJournal := mustCall(t, env, "open_tasks", map[string]any{"folder": "journal"})
	if !slices.Equal(paths(list(inJournal["tasks"])), []string{"journal/visit.md"}) {
		t.Fatalf("journal tasks %v", inJournal)
	}
	capped := mustCall(t, env, "open_tasks", map[string]any{"limit": 1})
	if len(list(capped["tasks"])) != 1 || capped["truncated"] != true || capped["total"] != float64(3) {
		t.Fatalf("capped %v", capped)
	}
}

func TestDailyNoteUsesFolderSettings(t *testing.T) {
	env, _, _ := readFixture(t, map[string]string{
		"days/04.03.2026.md": "# Wednesday\n\n- [ ] water plants\n",
		"other.md":           "# Other\n",
	}, func(s *settings.Settings) {
		s.Plugins["daily"] = settings.Plugin{Enabled: true, Options: map[string]any{"folder": "days", "format": "DD.MM.YYYY"}}
	})
	out := mustCall(t, env, "daily_note", map[string]any{"date": "2026-03-04"})
	if out["exists"] != true || out["path"] != "days/04.03.2026.md" || out["text"] != "# Wednesday\n\n- [ ] water plants\n" {
		t.Fatalf("daily %v", out)
	}
	if out["content_hash"] != ContentHash([]byte("# Wednesday\n\n- [ ] water plants\n")) {
		t.Fatalf("daily hash %v", out["content_hash"])
	}
	res, gone := callRead(t, env, "daily_note", map[string]any{"date": "2026-03-05"})
	if res.IsError || gone["exists"] != false || gone["path"] != "days/05.03.2026.md" || !strings.Contains(res.Content[0].Text, "no daily note") {
		t.Fatalf("missing daily %v %v", res, gone)
	}
	if files := env.Workspace.Files(); slices.Contains(files, "/vault/days/05.03.2026.md") {
		t.Fatal("daily_note must not create the note")
	}
	mustFail(t, env, "daily_note", map[string]any{"date": "March 5"}, "YYYY-MM-DD")
}

func TestTableValuesEvaluatesFormulas(t *testing.T) {
	env, _, _ := vaultEnv(t)
	out := mustCall(t, env, "table_values", map[string]any{"path": "budget.md"})
	if out["tables"] != float64(2) || out["line"] != float64(3) || out["columns"] != float64(4) {
		t.Fatalf("table meta %v", out)
	}
	var lastCol []string
	for _, row := range list(out["rows"]) {
		cells := list(row)
		lastCol = append(lastCol, cells[3].(string))
	}
	if want := []string{"Total", "6", "20", "26"}; !slices.Equal(lastCol, want) {
		t.Fatalf("totals %v, want %v", lastCol, want)
	}
	formulas := list(out["formulas"])
	if len(formulas) != 3 {
		t.Fatalf("formulas %v", formulas)
	}
	sum := obj(formulas[2])
	if sum["cell"] != "D4" || sum["formula"] != "=SUM(D2:D3)" || sum["value"] != "26" {
		t.Fatalf("sum %v", sum)
	}
	second := mustCall(t, env, "table_values", map[string]any{"path": "budget.md", "table_index": 1})
	if row := list(list(second["rows"])[1]); row[1] != "11" {
		t.Fatalf("second table %v", second["rows"])
	}
	mustFail(t, env, "table_values", map[string]any{"path": "budget.md", "table_index": 2}, "has 2 tables")
	mustFail(t, env, "table_values", map[string]any{"path": "ideas.md"}, "no tables")
}

func TestNoteHistoryListsAndShowsVersions(t *testing.T) {
	env, _, clock := vaultEnv(t)
	if err := env.Workspace.KeepVersion("/vault/plan.md", []byte("first draft\n"), corehistory.BeforeEditing); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(2 * time.Hour)
	if err := env.Workspace.KeepVersion("/vault/plan.md", []byte("second draft\n"), corehistory.Saved); err != nil {
		t.Fatal(err)
	}
	out := mustCall(t, env, "note_history", map[string]any{"path": "plan.md"})
	versions := list(out["versions"])
	if len(versions) != 2 || out["total"] != float64(2) {
		t.Fatalf("versions %v", out)
	}
	newest, oldest := obj(versions[0]), obj(versions[1])
	if newest["reason"] != "saved" || oldest["reason"] != "before-editing" || oldest["note"] == "" {
		t.Fatalf("reasons %v %v", newest, oldest)
	}
	if newest["time"] != "2026-03-04T11:00:00Z" {
		t.Fatalf("newest time %v", newest["time"])
	}
	shown := mustCall(t, env, "note_history", map[string]any{"path": "plan.md", "version_id": oldest["id"]})
	if v := obj(shown["version"]); v["text"] != "first draft\n" || v["id"] != oldest["id"] {
		t.Fatalf("version text %v", shown["version"])
	}
	mustFail(t, env, "note_history", map[string]any{"path": "plan.md", "version_id": "nope"}, "no kept version")
	if err := env.Workspace.KeepVersion("/vault/ideas.md", []byte(fakeKey), corehistory.Saved); err != nil {
		t.Fatal(err)
	}
	kept := mustCall(t, env, "note_history", map[string]any{"path": "ideas.md"})
	id := obj(list(kept["versions"])[0])["id"]
	text := mustFail(t, env, "note_history", map[string]any{"path": "ideas.md", "version_id": id}, "private key")
	if strings.Contains(text, "not a real key") {
		t.Fatal("leaked key from history")
	}
}
