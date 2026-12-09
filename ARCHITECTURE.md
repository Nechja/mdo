# MDO architecture

Terminal office suite for Markdown. Go module `mdoffice`, binary `cmd/mdo`,
UI on Bubble Tea v2. Modeless editing, mouse and keyboard, no vi modes.

## Layers

Dependencies point inward. `internal/plugin/layering_test.go` fails if a
plugin imports `os/exec` or an adapter (grammar's `llm` import is the one
listed exception).

```
cmd/mdo/launch     flags, config, lock, builds ui.Options, runs the program
cmd/mdo/builtin    composition root: plugin list and ports.Services
internal/core/*    pure domain, no I/O, no TUI
internal/ports     interfaces to the outside world
internal/adapters  port implementations
internal/app       workspace: documents, saving, recovery, rename, listings
internal/plugin    plugin API, Registry, option reader
internal/plugins/* every feature beyond the bare editor
internal/ui        Bubble Tea shell; implements plugin.Host
e2e/rig, harness   PTY + terminal emulator driving the real binary
```

### Core packages

| package | holds |
|---|---|
| buffer | text, cursor, selections, edits, undo (64 MB cap), grapheme columns |
| layout | soft wrap and row mapping; chunked rows for lines over 64 KB |
| markdown | line tokenizer, outline, tables, fences |
| markup, fence, mdlink | inline spans, fenced blocks, link and wikilink parsing |
| vault | note index: links, backlinks, tags, search |
| fuzzy | matcher and ranking for every picker |
| spell | dictionaries, checking, suggestions |
| theme | theme model, built-in themes, contrast |
| settings | settings model and defaults |
| sheet | Mathlines formula engine |
| pixels, imagecell | Pixels engine; picture decoding into cells |
| diagram | Mermaid parse, layout, render |
| code, gitstate | code-file model; git status model |
| printpage | HTML page rewriting before printing (base URL, offline pictures) |
| filename, ignore, safeurl, trust | name checks, ignore rules, URL safety, trusted folder list |

### Ports and adapters

| port | adapter |
|---|---|
| `FS` | `osfs` (confined, atomic writes), `memfs` (tests) |
| `Clipboard` | `clipboard` (system, OSC 52, memory) |
| `ConfigStore` | `config` (TOML, session state, single-instance lock) |
| `GrammarChecker` | `llm` (OpenAI-compatible HTTP) |
| `Opener` | `opener` (`xdg-open`/`open`, `MDO_OPENER`) |
| `Printer` | `printer` (headless Chrome to PDF) |
| `VaultFiles` | `vaultfile` (vault-confined picture reads, write-target checks) |
| `Env` | `os.Getenv` |
| `Clock` | wall clock / test clocks |

`git` and `lsp` adapters are handed to their plugins in `builtin.Plugins`.
`ports.Services` carries Opener, Printer and VaultFiles into `ui.Options`;
a shell built without them refuses those side effects.

## Plugin API

`plugin.Host` = Registrar + Documents + Workbench + Environment + Scheduler.

- Registrar: commands, menus, decorators, interceptors, paste interceptors,
  panels, views, `DeclareOptions`, quit hooks, `AddDeactivateHook`.
- Environment services: `Options()` and `OptionsOf(plugin)` (typed reader:
  `Bool`, `Int`, `String`, `Strings`, `Value`, defaults in the call;
  `OptionsOf` falls back to the declared default), `SetOption`, `FS()`
  (writes update the listing caches), `Opener()`, `Printer()`,
  `VaultFiles()`, `Getenv`, `Shared(key, create)` for per-shell services
  such as the proofing hub, `PluginStatuses`, `EnhancedKeyboard`.
- The Registry runs every plugin callback under `Guard`. A panic disables the
  plugin, drops its registrations and runs its deactivate hooks once.

## Threading

- All model state, documents and plugin callbacks live on the UI goroutine.
- `h.Go(work, done)` / `plugin.Async`: `work` runs on its own goroutine and
  must not touch documents or host state; `done` runs on the UI goroutine.
- `h.Post(fn)` queues `fn` for the UI goroutine. Posts are FIFO through a
  single sender; it is the only way back from another goroutine.
- `h.After` is a one-shot timer. `Debounce` runs once the triggers have
  stopped for `d`, so a steady stream postpones it. `Throttle` runs `d` after
  the first trigger and ignores the rest until then, so a steady stream still
  runs it once per `d`.
- Views are cached: a frame is redrawn only when a non-quiet message, status
  change or overlay change marked the model dirty. `h.Redraw()` marks it.

## Trust and safety

- The vault root confines writes. `CheckDerivedWrite(path)` must pass before a
  plugin writes a file derived from a note (exports, daily notes, pictures):
  the resolved path has to stay inside the vault. Outside the vault,
  `VaultFiles().CheckTarget` refuses symlinks and non-regular targets.
- Saves are atomic (temp file, fsync, rename) and keep mode and owner; stale
  temp files are removed on start. Unsaved work is snapshotted for recovery.
- Symlinks out of the vault are not followed unless
  `[vault] follow_outside_symlinks` is set; `/` and HOME never are.
- Language servers start only in trusted folders (state-dir trust list, or
  the `code` option `trust_all`).
- Exports block remote pictures unless enabled; pictures embed only from
  inside the vault. Links with unknown schemes are refused; files outside the vault ask
  before they open.
- Text from files is sanitized before it reaches the terminal (titles,
  escape sequences).

## Rules

- No comments in Go and no API docs. Only compiler directives survive;
  `go run ./tools/stripcomments` enforces it.
- Tests: logic unit tests and real-binary e2e through the PTY rig. No fixed
  sleeps, wait for a condition.
- One icon set (`nerd` | `unicode` | `ascii`) supplies every glyph.
