package mcp_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

type client struct {
	t      *testing.T
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	lines  chan string
	stderr *bytes.Buffer
	exited chan error
	nextID int
	home   string
}

type rpcReply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type toolResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent"`
	IsError           bool            `json:"isError"`
}

func (r toolResult) text() string {
	var parts []string
	for _, c := range r.Content {
		parts = append(parts, c.Text)
	}
	return strings.Join(parts, "\n")
}

func sandbox(t *testing.T) (home string, env []string) {
	t.Helper()
	home = t.TempDir()
	return home, []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"USERPROFILE=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"),
		"GIT_CEILING_DIRECTORIES=" + filepath.Dir(home),
	}
}

func notesVault(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func command(t *testing.T, env []string, dir string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(rig.Build(t, "./cmd/mdo"), append([]string{"mcp"}, args...)...)
	cmd.Env = env
	cmd.Dir = dir
	return cmd
}

func launch(t *testing.T, args ...string) *client {
	t.Helper()
	home, env := sandbox(t)
	return launchIn(t, home, env, args...)
}

func launchIn(t *testing.T, home string, env []string, args ...string) *client {
	t.Helper()
	cmd := command(t, env, home, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	c := &client{t: t, cmd: cmd, stdin: stdin, lines: make(chan string, 64), stderr: &bytes.Buffer{}, exited: make(chan error, 1), home: home}
	cmd.Stderr = c.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		r := bufio.NewReader(stdout)
		for {
			line, err := r.ReadString('\n')
			if line != "" {
				c.lines <- line
			}
			if err != nil {
				close(c.lines)
				c.exited <- cmd.Wait()
				return
			}
		}
	}()
	t.Cleanup(func() {
		stdin.Close()
		select {
		case <-c.exited:
		case <-time.After(10 * time.Second):
			cmd.Process.Kill()
		}
		if t.Failed() {
			t.Logf("stderr:\n%s", c.stderr)
		}
	})
	return c
}

func (c *client) send(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.stdin, line+"\n"); err != nil {
		c.t.Fatalf("send: %v", err)
	}
}

func (c *client) next() rpcReply {
	c.t.Helper()
	select {
	case line, ok := <-c.lines:
		if !ok {
			c.t.Fatal("mdo mcp closed stdout")
		}
		var r rpcReply
		if err := json.Unmarshal([]byte(line), &r); err != nil || r.JSONRPC != "2.0" {
			c.t.Fatalf("stdout carried a non-protocol line: %q", line)
		}
		return r
	case <-time.After(20 * time.Second):
		c.t.Fatal("no reply from mdo mcp")
	}
	return rpcReply{}
}

func (c *client) request(method string, params any) rpcReply {
	c.t.Helper()
	c.nextID++
	msg := map[string]any{"jsonrpc": "2.0", "id": c.nextID, "method": method}
	if params != nil {
		msg["params"] = params
	}
	data, _ := json.Marshal(msg)
	c.send(string(data))
	r := c.next()
	if string(r.ID) != strconv.Itoa(c.nextID) {
		c.t.Fatalf("%s: reply id %s, want %d", method, r.ID, c.nextID)
	}
	return r
}

func (c *client) initialize() map[string]any {
	c.t.Helper()
	r := c.request("initialize", map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "e2e", "version": "1"},
	})
	if r.Error != nil {
		c.t.Fatalf("initialize: %+v", r.Error)
	}
	c.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	var out map[string]any
	if err := json.Unmarshal(r.Result, &out); err != nil {
		c.t.Fatal(err)
	}
	return out
}

func (c *client) toolNames() []string {
	c.t.Helper()
	names, _ := c.toolsByHint()
	return names
}

func (c *client) toolsByHint() (names, writers []string) {
	c.t.Helper()
	r := c.request("tools/list", map[string]any{})
	var res struct {
		Tools []struct {
			Name        string `json:"name"`
			Annotations struct {
				ReadOnlyHint bool `json:"readOnlyHint"`
			} `json:"annotations"`
		} `json:"tools"`
		NextCursor string `json:"nextCursor"`
	}
	if err := json.Unmarshal(r.Result, &res); err != nil || r.Error != nil {
		c.t.Fatalf("tools/list: %s %+v", r.Result, r.Error)
	}
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if !tool.Annotations.ReadOnlyHint {
			writers = append(writers, tool.Name)
		}
	}
	slices.Sort(names)
	return names, writers
}

