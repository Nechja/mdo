package launch

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"mdoffice/internal/adapters/config"
	gitcli "mdoffice/internal/adapters/git"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/ignore"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/mcp"
)

const mcpUsage = `Usage: mdo mcp [--write] [--allow-code] [--config-dir DIR] [folder]

Serves a notes folder to AI agents over MCP (JSON-RPC on stdin and stdout).
Read-only unless --write is given; every write is kept in Local History first.
Without a folder it serves the folder mdo itself would open.

  --write         allow tools that change notes
  --allow-code    serve a folder that looks like a code project
  --config-dir    read settings from DIR

Add it to Claude Code:
  claude mcp add mdo -- mdo mcp /path/to/notes
`

type mcpArguments struct {
	folder    string
	configDir string
	write     bool
	allowCode bool
	help      bool
}

func parseMCPArguments(args []string) (mcpArguments, error) {
	var out mcpArguments
	folders := 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, inline, hasInline := strings.Cut(arg, "=")
		switch {
		case arg == "--write" || arg == "-write":
			out.write = true
		case arg == "--allow-code" || arg == "-allow-code":
			out.allowCode = true
		case arg == "--help" || arg == "-help" || arg == "-h":
			out.help = true
		case name == "--config-dir" || name == "-config-dir":
			switch {
			case hasInline:
				out.configDir = inline
			case i+1 < len(args):
				i++
				out.configDir = args[i]
			default:
				return out, fmt.Errorf("--config-dir needs a value")
			}
		case arg == "--":
			for _, rest := range args[i+1:] {
				out.folder = rest
				folders++
			}
			i = len(args)
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			return out, fmt.Errorf("unknown option %s", arg)
		default:
			out.folder = arg
			folders++
		}
	}
	if folders > 1 {
		return out, fmt.Errorf("give one folder at most")
	}
	return out, nil
}

func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	parsed, err := parseMCPArguments(args)
	if err != nil {
		fmt.Fprintf(stderr, "mdo mcp: %v\n\n%s", err, mcpUsage)
		return 2
	}
	if parsed.help {
		fmt.Fprint(stderr, mcpUsage)
		return 0
	}
	logger := log.New(stderr, "mdo mcp: ", 0)
	home, _ := os.UserHomeDir()
	configDir := parsed.configDir
	if configDir == "" {
		configDir = os.Getenv(config.EnvConfigDir)
	}
	paths := config.ResolvePaths(configDir, os.Getenv, home)
	store := config.New(paths)
	cfg, warnings := store.LoadSettings()
	for _, w := range warnings {
		logger.Print(w.String())
	}

	root, err := mcpRoot(parsed.folder, cfg.Vault.Root)
	if err != nil {
		fmt.Fprintf(stderr, "mdo mcp: %v\n", err)
		return 1
	}
	if settings.HomeLike(root, os.Getenv) {
		fmt.Fprintf(stderr, "mdo mcp: %s is your home folder or above it; name a notes folder instead, as in: mdo mcp ~/notes\n", root)
		return 1
	}
	cfg, folderWarnings := config.ForFolder(store, root).Adopt(cfg)
	for _, w := range folderWarnings {
		logger.Print(w.String())
	}

	fsys := osfs.New(root)
	workspace := app.NewWorkspace(app.Options{
		FS: fsys, Root: root, StateDir: paths.StateDir, PID: os.Getpid(), Alive: processAlive,
		Settings: func() settings.Settings { return cfg },
		Ceilings: ignore.Ceilings(home, os.Getenv("GIT_CEILING_DIRECTORIES")),
		History:  versionStore(fsys, paths.StateDir),
		Git:      gitcli.NewPort(),
	})
	code := settings.CodeProject(settings.Project{Root: root, Kind: cfg.Notes.FolderKind, Getenv: os.Getenv, Files: workspace.Files(), Names: namesIn})
	if code && !parsed.allowCode {
		fmt.Fprintf(stderr, "mdo mcp: %s looks like a code project, not a notes folder; add --allow-code to serve it anyway\n", root)
		return 1
	}
	workspace.SetShowHidden(cfg.Vault.HiddenShown(code))

	env := &mcp.Env{Workspace: workspace, Root: root, Write: parsed.write, CodeProject: code}
	tools := mcp.ReadTools(env)
	if parsed.write {
		tools = append(tools, mcp.WriteTools(env)...)
	}
	logger.Printf("serving %s (%s)", root, mcpMode(parsed.write))

	err = mcp.Serve(context.Background(), stdin, stdout, mcp.Options{
		Name: "mdo", Version: Version, Tools: tools, Logf: logger.Printf,
		Instructions: mcpInstructions(root, parsed.write),
	})
	if err != nil {
		logger.Print(err)
		return 1
	}
	return 0
}

func mcpRoot(folder, configured string) (string, error) {
	if folder == "" {
		cwd, err := absolute(".")
		if err != nil {
			return "", err
		}
		folder, _ = startingRoot(cwd, configured)
	}
	root, err := absolute(folder)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", root)
	}
	return root, nil
}

func namesIn(dir string) []string {
	entries, _ := os.ReadDir(filepath.FromSlash(dir))
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

func mcpMode(write bool) string {
	if write {
		return "writes on"
	}
	return "read-only"
}

func mcpInstructions(root string, write bool) string {
	text := "MDO serves the Markdown notes folder " + root + ". Paths are relative to it, with forward slashes."
	if write {
		return text + " Writes are on: every change is kept in Local History first, and a note changed meanwhile is refused rather than overwritten."
	}
	return text + " This server is read-only; start it with --write to change notes."
}
