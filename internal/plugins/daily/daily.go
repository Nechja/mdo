package daily

import (
	"errors"
	"path"
	"sort"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/dailyguess"
	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/filename"
	"mdoffice/internal/core/notetmpl"
	"mdoffice/internal/core/settings"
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

var errOutsideVault = errors.New("outside the notes folder")

type Plugin struct {
	h       plugin.Host
	fresh   map[string]freshNote
	offered map[string]bool
}

type freshNote struct {
	content string
	newDir  string
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Daily Notes", Description: "One note per day, opened with a key"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.fresh = map[string]freshNote{}
	p.offered = map[string]bool{}
	p.declareOptions()
	h.AddDocumentListener(func(e plugin.DocumentEvent) {
		if e.Kind == plugin.DocumentClosed {
			p.dropIfUntouched(e.Doc.Path())
		}
	})
	h.AddQuitHook(func(done func()) {
		p.dropUntouched()
		done()
	})
	h.Post(p.offerObsidianSettings)
	plugin.OpenTasksOf(h).List = p.openTaskLines
	h.AddCommand(plugin.Command{ID: "daily.today", Title: "Open Today's Note", Category: "File", Keys: []string{"alt+shift+d"}, Keywords: []string{"daily", "journal", "today"},
		Run: p.openTodayOrOffer})
	h.AddCommand(plugin.Command{ID: "daily.yesterday", Title: "Open Yesterday's Note", Category: "File",
		Run: p.yesterday})
	h.AddCommand(plugin.Command{ID: "daily.carry-over", Title: "Carry Over Open Tasks", Category: "File",
		Run: p.carryOver})
	h.AddCommand(plugin.Command{ID: "daily.tasks-by-person", Title: "Open Tasks by Person", Category: "File",
		Keywords: []string{"people", "person", "mentions", "assigned", "who", "todo"}, Run: p.tasksByPerson})
	h.AddCommand(plugin.Command{ID: "daily.previous", Title: "Previous Daily Note", Category: "Go", Keys: []string{"alt+shift+pgup"},
		Run: func() { p.step(-1) }})
	h.AddCommand(plugin.Command{ID: "daily.next", Title: "Next Daily Note", Category: "Go", Keys: []string{"alt+shift+pgdown"},
		Run: func() { p.step(1) }})
	h.AddMenuItems(plugin.MenuFile, 10, plugin.Submenu("Daily Notes", plugin.CommandItem("daily.today"), plugin.CommandItem("daily.yesterday"), plugin.CommandItem("daily.carry-over"), plugin.CommandItem("daily.tasks-by-person")))
	h.AddMenuItems(plugin.MenuGo, 30, plugin.CommandItem("daily.previous"), plugin.CommandItem("daily.next"))
}

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(
		plugin.OptionSpec{Key: optionFolder, Label: "Daily notes folder", Kind: plugin.OptionText, Default: defaultFolder,
			Description: "Where daily notes live inside this folder. Empty means its top level."},
		plugin.OptionSpec{Key: optionFormat, Label: "Daily note file name", Kind: plugin.OptionText, Default: "",
			Description: "A date format such as YYYY-MM-DD or DD-MM-YYYY dddd for the file name; empty follows Date format on the Editor page. New headings copy the last daily note's heading style, else use this format, else your language's long date.",
			Preview:     p.previewFormat},
		plugin.OptionSpec{Key: optionTemplate, Label: "Daily note template", Kind: plugin.OptionText, Default: "",
			Description: "A note in the notes folder used for new daily notes; {{date}}, {{date:FORMAT}}, {{time}}, {{title}}, {{cursor}} and {{open_tasks}} are filled in."},
	)
}

func (p *Plugin) previewFormat(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value != "" && !usableLayout(datefmt.Layout(value)) {
		return "Not a usable date format. Try YYYY-MM-DD or DD-MM-YYYY dddd.", false
	}
	name := p.nameWith(p.today(), dailyFormat(value, p.h.Settings().DateFormat))
	heading := p.headingStyle(p.today(), value).Render(p.today(), p.locale().Language)
	return "Today's note: " + path.Join(p.folder(), name+".md") + ", headed " + heading, true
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
	return p.onDisk(folder)
}

