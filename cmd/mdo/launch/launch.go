package launch

import (
	"fmt"
	"github.com/charmbracelet/colorprofile"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"mdoffice/cmd/mdo/builtin"
	"mdoffice/internal/adapters/clipboard"
	"mdoffice/internal/adapters/config"
	gitcli "mdoffice/internal/adapters/git"
	"mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/ignore"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui"
)

var Version = "0.1.0"

func Main(args []string, plugins []plugin.Plugin) int {
	if len(args) > 0 && args[0] == "mcp" {
		stdout := os.Stdout
		os.Stdout = os.Stderr
		return runMCP(args[1:], os.Stdin, stdout, os.Stderr)
	}
	return run(args, plugins, os.Stdout, os.Stderr)
}

func interactive() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

func programOptions() []tea.ProgramOption {
	options := []tea.ProgramOption{tea.WithoutSignalHandler(), tea.WithFPS(120)}
	if colorprofile.Detect(os.Stdout, os.Environ()) == colorprofile.NoTTY {
		options = append(options, tea.WithColorProfile(colorprofile.ASCII))
	}
	return options
}

const noTerminal = "mdo needs an interactive terminal; run it in a terminal window, not with its input or output redirected"

func run(args []string, plugins []plugin.Plugin, stdout, stderr io.Writer) int {
	parsed, err := parseArguments(args)
	if err != nil {
		fmt.Fprintf(stderr, "mdo: %v\n\n%s", err, usage)
		return 2
	}
	home, _ := os.UserHomeDir()
	configDir := parsed.configDir
	if configDir == "" {
		configDir = os.Getenv(config.EnvConfigDir)
	}
	paths := config.ResolvePaths(configDir, os.Getenv, home)
	if parsed.help {
		fmt.Fprint(stdout, usage)
		fmt.Fprintf(stdout, helpFooter, paths.ConfigFile(), paths.StateDir)
		return 0
	}
	if parsed.version {
		fmt.Fprintln(stdout, "mdo "+Version)
		return 0
	}
	store := config.New(paths)
	themes := theme.NewRegistry()
	warnings := warningTexts(store.LoadThemesInto(themes))
	if code, handled := handleThemeFlags(parsed, themes, stdout, stderr); handled {
		return code
	}
	if !interactive() {
		fmt.Fprintln(stderr, noTerminal)
		return 1
	}
	return runInteractive(parsed, home, paths, store, themes, plugins, warnings, stderr)
}

func handleThemeFlags(parsed arguments, themes *theme.Registry, stdout, stderr io.Writer) (int, bool) {
	if parsed.listThemes {
		if !printThemes(stdout, themes, parsed.collection) {
			fmt.Fprintf(stderr, "mdo: no theme collection %q (collections: %s)\n", parsed.collection, strings.Join(collectionNames(themes), ", "))
			return 2, true
		}
		return 0, true
	}
	if parsed.theme != "" {
		if _, ok := themes.Get(theme.NormalizeID(parsed.theme)); !ok {
			fmt.Fprintf(stderr, "mdo: unknown theme %q (see mdo --list-themes)\n", parsed.theme)
			return 2, true
		}
	}
	return 0, false
}

