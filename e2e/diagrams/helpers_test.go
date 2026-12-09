package diagrams

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	binary      = "./cmd/mdo"
	quiet       = 60 * time.Millisecond
	editKey     = "alt+shift+m"
	lightConfig = "theme = \"rainbow-light\"\n[ui]\n"
	asciiConfig = "[ui]\nicons = \"ascii\"\n"
)

const pipeline = "```mermaid\n" +
	"flowchart TD\n" +
	"    push([Push to main]) --> lint[Lint]\n" +
	"    subgraph ci [Build and test]\n" +
	"        lint --> test[Unit tests]\n" +
	"        test --> image[Build image]\n" +
	"    end\n" +
	"    image --> staging[(Deploy to staging)]\n" +
	"    staging --> smoke{Smoke tests pass?}\n" +
	"    smoke -->|yes| prod([Deploy to production])\n" +
	"    smoke -->|no| fix[Fix and retry]\n" +
	"    fix -.-> lint\n" +
	"    classDef danger fill:#fdd,stroke:#c00\n" +
	"    class fix danger\n" +
	"```\n"

const login = "```mermaid\n" +
	"sequenceDiagram\n" +
	"    actor U as User\n" +
	"    participant B as Browser\n" +
	"    participant A as API\n" +
	"    participant D as Database\n" +
	"    U->>B: Enter email and password\n" +
	"    B->>+A: POST /login\n" +
	"    A->>D: Find user\n" +
	"    D-->>A: User record\n" +
	"    alt password matches\n" +
	"        A-->>B: 200 with session cookie\n" +
	"        B-->>U: Show the dashboard\n" +
	"    else wrong password\n" +
	"        A-->>-B: 401 Unauthorized\n" +
	"        B-->>U: Show an error\n" +
	"    end\n" +
	"```\n"

const shop = "```mermaid\n" +
	"erDiagram\n" +
	"    CUSTOMER ||--o{ ORDER : places\n" +
	"    ORDER ||--|{ LINE_ITEM : contains\n" +
	"    PRODUCT ||--o{ LINE_ITEM : \"ordered in\"\n" +
	"    CUSTOMER {\n" +
	"        int id PK\n" +
	"        string name\n" +
	"        string email\n" +
	"    }\n" +
	"    ORDER {\n" +
	"        int id PK\n" +
	"        int customer_id FK\n" +
	"        date placed\n" +
	"    }\n" +
	"    LINE_ITEM {\n" +
	"        int order_id FK\n" +
	"        int product_id FK\n" +
	"        int quantity\n" +
	"    }\n" +
	"    PRODUCT {\n" +
	"        int id PK\n" +
	"        string title\n" +
	"        float price\n" +
	"    }\n" +
	"```\n"

const machine = "```mermaid\n" +
	"stateDiagram-v2\n" +
	"    [*] --> Idle\n" +
	"    Idle --> Loading: fetch\n" +
	"    Loading --> Success: 200\n" +
	"    Loading --> Error: failure\n" +
	"    Error --> Loading: retry\n" +
	"    Success --> Idle: reset\n" +
	"    Success --> [*]\n" +
	"```\n"

func note(blocks ...string) string {
	return "# Notes\n\nBefore the diagram.\n\n" + strings.Join(blocks, "\nBetween.\n\n") + "\nAfter the diagram.\n"
}

func vaultWith(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		harness.WriteFile(t, filepath.Join(dir, name), content)
	}
	return dir
}

func open(t testing.TB, content string, l harness.Launch) *rig.Term {
	t.Helper()
	l.Dir = vaultWith(t, map[string]string{"Notes.md": content})
	l.Args = append([]string{"Notes.md"}, l.Args...)
	l.Cmd = binary
	tm := harness.Start(t, l)
	tm.WaitFor("Before the diagram.")
	return tm
}

func openEditor(t testing.TB, content string, l harness.Launch) *rig.Term {
	t.Helper()
	tm := open(t, content, l)
	tm.Press(editKey)
	tm.WaitFor("Arrows select")
	return tm
}

func notesPath(tm *rig.Term) string { return filepath.Join(tm.Dir(), "Notes.md") }

func save(t testing.TB, tm *rig.Term) string {
	t.Helper()
	tm.WaitFor("Notes.md ●")
	tm.Press("ctrl+s")
	tm.WaitFor("Notes.md ×")
	return harness.ReadFile(t, notesPath(tm))
}

func find(t testing.TB, s *rig.Screen, text string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func rigColor(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func builtinTheme(id string) *theme.Theme { return theme.NewRegistry().GetOrDefault(id) }

func runFromPalette(tm *rig.Term, title string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(title)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}