func (p *Plugin) onDisk(folder string) string {
	return caseOnDisk(folder, func(dir string) []string {
		entries, _ := p.h.FS().ReadDir(path.Join(p.h.VaultRoot(), dir))
		var names []string
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		return names
	})
}

func caseOnDisk(folder string, folders func(dir string) []string) string {
	if folder == "" {
		return ""
	}
	parts := strings.Split(folder, "/")
	for i, part := range parts {
		var same []string
		for _, name := range folders(strings.Join(parts[:i], "/")) {
			if name == part {
				same = []string{part}
				break
			}
			if strings.EqualFold(name, part) {
				same = append(same, name)
			}
		}
		if len(same) != 1 {
			return folder
		}
		parts[i] = same[0]
	}
	return strings.Join(parts, "/")
}

const isoFormat = "YYYY-MM-DD"

var sampleDay = time.Date(2001, 2, 3, 4, 5, 6, 0, time.Local)

func (p *Plugin) format() string {
	return dailyFormat(p.text(optionFormat, ""), p.h.Settings().DateFormat)
}

func dailyFormat(custom, dateFormat string) string {
	if custom != "" && usableLayout(datefmt.Layout(custom)) {
		return custom
	}
	if layout := datefmt.Layout(dateFormat); usableLayout(layout) && !strings.Contains(sampleDay.Format(layout), "/") {
		return dateFormat
	}
	return isoFormat
}

func sameFormat(a, b string) bool { return datefmt.Layout(a) == datefmt.Layout(b) }

func usableLayout(layout string) bool {
	return sampleDay.Format(layout) != layout && filename.Unportable(sampleDay.Format(layout), "note") == ""
}