func (c *client) call(name string, args map[string]any) toolResult {
	c.t.Helper()
	r := c.request("tools/call", map[string]any{"name": name, "arguments": args})
	if r.Error != nil {
		c.t.Fatalf("tools/call %s: %+v", name, r.Error)
	}
	var res toolResult
	if err := json.Unmarshal(r.Result, &res); err != nil {
		c.t.Fatal(err)
	}
	return res
}

func (c *client) waitExit() error {
	c.t.Helper()
	for range c.lines {
	}
	select {
	case err := <-c.exited:
		c.exited <- err
		return err
	case <-time.After(20 * time.Second):
		c.t.Fatal("mdo mcp did not exit")
	}
	return nil
}

func refused(t *testing.T, cmd *exec.Cmd) (stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	cmd.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n")
	err := cmd.Run()
	if err == nil {
		t.Fatalf("mdo mcp was not refused; stderr:\n%s", errOut.String())
	}
	if out.Len() != 0 {
		t.Fatalf("a refusal wrote to stdout: %q", out.String())
	}
	return errOut.String()
}

func TestInitializeHandshake(t *testing.T) {
	vault := notesVault(t, map[string]string{"plan.md": "# Plan\n"})
	c := launch(t, vault)
	res := c.initialize()
	if res["protocolVersion"] != "2025-06-18" {
		t.Fatalf("protocolVersion %v", res["protocolVersion"])
	}
	info, _ := res["serverInfo"].(map[string]any)
	if info["name"] != "mdo" || info["version"] == "" {
		t.Fatalf("serverInfo %v", info)
	}
	caps, _ := res["capabilities"].(map[string]any)
	tools, _ := caps["tools"].(map[string]any)
	if tools == nil || tools["listChanged"] != false {
		t.Fatalf("capabilities %v", caps)
	}
	text, _ := res["instructions"].(string)
	if !strings.Contains(text, filepath.ToSlash(vault)) || !strings.Contains(text, "read-only") {
		t.Fatalf("instructions %q", text)
	}
	if r := c.request("ping", nil); r.Error != nil || string(r.Result) != "{}" {
		t.Fatalf("ping %s %+v", r.Result, r.Error)
	}

	old := launch(t, vault)
	r := old.request("initialize", map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "e2e", "version": "1"}})
	if !strings.Contains(string(r.Result), `"protocolVersion":"2024-11-05"`) {
		t.Fatalf("older client version not echoed: %s", r.Result)
	}
}

func TestToolListFollowsWriteFlag(t *testing.T) {
	vault := notesVault(t, map[string]string{"plan.md": "# Plan\n"})
	readOnly := launch(t, vault)
	readOnly.initialize()
	reads, writers := readOnly.toolsByHint()
	if len(reads) == 0 || len(writers) != 0 {
		t.Fatalf("without --write: tools %v, not read-only %v", reads, writers)
	}

	writer := launch(t, "--write", vault)
	text, _ := writer.initialize()["instructions"].(string)
	if !strings.Contains(text, "Writes are on") {
		t.Fatalf("instructions with --write: %q", text)
	}
	both := writer.toolNames()

	if len(both) <= len(reads) {
		t.Fatalf("--write added no tools: read-only %v, with --write %v", reads, both)
	}
	for _, name := range reads {
		if !slices.Contains(both, name) {
			t.Fatalf("--write dropped read tool %s", name)
		}
	}
	var added []string
	for _, name := range both {
		if !slices.Contains(reads, name) {
			added = append(added, name)
		}
	}
	readOnly.send(`{"jsonrpc":"2.0","id":"w","method":"tools/call","params":{"name":"` + added[0] + `","arguments":{}}}`)
	if r := readOnly.next(); r.Error == nil || r.Error.Code != -32602 {
		t.Fatalf("calling write tool %s without --write: %s %+v", added[0], r.Result, r.Error)
	}
}

