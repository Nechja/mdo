package mcp

import (
	"os"

	"mdoffice/internal/core/history"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/daily"
	"mdoffice/internal/ports"
)

type dailyHost struct {
	env *Env
}

var _ daily.TodayHost = dailyHost{}

func (h dailyHost) FS() ports.FS                               { return h.env.Workspace.FS() }
func (h dailyHost) VaultRoot() string                          { return h.env.Workspace.Root() }
func (h dailyHost) CodeProject() bool                          { return h.env.CodeProject }
func (h dailyHost) Settings() settings.Settings                { return h.env.Workspace.Settings() }
func (h dailyHost) Getenv(key string) string                   { return os.Getenv(key) }
func (h dailyHost) Files() []string                            { return h.env.Workspace.Files() }
func (h dailyHost) RelPath(p string) string                    { return h.env.Workspace.Rel(p) }
func (h dailyHost) StateDir() string                           { return "" }
func (h dailyHost) CheckDerivedWrite(p string) error           { return h.env.Workspace.CheckDerivedWrite(p) }
func (h dailyHost) Documents() []plugin.Document               { return nil }
func (h dailyHost) Toast(level plugin.ToastLevel, text string) {}
func (h dailyHost) Logf(format string, args ...any)            {}

func (h dailyHost) RewriteNote(p string, change func(old []byte) []byte) error {
	return h.env.Workspace.RewriteNote(p, change)
}

func (h dailyHost) KeepVersion(p string, data []byte, reason history.Reason) error {
	return h.env.Workspace.KeepVersion(p, data, reason)
}

func (h dailyHost) Options() plugin.Options {
	return plugin.NewOptions(func(key string) (any, bool) {
		p, ok := h.Settings().Plugins[daily.ID]
		if !ok || p.Options == nil {
			return nil, false
		}
		v, ok := p.Options[key]
		return v, ok
	})
}

func todayNote(env *Env) (string, error) {
	today, err := daily.Today(dailyHost{env: env})
	if err != nil {
		return "", refuse("Today's daily note cannot be created: %v.", err)
	}
	if today.Elsewhere {
		return "", awayFromCode(today.Note)
	}
	if err := checkInside(env, today.File); err != nil {
		return "", err
	}
	if today.Exists {
		return today.File, nil
	}
	if _, err := createNote(env, today.File, today.Content); err != nil {
		return "", err
	}
	if err := today.MarkCarried(); err != nil {
		return "", refuse("Today's note %s was created, but the carried tasks could not be marked as moved: %v.", env.Workspace.Rel(today.File), writeRefusal(env, today.File, err))
	}
	return today.File, nil
}

func awayFromCode(n daily.Note) error {
	if n.File == "" {
		return refuse("This folder is a code project, and MDO keeps no daily notes in code projects. Set a start folder for your notes, or give add_task a path.")
	}
	return refuse("This folder is a code project, so MDO keeps today's note in your notes folder (%s), outside the folder this server serves. Give add_task a path, or serve your notes folder.", n.File)
}

func checkInside(env *Env, abs string) error {
	rel := env.Workspace.Rel(abs)
	if rel == abs {
		return refuse("Today's daily note would be outside the notes folder.")
	}
	checked, err := VaultPath(env, rel)
	if err != nil {
		return err
	}
	if checked != abs {
		return refuse("Today's daily note would be outside the notes folder.")
	}
	return nil
}