func (p *Plugin) today() time.Time {
	t := time.Now()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func (p *Plugin) fileFor(day time.Time) string {
	root := p.notesRoot()
	if root == p.h.VaultRoot() {
		if _, files := p.notes(); files[day] != "" {
			return files[day]
		}
	}
	return path.Join(root, p.folder(), p.nameFor(day)+".md")
}

func (p *Plugin) open(day time.Time) {
	if p.notesRoot() == "" {
		p.openUnsavedToday()
		return
	}
	file := p.fileFor(day)
	if _, err := p.h.FS().Stat(file); err == nil {
		_, err := p.h.OpenDocument(file)
		p.fail("Could not open "+p.h.RelPath(file), err)
		return
	}
	if err := p.checkWrite(file); err != nil {
		p.fail("Could not create "+p.shown(file), err)
		return
	}
	newDir := ""
	if _, err := p.h.FS().Stat(path.Dir(file)); err != nil {
		newDir = path.Dir(file)
	}
	if err := p.h.CreateFile(file); err != nil {
		p.fail("Could not create "+p.shown(file), err)
		return
	}
	content, cursor, carried, older := p.render(day, file)
	if err := p.h.FS().WriteFile(file, []byte(content)); err != nil {
		p.fail("Could not create "+p.shown(file), err)
		return
	}
	p.h.Vault().Update(file, content)
	if len(carried) > 0 {
		for _, c := range carried {
			_, err := p.markMoved(c)
			p.fail("Could not mark the carried tasks in "+p.h.RelPath(c.file), err)
		}
	} else {
		p.fresh[file] = freshNote{content: content, newDir: newDir}
	}
	d, err := p.h.OpenDocument(file)
	if err != nil {
		p.fail("Could not open "+p.h.RelPath(file), err)
		return
	}
	p.h.RevealPosition(d, caretAt(d.Buffer(), content, cursor))
	p.h.SetStatusMessage("Created " + p.h.RelPath(file))
	p.mentionOlder(older)
}

func caretAt(b *buffer.Buffer, content string, cursor int) buffer.Pos {
	if cursor >= 0 && cursor <= len(content) {
		before := content[:cursor]
		line := strings.Count(before, "\n")
		return buffer.Pos{Line: line, Col: len(before) - strings.LastIndexByte(before, '\n') - 1}
	}
	end := buffer.Pos{Line: b.LineCount() - 1}
	end.Col = len(b.Line(end.Line))
	return end
}

func (p *Plugin) render(day time.Time, file string) (string, int, carried, carried) {
	content := defaultContent
	if template := p.text(optionTemplate, ""); template != "" {
		inside, safe := settings.SafeFolderPath(template)
		source := path.Join(p.h.VaultRoot(), inside)
		if path.Ext(source) == "" {
			source += ".md"
		}
		data, err := []byte(nil), errOutsideVault
		if safe {
			data, err = p.h.FS().ReadFile(source)
		}
		if err == nil {
			err = p.h.CheckDerivedWrite(source)
		}
		if err != nil {
			p.h.Toast(plugin.ToastWarn, "Daily note template "+template+" could not be read; using a plain heading")
		} else {
			content = string(data)
		}
	}
	var cs, older carried
	tasks := ""
	if notetmpl.Uses(content, "open_tasks") {
		if cs, older = p.tasksBefore(day); len(cs) > 0 {
			tasks = strings.Join(cs.lines(), "\n") + "\n"
		}
	}
	style := p.headingStyle(day, p.text(optionFormat, ""))
	filled, cursor := notetmpl.Fill(content, notetmpl.Values{
		Title: strings.TrimSuffix(path.Base(file), ".md"), Now: day, Clock: time.Now(),
		DateFormat: style.Format, Capital: style.Capital, Language: p.locale().Language, Extra: map[string]string{"open_tasks": tasks},
	})
	if at := strings.Index(filled, tasks); cursor < 0 && tasks != "" && at >= 0 {
		cursor = at + len(tasks) - 1
	}
	return filled, cursor, cs, older
}

func (p *Plugin) dropIfUntouched(file string) {
	note, ok := p.fresh[file]
	if !ok {
		return
	}
	delete(p.fresh, file)
	if data, err := p.h.FS().ReadFile(file); err != nil || string(data) != note.content {
		return
	}
	if p.h.DeletePath(file) != nil || note.newDir == "" {
		return
	}
	if entries, err := p.h.FS().ReadDir(note.newDir); err == nil && len(entries) == 0 {
		_ = p.h.DeletePath(note.newDir)
	}
}

func (p *Plugin) dropUntouched() {
	for file, note := range p.fresh {
		if d := p.documentFor(file); d != nil && (d.Modified() || d.Buffer().Text() != note.content) {
			delete(p.fresh, file)
			continue
		}
		p.dropIfUntouched(file)
	}
}

func (p *Plugin) dayOf(file string) (time.Time, bool) {
	return p.dayIn(path.Join(p.h.VaultRoot(), p.folder())+"/", file)
}

func (p *Plugin) dayIn(prefix, file string) (time.Time, bool) {
	if !strings.HasPrefix(file, prefix) || !strings.HasSuffix(file, ".md") {
		return time.Time{}, false
	}
	name := strings.TrimSuffix(strings.TrimPrefix(file, prefix), ".md")
	if day, ok := datefmt.ParseIn(name, p.format(), p.locale().Language, time.Local); ok {
		return day, true
	}
	day, _, ok := dailyguess.DayOf(name, p.h.Getenv)
	return day, ok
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
	prefix := path.Join(p.h.VaultRoot(), p.folder()) + "/"
	for _, file := range p.h.Files() {
		if day, ok := p.dayIn(prefix, file); ok {
			if _, twice := files[day]; !twice {
				days = append(days, day)
				files[day] = file
			} else if p.inFormat(file) {
				files[day] = file
			}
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
	p.forgetAutoOpened(file)
	_, err := p.h.OpenDocument(file)
	p.fail("Could not open "+p.h.RelPath(file), err)
}

func (p *Plugin) shown(file string) string {
	if rel := p.h.RelPath(file); !strings.HasPrefix(rel, "/") {
		return rel
	}
	return path.Base(file)
}

func (p *Plugin) fail(action string, err error) {
	if err != nil {
		p.h.Toast(plugin.ToastError, action+": "+plugin.ErrorReason(err))
	}
}