func TestHomeFolderRefused(t *testing.T) {
	home, env := sandbox(t)
	os.WriteFile(filepath.Join(home, "todo.md"), []byte("# Todo\n"), 0o644)
	for _, args := range [][]string{{home}, {}, {"--write", home}, {filepath.Dir(home)}} {
		msg := refused(t, command(t, env, home, args...))
		if !strings.Contains(msg, "home folder") {
			t.Fatalf("args %v: %q", args, msg)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config")); err == nil {
		t.Fatal("mcp mode wrote a config folder")
	}
}

func TestCodeProjectNeedsAllowCode(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"manifest": {"go.mod": "module example.com/thing\n", "README.md": "# Thing\n"},
		"rust":     {"Cargo.toml": "[package]\nname = \"thing\"\n", "notes.md": "# n\n"},
		"sources":  {"a.py": "x = 1\n", "b.py": "y = 2\n", "c.py": "z = 3\n", "d.ts": "export {}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			home, env := sandbox(t)
			vault := notesVault(t, files)
			if msg := refused(t, command(t, env, home, vault)); !strings.Contains(msg, "--allow-code") {
				t.Fatalf("refusal does not say how to override: %q", msg)
			}
			c := launchIn(t, home, env, "--allow-code", vault)
			c.initialize()
			c.toolNames()
		})
	}
	home, env := sandbox(t)
	vault := notesVault(t, map[string]string{"a.md": "# A\n", "b.md": "# B\n", "c.md": "# C\n", "tool.py": "pass\n"})
	c := launchIn(t, home, env, vault)
	c.initialize()
}

func TestNoFolderUsesStartingFolder(t *testing.T) {
	home, env := sandbox(t)
	vault := notesVault(t, map[string]string{"plan.md": "# Plan\n"})
	cmd := command(t, env, vault)
	cmd.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(string(out), filepath.ToSlash(vault)) {
		t.Fatalf("did not serve the starting folder: %s", out)
	}
	if _, err := os.Stat(filepath.Join(home, ".config")); err == nil {
		t.Fatal("mcp mode wrote a config folder")
	}
}

func TestExitsOnEOF(t *testing.T) {
	vault := notesVault(t, map[string]string{"plan.md": "# Plan\n"})
	c := launch(t, vault)
	c.initialize()
	c.stdin.Close()
	if err := c.waitExit(); err != nil {
		t.Fatalf("exit after EOF: %v", err)
	}
}

func TestGarbageLineKeepsServing(t *testing.T) {
	vault := notesVault(t, map[string]string{"plan.md": "# Plan\n"})
	c := launch(t, vault)
	c.initialize()
	c.send("this is not json at all")
	r := c.next()
	if r.Error == nil || r.Error.Code != -32700 || string(r.ID) != "null" {
		t.Fatalf("garbage: %s %+v", r.ID, r.Error)
	}
	c.send(`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`)
	if r := c.next(); r.Error == nil || r.Error.Code != -32600 {
		t.Fatalf("batch: %+v", r.Error)
	}
	if r := c.request("no/such/method", nil); r.Error == nil || r.Error.Code != -32601 {
		t.Fatalf("unknown method: %+v", r.Error)
	}
	if r := c.request("tools/call", map[string]any{"name": "no-such-tool", "arguments": map[string]any{}}); r.Error == nil || r.Error.Code != -32602 {
		t.Fatalf("unknown tool: %+v", r.Error)
	}
	if r := c.request("ping", nil); r.Error != nil {
		t.Fatalf("server stopped serving: %+v", r.Error)
	}
}

func TestHelpGoesToStderr(t *testing.T) {
	home, env := sandbox(t)
	cmd := command(t, env, home, "--help")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 || !strings.Contains(errOut.String(), "claude mcp add mdo -- mdo mcp /path/to/notes") {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}

func structured(t *testing.T, res toolResult, into any) {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool failed: %s", res.text())
	}
	data := res.StructuredContent
	if len(data) == 0 {
		data = json.RawMessage(res.text())
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("result is not the expected JSON: %v\n%s", err, data)
	}
}

func TestSearchThenRead(t *testing.T) {
	vault := notesVault(t, map[string]string{
		"projects/garden.md": "# Garden\n\nPlant the tomatoes after the frost.\n",
		"inbox.md":           "# Inbox\n\nCall the plumber.\n",
	})
	c := launch(t, vault)
	c.initialize()
	var found struct {
		Results []struct {
			Path string `json:"path"`
		} `json:"results"`
	}
	structured(t, c.call("search_notes", map[string]any{"query": "tomatoes"}), &found)
	if len(found.Results) != 1 || found.Results[0].Path != "projects/garden.md" {
		t.Fatalf("search results %+v", found.Results)
	}
	var note struct {
		Path        string `json:"path"`
		Text        string `json:"text"`
		ContentHash string `json:"content_hash"`
	}
	structured(t, c.call("read_note", map[string]any{"path": found.Results[0].Path}), &note)
	if !strings.Contains(note.Text, "Plant the tomatoes after the frost.") || note.ContentHash == "" {
		t.Fatalf("read_note %+v", note)
	}
	if res := c.call("read_note", map[string]any{"path": "../outside.md"}); !res.IsError {
		t.Fatalf("a path outside the folder was read: %s", res.text())
	}
	if res := c.call("read_note", map[string]any{}); !res.IsError {
		t.Fatalf("a missing path was not an error: %s", res.text())
	}
}