func runInteractive(parsed arguments, home string, paths config.Paths, store *config.Store, themes *theme.Registry, plugins []plugin.Plugin, warnings []string, stderr io.Writer) int {
	created, err := store.EnsureDefaultConfig()
	if err != nil {
		warnings = append(warnings, "Could not write the default settings: "+err.Error())
	}
	cfg, loadWarnings := store.LoadSettings()
	warnings = append(warnings, warningTexts(loadWarnings)...)

	cwd, err := absolute(".")
	if err != nil {
		fmt.Fprintf(stderr, "mdo: %v\n", err)
		return 1
	}
	root, targets, why, err := resolveTargets(parsed.targets, cfg, cwd)
	if err != nil {
		fmt.Fprintf(stderr, "mdo: %v\n", err)
		return 1
	}
	var folderStore ports.ConfigStore = store
	var folderWarnings []ports.ConfigWarning
	if !settings.HomeLike(root, os.Getenv) {
		folder := config.ForFolder(store, root)
		cfg, folderWarnings = folder.Adopt(cfg)
		folderStore = folder
	}
	logger, closeLog := openLog(paths.StateDir)
	defer closeLog()
	for _, w := range folderWarnings {
		logger.Print(w.String())
	}

	lock := acquireInstance(paths.StateDir, filepath.ToSlash(filepath.Clean(root)))
	defer lock.release()
	sharing := lock.sameVault(filepath.ToSlash(filepath.Clean(root)))
	if warning := sharedVaultWarning(sharing); warning != "" {
		warnings = append(warnings, warning)
	}

	fsys := osfs.New(root)
	go fsys.RemoveStaleTemps(time.Now())
	var model *ui.Model
	workspace := app.NewWorkspace(app.Options{
		FS: fsys, Root: root, StateDir: paths.StateDir, PID: os.Getpid(), Alive: processAlive,
		Settings: func() settings.Settings { return currentSettings(model, cfg) },
		Ceilings: ignore.Ceilings(home, os.Getenv("GIT_CEILING_DIRECTORIES")),
		History:  versionStore(fsys, paths.StateDir),
		Git:      gitcli.NewPort(),
	})
	workspace.RecoveryInBackground()
	model = ui.New(ui.Options{
		Workspace: workspace, Store: folderStore, Settings: cfg, Themes: themes, ThemeOverride: parsed.theme,
		Clipboard: clipboard.New(), FS: fsys, Plugins: plugins, Open: targets, Getenv: os.Getenv, Services: builtin.Services(os.Getenv, Version),
		Version: Version, VaultReason: why, ConfigCreated: created, FolderNotice: folderNotice(folderWarnings), StateDir: paths.StateDir, SettingsPath: filepath.ToSlash(paths.ConfigFile()),
		Logf: logger.Printf, Warnings: warnings, SessionKey: sessionKeyFor(workspace.Root(), len(sharing)),
		DebugCommands: os.Getenv("MDO_DEBUG_COMMANDS") != "",
		DebugFaultIn:  os.Getenv("MDO_DEBUG_PANIC_PLUGIN"),
	})
	program := tea.NewProgram(model, programOptions()...)
	model.SetProgram(program)
	stopSignals := forwardSignals(program)
	stopProfile := startProfile(os.Getenv("MDO_PPROF"))
	_, err = program.Run()
	stopProfile()
	stopSignals()
	if err != nil {
		model.KeepUnsaved()
		reportCrash(stderr, model, err)
		return 1
	}
	if model.Terminated() {
		reportKept(stderr, "mdo: stopped by a signal.", model)
		return 1
	}
	if dir := model.Relaunch(); dir != "" {
		workspace.ReleaseRecovery()
		logger.Printf("open folder %s", dir)
		lock.release()
		closeLog()
		code, err := relaunch(relaunchArgs(parsed, dir))
		if err != nil {
			reportKept(stderr, fmt.Sprintf("mdo: could not open %s: %v", dir, err), model)
		}
		return code
	}
	return 0
}

func folderNotice(warnings []ports.ConfigWarning) string {
	switch len(warnings) {
	case 0:
		return ""
	case 1:
		w := warnings[0]
		w.File = settings.FolderFile
		return w.String()
	}
	return fmt.Sprintf("%d settings in %s ignored", len(warnings), settings.FolderFile)
}

func versionStore(fsys *osfs.FS, stateDir string) ports.History {
	if stateDir == "" {
		return nil
	}
	return history.New(fsys, filepath.ToSlash(stateDir))
}

func forwardSignals(program *tea.Program) (stop func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-signals:
				program.Send(ui.TerminateMsg{})
			case <-done:
				return
			}
		}
	}()
	return func() {
		signal.Stop(signals)
		close(done)
	}
}

func currentSettings(model *ui.Model, initial settings.Settings) settings.Settings {
	if model == nil {
		return initial
	}
	return model.Settings()
}

func reportCrash(stderr io.Writer, model *ui.Model, err error) {
	reportKept(stderr, fmt.Sprintf("mdo: %v", err), model)
}

func reportKept(stderr io.Writer, headline string, model *ui.Model) {
	fmt.Fprintln(stderr, headline)
	if err := model.RecoveryError(); err != nil {
		fmt.Fprintln(stderr, "Some unsaved changes could not be kept: "+err.Error())
	}
	files := model.RecoveryFiles()
	if len(files) == 0 {
		return
	}
	fmt.Fprintln(stderr, "Unsaved changes were kept and will be offered the next time you open these files:")
	for _, f := range files {
		fmt.Fprintln(stderr, "  "+f)
	}
}

func warningTexts[T fmt.Stringer](warnings []T) []string {
	out := make([]string, len(warnings))
	for i, w := range warnings {
		out[i] = w.String()
	}
	return out
}

