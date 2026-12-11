package grammar

import (
	"bytes"
	"encoding/json"
	"strings"
)

type agentClient int

const (
	clientClaudeCode agentClient = iota
	clientClaudeDesktop
	clientAntigravity
	clientOther
	clientCount
)

var agentClientNames = [clientCount]string{"Claude Code", "Claude Desktop", "Antigravity", "Other"}

type agentServer struct {
	exe    string
	folder string
	write  bool
	code   bool
	goos   string
}

func (s agentServer) windows() bool { return s.goos == "windows" }

func (s agentServer) native(path string) string {
	if s.windows() {
		return strings.ReplaceAll(path, "/", `\`)
	}
	return path
}

func (s agentServer) args() []string {
	args := []string{"mcp"}
	if s.write {
		args = append(args, "--write")
	}
	if s.code {
		args = append(args, "--allow-code")
	}
	return append(args, s.native(s.folder))
}

func (s agentServer) snippet(c agentClient) string {
	if c == clientClaudeCode {
		words := []string{"claude", "mcp", "add", "--scope", "user", "mdo", "--", s.quote(s.native(s.exe))}
		for _, arg := range s.args() {
			words = append(words, s.quote(arg))
		}
		return strings.Join(words, " ")
	}
	args := s.args()
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = jsonString(arg)
	}
	return "{\n" +
		"  \"mcpServers\": {\n" +
		"    \"mdo\": {\n" +
		"      \"command\": " + jsonString(s.native(s.exe)) + ",\n" +
		"      \"args\": [" + strings.Join(quoted, ", ") + "]\n" +
		"    }\n" +
		"  }\n" +
		"}"
}

func (s agentServer) note(c agentClient) string {
	switch c {
	case clientClaudeCode:
		return "Run this in a terminal."
	case clientClaudeDesktop:
		return "Add to " + claudeDesktopConfig(s.goos) + ", then restart Claude."
	case clientAntigravity:
		if s.windows() {
			return "Add in Manage MCP Servers ▸ View raw config."
		}
		return "Add to ~/.gemini/config/mcp_config.json (Manage MCP Servers ▸ View raw config)."
	}
	return "Add to your agent's MCP settings."
}

func claudeDesktopConfig(goos string) string {
	switch goos {
	case "darwin":
		return "~/Library/Application Support/Claude/claude_desktop_config.json"
	case "windows":
		return `%APPDATA%\Claude\claude_desktop_config.json`
	}
	return "~/.config/Claude/claude_desktop_config.json"
}

func (s agentServer) quote(word string) string {
	if word != "" && strings.IndexFunc(word, func(r rune) bool { return !safeShellRune(r, s.windows()) }) < 0 {
		return word
	}
	if s.windows() {
		return `"` + strings.ReplaceAll(word, `"`, `\"`) + `"`
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

func safeShellRune(r rune, windows bool) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	case r == '\\':
		return windows
	}
	return strings.ContainsRune("-_./:+=,@", r)
}

func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}
