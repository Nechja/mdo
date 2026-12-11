package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func agentPaths(t *testing.T, dir string) (exe, folder string) {
	t.Helper()
	exe, err := filepath.EvalSymlinks(rig.Build(t, "./cmd/mdo"))
	if err != nil {
		t.Fatal(err)
	}
	folder, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return exe, folder
}

func agentJSON(exe string, args ...string) string {
	return "{\n" +
		"  \"mcpServers\": {\n" +
		"    \"mdo\": {\n" +
		"      \"command\": \"" + exe + "\",\n" +
		"      \"args\": [\"" + strings.Join(args, "\", \"") + "\"]\n" +
		"    }\n" +
		"  }\n" +
		"}"
}

func agentDialogFits(t *testing.T, s *rig.Screen) {
	t.Helper()
	_, top, ok := s.Find("Connect an AI Agent")
	if !ok {
		t.Fatalf("no dialog title:\n%s", s.Text())
	}
	_, buttons, ok := s.Find("Copy")
	if !ok || buttons <= top || buttons >= 23 {
		t.Fatalf("the Copy button must sit inside the 80×24 screen:\n%s", s.Text())
	}
	for _, want := range []string{"Folder", "Let the agent edit notes", "Client", "Close"} {
		if !s.Contains(want) {
			t.Fatalf("missing %q at 80×24:\n%s", want, s.Text())
		}
	}
	for y := top; y <= buttons+1; y++ {
		line := s.Line(y)
		if strings.Contains(line, "┌") != strings.Contains(line, "┐") || strings.Contains(line, "└") != strings.Contains(line, "┘") {
			t.Fatalf("dialog border is cut at 80 columns, row %d: %q\n%s", y, line, s.Text())
		}
	}
}

func TestUJAgentDialogFromToolsCopiesEachClientSnippet(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Inbox.md": "# Inbox\n\n- call the plumber\n"})
	exe, folder := agentPaths(t, dir)
	tm := start(t, launch{dir: dir, args: []string{"Inbox.md"}, cols: 80, rows: 24, env: []string{"NO_COLOR=1"}, config: autosaveOff})
	tm.WaitFor("call the plumber")

	tm.Press("alt+t")
	tm.ClickText("Connect an AI Agent…")
	s := tm.WaitFor("Let the agent edit notes")
	agentDialogFits(t, s)
	tm.WaitFor("claude mcp add --scope user mdo")

	tm.Press("tab", "tab", "tab", "enter")
	tm.ExpectClipboard("claude mcp add --scope user mdo -- " + exe + " mcp " + folder)
	tm.WaitFor("Copied")

	tm.Press("shift+tab", "shift+tab", "space", "down", "right")
	s = tm.WaitFor("claude_desktop_config.json")
	agentDialogFits(t, s)
	tm.ClickText("Copy")
	tm.ExpectClipboard(agentJSON(exe, "mcp", "--write", folder))

	tm.Press("right")
	s = tm.WaitFor("mcp_config.json")
	agentDialogFits(t, s)
	tm.ClickText("Let the agent edit notes")
	tm.ClickText("Copy")
	tm.ExpectClipboard(agentJSON(exe, "mcp", folder))

	tm.Press("down", "right")
	tm.WaitFor("agent's MCP settings")
	tm.Press("right")
	tm.WaitFor("Run this in a terminal")
	tm.ClickText("Claude Code ›")
	s = tm.WaitFor("Claude Desktop")
	if s.Contains("claude mcp add") {
		t.Fatalf("the open client list must not mix with the snippet:\n%s", s.Text())
	}
	tm.ClickText("Antigravity")
	tm.WaitFor("mcp_config.json")
	tm.Press("enter", "down", "enter")
	tm.WaitFor("‹ Other ›")

	tm.Press("esc")
	tm.WaitGone("Let the agent edit notes")
	expectFile(t, filepath.Join(dir, "Inbox.md"), "# Inbox\n\n- call the plumber\n")
	quit2(t, tm)
}

func TestUJAgentDialogFromPaletteAndAISetup(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"go.mod": "module example.com/tool\n", "main.go": "package main\n", "README.md": "# Tool\n"})
	exe, folder := agentPaths(t, dir)
	config := "[plugins.grammar]\ndetect = [\"Ollama=http://127.0.0.1:1/v1\"]\n"
	tm := start(t, launch{dir: dir, args: []string{"README.md"}, cols: 80, rows: 24, config: config})
	tm.WaitFor("# Tool")

	paletteQuery(tm, "antigravity")
	tm.WaitFor("Connect an AI Agent…")
	tm.Press("enter")
	tm.WaitFor("Code project: --allow-code added.")
	tm.Press("tab", "tab", "tab", "enter")
	tm.ExpectClipboard("claude mcp add --scope user mdo -- " + exe + " mcp --allow-code " + folder)
	tm.Press("esc")
	tm.WaitGone("Let the agent edit notes")

	paletteQuery(tm, "conectar")
	tm.WaitFor("Connect an AI Agent…")
	tm.Press("esc")
	tm.WaitGone("Command Palette")

	paletteQuery(tm, "AI Setup")
	tm.Press("enter")
	tm.WaitFor("F2 AI agent")
	tm.Press("f2")
	agentDialogFits(t, tm.WaitFor("Let the agent edit notes"))
	tm.Press("esc")
	tm.WaitGone("Let the agent edit notes")
	quit2(t, tm)
}
