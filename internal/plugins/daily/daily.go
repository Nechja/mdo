package daily

import (
	"path"
	"sort"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/filename"
	"mdoffice/internal/plugin"
)

const (
	ID             = "daily"
	optionFolder   = "folder"
	optionFormat   = "format"
	optionTemplate = "template"
	defaultFolder  = "journal"
	defaultContent = "# {{date}}\n\n"
)

type Plugin struct {
	h plugin.Host
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Daily Notes", Description: "One note per day, opened with a key"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.declareOptions()
	h.AddCommand(plugin.Command{ID: "daily.today", Title: "Open Today's Note", Category: "File", Keys: []string{"alt+shift+d"}, Keywords: []string{"daily", "journal", "today"},
		Run: func() { p.open(p.today()) }})
	h.AddCommand(plugin.Command{ID: "daily.yesterday", Title: "Open Yesterday's Note", Category: "File",
		Run: p.yesterday})
	h.AddCommand(plugin.Command{ID: "daily.carry-over", Title: "Carry Over Open Tasks", Category: "File",
		Run: p.carryOver})
	h.AddCommand(plugin.Command{ID: "daily.previous", Title: "Previous Daily Note", Category: "Go", Keys: []string{"alt+shift+pgup"},
		Run: func() { p.step(-1) }})
	h.AddCommand(plugin.Command{ID: "daily.next", Title: "Next Daily Note", Category: "Go", Keys: []string{"alt+shift+pgdown"},
		Run: func() { p.step(1) }})
	h.AddMenuItems(plugin.MenuFile, 10, plugin.Submenu("Daily Notes", plugin.CommandItem("daily.today"), plugin.CommandItem("daily.yesterday"), plugin.CommandItem("daily.carry-over")))
	h.AddMenuItems(plugin.MenuGo, 30, plugin.CommandItem("daily.previous"), plugin.CommandItem("daily.next"))
}

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(
		plugin.OptionSpec{Key: optionFolder, Label: "Folder", Kind: plugin.OptionText, Default: defaultFolder,
			Description: "Where daily notes live, relative to the vault. Empty means the vault root."},
		plugin.OptionSpec{Key: optionFormat, Label: "File name format", Kind: plugin.OptionText, Default: "",
			Description: "A Go date layout such as 2006-01-02. Empty uses the date format setting."},
		plugin.OptionSpec{Key: optionTemplate, Label: "Template", Kind: plugin.OptionText, Default: "",
			Description: "A note in the vault used for new daily notes; {{date}}, {{time}}, {{title}} and {{open_tasks}} are filled in."},
	)
}

func (p *Plugin) text(key, fallback string) string {
	if v, ok := p.h.Options().Value(key); ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return fallback
}

func (p *Plugin) folder() string {
	folder := strings.Trim(strings.ReplaceAll(p.text(optionFolder, defaultFolder), "\\", "/"), "/")
	for _, part := range strings.Split(folder, "/") {
		if part == ".." {
			return ""
		}
	}
	return folder
}

const isoLayout = "2006-01-02"

var sampleDay = time.Date(2001, 2, 3, 4, 5, 6, 0, time.Local)

func (p *Plugin) format() string {
	if f := p.text(optionFormat, ""); f != "" && sampleDay.Format(f) != f && filename.Unportable(sampleDay.Format(f), "note") == "" {
		return f
	}
	if f := p.h.Settings().DateFormat; !strings.Contains(sampleDay.Format(f), "/") && filename.Unportable(sampleDay.Format(f), "note") == "" {
		return f
	}
	return isoLayout
}