func collectionNames(themes *theme.Registry) []string {
	var names []string
	for _, g := range theme.Grouped(themes.List()) {
		names = append(names, g.Collection)
	}
	return names
}

func printThemes(w io.Writer, themes *theme.Registry, collection string) bool {
	want := theme.NormalizeID(collection)
	found := false
	for _, g := range theme.Grouped(themes.List()) {
		if want != "" && theme.NormalizeID(g.Collection) != want {
			continue
		}
		if found {
			fmt.Fprintln(w)
		}
		found = true
		fmt.Fprintf(w, "%s\n", g.Collection)
		for _, t := range g.Themes {
			kind := "light"
			if t.Dark {
				kind = "dark"
			}
			fmt.Fprintf(w, "  %-24s %-6s %s\n", t.ID, kind, t.Name)
		}
	}
	return found
}

func openLog(stateDir string) (*log.Logger, func()) {
	if stateDir == "" || os.MkdirAll(stateDir, 0o700) != nil {
		return log.New(io.Discard, "", 0), func() {}
	}
	f, err := os.OpenFile(filepath.Join(stateDir, "mdo.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return log.New(io.Discard, "", 0), func() {}
	}
	return log.New(f, "", log.LstdFlags), func() { f.Close() }
}

func absolute(path string) (string, error) {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(abs), nil
}

const fileOwnFolder = "the file's own folder"

func vaultOf(file, configured string) (root, why string) {
	dir := filepath.Dir(file)
	if configured != "" {
		if root, err := absolute(configured); err == nil && strings.HasPrefix(filepath.ToSlash(file), strings.TrimSuffix(root, "/")+"/") {
			return root, "your notes folder setting"
		}
	}
	home, _ := os.UserHomeDir()
	for at := dir; ; at = filepath.Dir(at) {
		if marker := vaultMarker(at); marker != "" {
			return filepath.ToSlash(at), "the nearest folder with " + marker
		}
		if isRepoTop(at, home) {
			return filepath.ToSlash(at), "the nearest folder with .git"
		}
		if filepath.Dir(at) == at {
			return filepath.ToSlash(dir), fileOwnFolder
		}
	}
}

func vaultMarker(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, ".mdo")); err == nil && !settings.HomeLike(dir, os.Getenv) {
		return ".mdo"
	}
	if info, err := os.Stat(filepath.Join(dir, ".obsidian")); err == nil && info.IsDir() {
		return ".obsidian"
	}
	return ""
}

func startingRoot(cwd, configured string) (root, why string) {
	cwd = filepath.ToSlash(filepath.Clean(cwd))
	if configured != "" && atOrAboveHome(cwd) {
		if abs, err := absolute(configured); err == nil {
			return abs, "your notes folder setting, since mdo started in your home folder"
		}
	}
	return cwd, "the folder you started mdo in"
}

func atOrAboveHome(dir string) bool {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return dir == "/"
	}
	home = filepath.ToSlash(filepath.Clean(home))
	return dir == home || dir == "/" || strings.HasPrefix(home, strings.TrimSuffix(dir, "/")+"/")
}

func isRepoTop(dir, home string) bool {
	if home != "" && (dir == home || strings.HasPrefix(home, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))) {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func containsFile(dir, file string) bool {
	if atOrAboveHome(dir) || !strings.HasPrefix(file, strings.TrimSuffix(dir, "/")+"/") {
		return false
	}
	info, err := os.Stat(filepath.Dir(file))
	return err == nil && info.IsDir()
}

func resolveTargets(targets []target, cfg settings.Settings, cwd string) (root string, open []ui.OpenTarget, why string, err error) {
	cwd = filepath.ToSlash(filepath.Clean(cwd))
	for _, t := range targets {
		abs, err := absolute(t.path)
		if err != nil {
			return "", nil, "", err
		}
		info, statErr := os.Stat(abs)
		switch {
		case statErr == nil && info.IsDir():
			if root == "" {
				root, why = abs, "the folder you named"
			}
		default:
			if root == "" {
				root, why = vaultOf(abs, cfg.Vault.Root)
				if why == fileOwnFolder && containsFile(cwd, abs) {
					root, why = cwd, "the folder you started mdo in"
				}
			}
			open = append(open, ui.OpenTarget{Path: abs, Line: t.line, Col: t.col})
		}
	}
	if root == "" {
		root, why = startingRoot(cwd, cfg.Vault.Root)
	}
	if info, statErr := os.Stat(root); statErr != nil || !info.IsDir() {
		return "", nil, "", fmt.Errorf("%s is not a folder", root)
	}
	return root, open, why, nil
}
