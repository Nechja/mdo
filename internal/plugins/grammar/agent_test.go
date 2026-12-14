package grammar

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui/widget"
)

func TestAgentSnippetClaudeCode(t *testing.T) {
	s := agentServer{exe: "/usr/local/bin/mdo", folder: "/home/ana/notes", goos: "linux"}
	want := "claude mcp add --scope user mdo -- /usr/local/bin/mdo mcp /home/ana/notes"
	if got := s.snippet(clientClaudeCode); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestAgentSnippetClaudeDesktop(t *testing.T) {
	s := agentServer{exe: "/opt/mdo/mdo", folder: "/Users/bo/Journal", goos: "darwin"}
	want := "{\n" +
		"  \"mcpServers\": {\n" +
		"    \"mdo\": {\n" +
		"      \"command\": \"/opt/mdo/mdo\",\n" +
		"      \"args\": [\"mcp\", \"/Users/bo/Journal\"]\n" +
		"    }\n" +
		"  }\n" +
		"}"
	if got := s.snippet(clientClaudeDesktop); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if note := s.note(clientClaudeDesktop); !strings.Contains(note, "~/Library/Application Support/Claude/claude_desktop_config.json") {
		t.Fatalf("macOS note: %q", note)
	}
	for goos, path := range map[string]string{"windows": `%APPDATA%\Claude\claude_desktop_config.json`, "linux": "~/.config/Claude/claude_desktop_config.json"} {
		if note := (agentServer{goos: goos}).note(clientClaudeDesktop); !strings.Contains(note, path) {
			t.Errorf("%s note %q lacks %s", goos, note, path)
		}
	}
}

func TestAgentSnippetAntigravity(t *testing.T) {
	s := agentServer{exe: "/home/kim/bin/mdo", folder: "/srv/wiki", write: true, goos: "linux"}
	want := "{\n" +
		"  \"mcpServers\": {\n" +
		"    \"mdo\": {\n" +
		"      \"command\": \"/home/kim/bin/mdo\",\n" +
		"      \"args\": [\"mcp\", \"--write\", \"/srv/wiki\"]\n" +
		"    }\n" +
		"  }\n" +
		"}"
	if got := s.snippet(clientAntigravity); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if note := s.note(clientAntigravity); !strings.Contains(note, "~/.gemini/config/mcp_config.json") {
		t.Fatalf("note: %q", note)
	}
	if note := (agentServer{goos: "windows"}).note(clientAntigravity); strings.Contains(note, "~") || strings.Contains(note, "%") {
		t.Fatalf("windows note must not guess a path: %q", note)
	}
}

func TestAgentSnippetOther(t *testing.T) {
	s := agentServer{exe: "/usr/bin/mdo", folder: "/data/zettel", goos: "freebsd"}
	want := "{\n" +
		"  \"mcpServers\": {\n" +
		"    \"mdo\": {\n" +
		"      \"command\": \"/usr/bin/mdo\",\n" +
		"      \"args\": [\"mcp\", \"/data/zettel\"]\n" +
		"    }\n" +
		"  }\n" +
		"}"
	if got := s.snippet(clientOther); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestAgentSnippetQuotesSpacesAndQuotes(t *testing.T) {
	s := agentServer{exe: "/Applications/My Tools/mdo", folder: "/Users/o'neil/Field \"Notes\" & más", goos: "darwin"}
	want := `claude mcp add --scope user mdo -- '/Applications/My Tools/mdo' mcp '/Users/o'\''neil/Field "Notes" & más'`
	if got := s.snippet(clientClaudeCode); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	text := s.snippet(clientOther)
	if !strings.Contains(text, `"/Users/o'neil/Field \"Notes\" & más"`) {
		t.Fatalf("JSON escaping:\n%s", text)
	}
	win := agentServer{exe: `C:\Program Files\mdo\mdo.exe`, folder: `D:/Team Notes`, goos: "windows"}
	want = `claude mcp add --scope user mdo -- "C:\Program Files\mdo\mdo.exe" mcp "D:\Team Notes"`
	if got := win.snippet(clientClaudeCode); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestAgentSnippetWindowsPathsInJSON(t *testing.T) {
	s := agentServer{exe: `C:\Users\Lee Wong\bin\mdo.exe`, folder: "C:/Users/Lee Wong/Notes", goos: "windows"}
	text := s.snippet(clientClaudeDesktop)
	for _, want := range []string{`"command": "C:\\Users\\Lee Wong\\bin\\mdo.exe"`, `"C:\\Users\\Lee Wong\\Notes"`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s in\n%s", want, text)
		}
	}
	var parsed agentConfig
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatal(err)
	}
	if got := parsed.MCPServers["mdo"]; got.Command != `C:\Users\Lee Wong\bin\mdo.exe` || got.Args[len(got.Args)-1] != `C:\Users\Lee Wong\Notes` {
		t.Fatalf("parsed %+v", got)
	}
}

type agentConfig struct {
	MCPServers map[string]struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	} `json:"mcpServers"`
}