func (p *Plugin) today() time.Time {
	t := time.Now()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func (p *Plugin) fileFor(day time.Time) string {
	return path.Join(p.h.VaultRoot(), p.folder(), day.Format(p.format())+".md")
}

func (p *Plugin) open(day time.Time) {
	file := p.fileFor(day)
	if _, err := p.h.FS().Stat(file); err == nil {
		_, err := p.h.OpenDocument(file)
		p.fail("Could not open "+p.h.RelPath(file), err)
		return
	}
	if err := p.h.CheckDerivedWrite(file); err != nil {
		p.fail("Could not create "+p.h.RelPath(file), err)
		return
	}
	if err := p.h.CreateFile(file); err != nil {
		p.fail("Could not create "+p.h.RelPath(file), err)
		return
	}
	content, carried := p.render(day, file)
	if err := p.h.FS().WriteFile(file, []byte(content)); err != nil {
		p.fail("Could not create "+p.h.RelPath(file), err)
		return
	}
	p.h.Vault().Update(file, content)
	if carried != nil {
		p.fail("Could not mark the carried tasks in "+p.h.RelPath(carried.file), p.markMoved(*carried))
	}
	d, err := p.h.OpenDocument(file)
	if err != nil {
		p.fail("Could not open "+p.h.RelPath(file), err)
		return
	}
	end := buffer.Pos{Line: d.Buffer().LineCount() - 1}
	end.Col = len(d.Buffer().Line(end.Line))
	p.h.RevealPosition(d, end)
	p.h.SetStatusMessage("Created " + p.h.RelPath(file))
}

func (p *Plugin) render(day time.Time, file string) (string, *carry) {
	content := defaultContent
	if template := p.text(optionTemplate, ""); template != "" {
		source := path.Join(p.h.VaultRoot(), template)
		data, err := p.h.FS().ReadFile(source)
		if err == nil {
			err = p.h.CheckDerivedWrite(source)
		}
		if err != nil {
			p.h.Toast(plugin.ToastWarn, "Daily note template "+template+" could not be read; using a plain heading")
		} else {
			content = string(data)
		}
	}
	var carried *carry
	tasks := ""
	if strings.Contains(content, "{{open_tasks}}") {
		if c, ok := p.openTasksBefore(day); ok && len(c.tasks) > 0 {
			carried = &c
			tasks = strings.Join(c.carriedLines(), "\n") + "\n"
		}
	}
	return strings.NewReplacer(
		"{{date}}", day.Format(p.h.Settings().DateFormat),
		"{{time}}", time.Now().Format("15:04"),
		"{{title}}", strings.TrimSuffix(path.Base(file), ".md"),
		"{{open_tasks}}", tasks,
	).Replace(content), carried
}

func (p *Plugin) dayOf(file string) (time.Time, bool) {
	prefix := path.Join(p.h.VaultRoot(), p.folder()) + "/"
	if !strings.HasPrefix(file, prefix) || !strings.HasSuffix(file, ".md") {
		return time.Time{}, false
	}
	day, err := time.ParseInLocation(p.format(), strings.TrimSuffix(strings.TrimPrefix(file, prefix), ".md"), time.Local)
	return day, err == nil
}

func (p *Plugin) step(direction int) {
	from := p.today()
	if d := p.h.ActiveDocument(); d != nil {
		if day, ok := p.dayOf(d.Path()); ok {
			from = day
		}
	}
	if direction > 0 {
		days, files := p.notes()
		for _, day := range days {
			if day.After(from) {
				p.openFile(files[day])
				return
			}
		}
		p.h.SetStatusMessage("No later daily note")
		return
	}
	p.openEarlier(from)
}

func (p *Plugin) yesterday() { p.openEarlier(p.today()) }

func (p *Plugin) openEarlier(day time.Time) {
	if file, ok := p.noteBefore(day); ok {
		p.openFile(file)
		return
	}
	p.h.SetStatusMessage("No earlier daily note")
}

func (p *Plugin) notes() ([]time.Time, map[time.Time]string) {
	var days []time.Time
	files := map[time.Time]string{}
	for _, file := range p.h.Files() {
		if day, ok := p.dayOf(file); ok {
			days = append(days, day)
			files[day] = file
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Before(days[j]) })
	return days, files
}

func (p *Plugin) noteBefore(day time.Time) (string, bool) {
	days, files := p.notes()
	for i := len(days) - 1; i >= 0; i-- {
		if days[i].Before(day) {
			return files[days[i]], true
		}
	}
	return "", false
}

func (p *Plugin) openFile(file string) {
	_, err := p.h.OpenDocument(file)
	p.fail("Could not open "+p.h.RelPath(file), err)
}

func (p *Plugin) fail(action string, err error) {
	if err != nil {
		p.h.Toast(plugin.ToastError, action+": "+plugin.ErrorReason(err))
	}
}