func TestAppendThenRestoreFromHistory(t *testing.T) {
	original := "# Log\r\n\r\nFirst entry.\r\n"
	vault := notesVault(t, map[string]string{"log.md": original})
	c := launch(t, "--write", vault)
	c.initialize()
	var before struct {
		ContentHash string `json:"content_hash"`
	}
	structured(t, c.call("read_note", map[string]any{"path": "log.md"}), &before)
	if res := c.call("append_to_note", map[string]any{"path": "log.md", "text": "Second entry.", "expected_hash": before.ContentHash}); res.IsError {
		t.Fatalf("append: %s", res.text())
	}
	appended, _ := os.ReadFile(filepath.Join(vault, "log.md"))
	if !strings.Contains(string(appended), "First entry.\r\n") || !strings.Contains(string(appended), "Second entry.\r\n") || strings.Contains(strings.ReplaceAll(string(appended), "\r\n", ""), "\n") {
		t.Fatalf("append changed line endings or lost text: %q", appended)
	}
	if res := c.call("append_to_note", map[string]any{"path": "log.md", "text": "Stale.", "expected_hash": before.ContentHash}); !res.IsError {
		t.Fatalf("a stale expected_hash was accepted: %s", res.text())
	}

	var history struct {
		Versions []struct {
			ID string `json:"id"`
		} `json:"versions"`
	}
	structured(t, c.call("note_history", map[string]any{"path": "log.md"}), &history)
	var restoreID string
	for _, v := range history.Versions {
		var version struct {
			Version struct {
				Text string `json:"text"`
			} `json:"version"`
		}
		structured(t, c.call("note_history", map[string]any{"path": "log.md", "version_id": v.ID}), &version)
		if version.Version.Text == original || strings.ReplaceAll(version.Version.Text, "\r\n", "\n") == strings.ReplaceAll(original, "\r\n", "\n") {
			restoreID = v.ID
		}
	}
	if restoreID == "" {
		t.Fatalf("Local History has no copy of the text before the append: %+v", history.Versions)
	}

	var now struct {
		ContentHash string `json:"content_hash"`
	}
	structured(t, c.call("read_note", map[string]any{"path": "log.md"}), &now)
	if res := c.call("restore_version", map[string]any{"path": "log.md", "version_id": restoreID, "expected_hash": now.ContentHash}); res.IsError {
		t.Fatalf("restore: %s", res.text())
	}
	restored, _ := os.ReadFile(filepath.Join(vault, "log.md"))
	if string(restored) != original {
		t.Fatalf("restore gave %q, want %q", restored, original)
	}
	structured(t, c.call("note_history", map[string]any{"path": "log.md"}), &history)
	if len(history.Versions) < 2 {
		t.Fatalf("the appended text was not kept before the restore: %+v", history.Versions)
	}
}

func TestSettingsFromConfigAreReadOnly(t *testing.T) {
	home, env := sandbox(t)
	vault := notesVault(t, map[string]string{"plan.md": "# Plan\n"})
	configFile := filepath.Join(home, ".config", "mdoffice", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configFile), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "[vault]\nroot = " + strconv.Quote(filepath.ToSlash(vault)) + "\n"
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	c := launchIn(t, home, env, "--write")
	text, _ := c.initialize()["instructions"].(string)
	if !strings.Contains(text, filepath.ToSlash(vault)) {
		t.Fatalf("vault.root from config not served: %q", text)
	}
	var note struct {
		ContentHash string `json:"content_hash"`
	}
	structured(t, c.call("read_note", map[string]any{"path": "plan.md"}), &note)
	if res := c.call("append_to_note", map[string]any{"path": "plan.md", "text": "Next step.", "expected_hash": note.ContentHash}); res.IsError {
		t.Fatalf("append: %s", res.text())
	}
	c.stdin.Close()
	if err := c.waitExit(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(configFile); string(got) != config {
		t.Fatalf("config.toml changed to %q", got)
	}
	filepath.WalkDir(home, func(path string, d os.DirEntry, err error) error {
		if err == nil && (d.Name() == "session.toml" || d.Name() == "mdo.log") {
			t.Errorf("mcp mode wrote %s", path)
		}
		return nil
	})
	if _, err := os.Stat(filepath.Join(vault, ".mdo")); err == nil {
		t.Error("mcp mode wrote folder settings into the vault")
	}
}
