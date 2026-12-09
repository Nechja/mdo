# MDO (`mdo`) — architecture contract

A terminal "office suite" for Markdown. Pure Go, Bubble Tea v2
(`charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, `charm.land/bubbles/v2`).
Modeless editing with nano / VS Code conventions (never vi), full mouse and
keyboard, themes, Obsidian-style linking, spellcheck, local-AI grammar.

Module path: `mdoffice`. Binary: `cmd/mdo`.

## Hexagonal layout

Dependencies point inward only. `core` imports nothing from this module
except other `core` packages and never imports Bubble Tea, lipgloss, `os`,
or `net`. Anything touching the outside world goes through a port.

```
cmd/mdo/                 composition root: wires adapters + plugins, runs UI
internal/core/           pure domain, no I/O, no TUI libs
  buffer/                text buffer: cursor, selection, undo/redo, edits, find
  markdown/              line highlighter (tokens), outline, links, tables, slides
  vault/                 note index: wikilinks, backlinks, tags, search
  fuzzy/                 fuzzy matcher + ranking (used by every picker)
  spell/                 spellchecker: dictionary, check, suggest
  theme/                 theme model + built-in (pride) themes, contrast math
internal/ports/          interfaces the core/app need from the outside
                         (FS, Clipboard, GrammarChecker, ConfigStore, Clock)
internal/adapters/       implementations of ports
  osfs/ memfs/           filesystem
  clipboard/             system clipboard + OSC52
  llm/                   OpenAI-compatible HTTP grammar checker (Ollama, LM Studio, llama.cpp, remote)
  config/                TOML config on disk
internal/plugin/         the plugin API (host interface + extension points + registry)
internal/plugins/<name>/ every feature beyond the bare editor is a plugin
internal/ui/             Bubble Tea shell: editor widget, tabs, menus, overlays, status bar
e2e/rig/                 PTY + terminal emulator test rig (drives the real binary)
e2e/                     end-to-end tests
```

## Rules for everyone

- Do NOT run `go mod tidy` and do not edit `go.mod`/`go.sum` unless you are the
  integration owner. All dependencies are already in `go.mod`. If you truly need
  a new one, say so in your final report instead of adding it.
- Only touch files in the directories you were assigned.
- Build and test only your own packages (`go build ./internal/core/buffer/...`),
  other packages may be mid-flight.
- Text is UTF-8; columns are measured in grapheme clusters for cursor movement
  and in terminal cells for rendering (`github.com/rivo/uniseg`,
  `github.com/charmbracelet/x/ansi`). CJK, emoji and combining marks must work.
- Tests: only test things that can actually be wrong. Business-logic unit
  tests (undo stacks, tokenizer edge cases, link resolution, ranking,
  suggestion quality) and real end-to-end tests through the PTY rig. No
  tautological tests, no tests of getters, no tests that restate the
  implementation, no mocks that just echo.
- No vi-style anything. No modal editing.

## No comments, no docs (owner's instruction, overrides anything above)

Go source carries NO comments and there are no API docs, `doc.go` files or
per-package READMEs. Only compiler directives (`//go:embed`, `//go:build`)
survive. The code is the documentation: precise names, small functions,
obvious types. Learn a package's API with `go doc -all ./path` (signatures).
`go run ./tools/stripcomments <dirs>` enforces this.

## The suite (owner-chosen names)

- **Write** — the markdown editor (the shell's default document view).
- **Mathlines** — spreadsheets: a markdown table with formulas, grid view
  (`internal/core/sheet` engine, `internal/plugins/mathlines`).
- **Deck** — presentations: `---`-separated markdown slides
  (`internal/plugins/deck`).

- **Pixels** — paint: pixel art stored as a fenced ```pixels block (palette +
  character grid), drawn with half-block cells (`internal/core/pixels` engine,
  `internal/plugins/pixels`).

All four operate on the same plain `.md` files.

Icons: every glyph in the UI comes from one icon set chosen by settings
(`nerd` | `unicode` | `ascii`); Nerd Font glyphs are never hard-coded in views.