func TestAgentSnippetJSONParses(t *testing.T) {
	folders := []string{"/n", "/a b/c\"d", "/x/<tag>&y", "/ü/日本/\\back", "/tab\there"}
	for _, folder := range folders {
		for _, write := range []bool{false, true} {
			for _, c := range []agentClient{clientClaudeDesktop, clientAntigravity, clientOther} {
				s := agentServer{exe: "/bin/m do", folder: folder, write: write, code: true, goos: "linux"}
				var parsed agentConfig
				if err := json.Unmarshal([]byte(s.snippet(c)), &parsed); err != nil {
					t.Fatalf("%s: %v\n%s", folder, err, s.snippet(c))
				}
				got := parsed.MCPServers["mdo"]
				if got.Command != "/bin/m do" || got.Args[0] != "mcp" || got.Args[len(got.Args)-1] != folder {
					t.Fatalf("%s: parsed %+v", folder, got)
				}
			}
		}
	}
}

func TestAgentSnippetWriteToggle(t *testing.T) {
	s := agentServer{exe: "/bin/mdo", folder: "/notes", goos: "linux"}
	for _, c := range []agentClient{clientClaudeCode, clientClaudeDesktop, clientAntigravity, clientOther} {
		if strings.Contains(s.snippet(c), "--write") {
			t.Errorf("%s: read-only by default", agentClientNames[c])
		}
		on := s
		on.write = true
		if !strings.Contains(on.snippet(c), "--write") {
			t.Errorf("%s: --write missing", agentClientNames[c])
		}
	}
	on := s
	on.write = true
	if got := on.snippet(clientClaudeCode); got != "claude mcp add --scope user mdo -- /bin/mdo mcp --write /notes" {
		t.Fatalf("got %s", got)
	}
}

func TestAgentSnippetCodeProjectAllowsCode(t *testing.T) {
	s := agentServer{exe: "/bin/mdo", folder: "/src/app", write: true, code: true, goos: "linux"}
	if got := s.snippet(clientClaudeCode); got != "claude mcp add --scope user mdo -- /bin/mdo mcp --write --allow-code /src/app" {
		t.Fatalf("got %s", got)
	}
	if !strings.Contains(s.snippet(clientOther), `["mcp", "--write", "--allow-code", "/src/app"]`) {
		t.Fatalf("JSON lacks --allow-code:\n%s", s.snippet(clientOther))
	}
}

type agentFS struct{ ports.FS }

func (agentFS) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }

func (agentFS) ReadDir(dir string) ([]fs.FileInfo, error) {
	entries, err := os.ReadDir(dir)
	var out []fs.FileInfo
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			out = append(out, info)
		}
	}
	return out, err
}

type agentHost struct {
	plugin.Host
	home, root string
	code       bool
}

func (h agentHost) VaultRoot() string  { return h.root }
func (h agentHost) CodeProject() bool  { return h.code }
func (h agentHost) FS() ports.FS       { return agentFS{} }
func (h agentHost) Executable() string { return "/opt/mdo/bin/mdo" }
func (h agentHost) Getenv(key string) string {
	if key == "HOME" {
		return h.home
	}
	return ""
}

func agentDialogFor(t *testing.T, h agentHost, folder string) *agentDialog {
	t.Helper()
	d := &agentDialog{p: &Plugin{h: h}, folder: widget.NewInput(), goos: "linux"}
	d.folder.SetValue(folder)
	return d
}

func TestAgentDialogCodeFolderAddsAllowCode(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	notes := filepath.Join(base, "Notizen")
	tool := filepath.Join(base, "werkzeug")
	for _, dir := range []string{home, notes, tool} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(tool, "Cargo.toml"), []byte("[package]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notes, "Einkauf.md"), []byte("- Brot\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := agentHost{home: home, root: notes}

	s, problem := agentDialogFor(t, h, notes).server()
	if problem != "" || s.code {
		t.Fatalf("notes folder: code=%v problem=%q", s.code, problem)
	}
	s, problem = agentDialogFor(t, h, tool).server()
	snippet := s.snippet(clientClaudeCode)
	if problem != "" || !s.code || !strings.Contains(snippet, "--allow-code ") || !strings.Contains(snippet, tool) {
		t.Fatalf("code folder: problem=%q snippet=%s", problem, snippet)
	}
	h.code = true
	s, _ = agentDialogFor(t, h, notes).server()
	if !s.code {
		t.Fatalf("the open folder follows the host's code-project answer")
	}
	if _, problem := agentDialogFor(t, h, home).server(); problem == "" {
		t.Fatalf("the home folder must be refused")
	}
	if _, problem := agentDialogFor(t, h, filepath.Join(base, "missing")).server(); problem == "" {
		t.Fatalf("a missing folder must be refused")
	}
	if _, problem := agentDialogFor(t, h, "relative/notes").server(); problem == "" {
		t.Fatalf("a relative folder must be refused")
	}
}
