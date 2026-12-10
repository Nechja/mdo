package links

import (
	"errors"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/notetmpl"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerFollow() {
	p.h.AddCommand(plugin.Command{
		ID: ID + ".follow", Title: "Follow Link", Category: "Links", Keys: []string{"ctrl+]"}, Scope: plugin.ScopeEditor,
		Run: p.followAtCursor,
	})
	p.h.AddCommand(plugin.Command{
		ID: ID + ".rename-target", Title: "Rename Link Target…", Category: "Links", Scope: plugin.ScopeEditor,
		Run: p.renameTargetAtCursor,
	})
	p.h.AddCommand(plugin.Command{ID: plugin.CommandRenameNote, Hidden: true, Run: p.renameRequested})
	p.h.AddClickHandler(p.clickLink)
	p.h.AddContextMenu(plugin.ContextEditor, p.linkContextMenu)
}

func (p *Plugin) renameRequested() {
	req := plugin.SharedRenameRequest(p.h)
	current := strings.TrimSuffix(path.Base(req.From), path.Ext(req.From))
	mentioned, mentions := p.mentionsOf(req.From, current)
	links, err := p.h.RenamePath(req.From, req.To)
	req.Done, req.Err = true, err
	if err != nil {
		return
	}
	message := "Renamed to " + path.Base(req.To)
	if links > 0 {
		message += ", updated " + plural(links, "link")
	}
	p.offerMentionRename(message, current, strings.TrimSuffix(path.Base(req.To), path.Ext(req.To)), mentioned, mentions)
}

func (p *Plugin) followAtCursor() {
	d := p.h.ActiveDocument()
	if d == nil {
		return
	}
	pos := d.Buffer().Cursor()
	if link, ok := p.linkAt(d, pos); ok {
		p.follow(d, link)
		return
	}
	if tag, ok := tagAt(d, pos); ok {
		p.openFinder(modeText, tagQuery(tag.Name))
		return
	}
	if p.followPathAt(d, pos) {
		return
	}
	p.h.SetStatusMessage("No link under the cursor")
}

func (p *Plugin) clickLink(e plugin.ClickEvent) bool {
	if !e.Ctrl {
		return false
	}
	if link, ok := linkTagIn(e.Tags); ok {
		if link.target.Asset && e.Doc != nil {
			p.h.RevealPosition(e.Doc, e.Pos)
		}
		p.follow(e.Doc, link)
		return true
	}
	if tag, ok := hashTagIn(e.Tags); ok {
		p.openFinder(modeText, tagQuery(tag.tag.Name))
		return true
	}
	return e.Doc != nil && p.followPathAt(e.Doc, e.Pos)
}

func tagQuery(name string) string { return "tag:#" + name + " " }

func (p *Plugin) follow(d plugin.Document, tag linkTag) {
	link := tag.link
	switch {
	case link.External:
		p.openLink(link.Target)
	case link.Target == "":
		p.followLocalAnchor(d, link)
	case tag.target.Resolved:
		p.openResolved(tag)
	case tag.target.Asset:
		p.openAsset(d, link)
	case p.followFileLink(d, link.Target):
	case tag.target.CreatePath != "":
		p.offerCreate(tag.target.CreatePath, link.Target)
	default:
		p.h.Toast(plugin.ToastWarn, "“"+link.Target+"” points outside the notes folder")
	}
}

func (p *Plugin) openExternal(target string) {
	p.h.SetStatusMessage("Opening " + target)
	open := p.open
	plugin.Async(p.h, func() (struct{}, error) { return struct{}{}, open(target) }, func(_ struct{}, err error) {
		if err != nil {
			p.h.Toast(plugin.ToastError, "Could not open "+target+": "+plugin.ErrorReason(err))
			return
		}
		p.h.SetStatusMessage("Opened " + target)
	})
}

var quietSchemes = map[string]bool{"http": true, "https": true, "mailto": true}

func (p *Plugin) openLink(target string) {
	scheme := ""
	if u, err := url.Parse(target); err == nil {
		scheme = strings.ToLower(u.Scheme)
	}
	if quietSchemes[scheme] {
		p.openExternal(target)
		return
	}
	what := "“" + target + "” is not a web or mail link."
	if scheme != "" {
		what = "“" + target + "” is a " + scheme + ": link."
	}
	p.confirmOpen("Open link?", what+" Opening it hands it to whatever program handles it.", target)
}

func (p *Plugin) confirmOpen(title, message, target string) {
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   title,
		Message: message,
		Buttons: []plugin.Button{{Label: "Open"}, {Label: "Cancel", Default: true}},
		OnChoice: func(choice int) {
			if choice == 0 {
				p.openExternal(target)
			}
		},
	})
}

const viewPictureCommand = "images.view"

func (p *Plugin) openAsset(d plugin.Document, link mdlink.Link) {
	file, ok := p.findAsset(d, link)
	if !ok {
		p.h.Toast(plugin.ToastWarn, "File “"+link.Target+"” was not found")
		return
	}
	if p.h.CheckDerivedWrite(file) != nil {
		p.confirmOpen("Open file outside the notes folder?", "“"+link.Target+"” is outside the notes folder:\n"+file, file)
		return
	}
	if mdlink.IsPicture(file) && p.h.CommandEnabled(viewPictureCommand) && p.h.RunCommand(viewPictureCommand) {
		return
	}
	p.openExternal(file)
}

func (p *Plugin) findAsset(d plugin.Document, link mdlink.Link) (string, bool) {
	target := link.Target
	if link.Kind != mdlink.Wiki {
		target = mdlink.DecodeDest(target)
	}
	noteDir := filepath.FromSlash(path.Dir(p.sourcePath(d)))
	for _, candidate := range mdlink.PictureCandidates(noteDir, filepath.FromSlash(p.h.VaultRoot()), filepath.FromSlash(target), link.Kind == mdlink.Wiki) {
		candidate = filepath.ToSlash(candidate)
		if info, err := p.h.FS().Stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
	}
	best := ""
	for _, file := range p.h.Files() {
		if strings.EqualFold(path.Base(file), path.Base(target)) && (best == "" || len(file) < len(best)) {
			best = file
		}
	}
	return best, best != ""
}

func (p *Plugin) openResolved(tag linkTag) {
	if _, err := p.navigate(tag.target.Path, buffer.Pos{Line: tag.target.Line}); err != nil {
		p.h.Toast(plugin.ToastError, "Could not open "+p.h.RelPath(tag.target.Path)+": "+plugin.ErrorReason(err))
		return
	}
	if tag.target.AnchorMissing {
		p.h.Toast(plugin.ToastWarn, anchorName(tag.link)+" not found in "+p.noteTitle(tag.target.Path))
	}
}

func anchorName(link mdlink.Link) string {
	if link.BlockID != "" {
		return "Block “^" + link.BlockID + "”"
	}
	return "Heading “" + link.Heading + "”"
}

func headingLine(d plugin.Document, heading string) (int, bool) {
	want := heading
	if i := strings.LastIndexByte(want, '#'); i >= 0 {
		want = strings.TrimSpace(want[i+1:])
	}
	slug := mdlink.Slug(want)
	b, md := d.Buffer(), d.Markdown()
	for line := 0; line < b.LineCount(); line++ {
		if md.HeadingLevel(line) == 0 {
			continue
		}
		text := mdlink.PlainText(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(b.Line(line)), "#")))
		if strings.EqualFold(text, want) || mdlink.Slug(text) == slug {
			return line, true
		}
	}
	return 0, false
}

func (p *Plugin) followLocalAnchor(d plugin.Document, link mdlink.Link) {
	line, ok := headingLine(d, link.Heading)
	if !ok || link.Heading == "" {
		p.h.Toast(plugin.ToastWarn, anchorName(link)+" not found in this note")
		return
	}
	p.trackActive()
	p.trail.visit(p.walk.here)
	p.h.RevealPosition(d, buffer.Pos{Line: line})
	p.trackActive()
}

func (p *Plugin) offerCreate(file, name string) {
	if _, err := p.h.FS().Stat(file); err == nil {
		if _, err := p.navigate(file, buffer.Pos{}); err != nil {
			p.h.Toast(plugin.ToastError, "Could not open "+p.h.RelPath(file)+": "+plugin.ErrorReason(err))
		}
		return
	}
	if problem := unportableName(name); problem != "" {
		p.h.Toast(plugin.ToastWarn, "Cannot create “"+name+"”: "+problem)
		return
	}
	if err := p.h.CheckDerivedWrite(file); err != nil {
		p.h.Toast(plugin.ToastWarn, "Cannot create “"+name+"”: "+plugin.ErrorReason(err))
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Create note",
		Message: "Create note “" + name + "”?\n" + p.h.RelPath(file),
		Buttons: []plugin.Button{{Label: "Create", Default: true}, {Label: "Cancel"}},
		OnChoice: func(choice int) {
			if choice == 0 {
				p.createAndOpen(file)
			}
		},
	})
}

func (p *Plugin) templateFor(file string) string {
	s := p.h.Settings()
	if s.Notes.Template == "" {
		return ""
	}
	data, err := p.h.FS().ReadFile(path.Join(p.h.VaultRoot(), s.Notes.Template))
	if err != nil {
		p.h.Logf("note template %s: %v", s.Notes.Template, err)
		return ""
	}
	content, _ := notetmpl.Fill(string(data), notetmpl.Values{
		Title: strings.TrimSuffix(path.Base(file), path.Ext(file)), Now: time.Now(), Language: datefmt.Language(p.h.Getenv),
		DateFormat: notetmpl.DateFormat(s),
	})
	return content
}

func (p *Plugin) createNote(file string) error {
	if !strings.HasPrefix(file, p.h.VaultRoot()+"/") {
		return errors.New("the note would be outside the notes folder")
	}
	if err := p.h.CheckDerivedWrite(file); err != nil {
		return err
	}
	if err := p.h.CreateFile(file); err != nil {
		return err
	}
	content := p.templateFor(file)
	if content == "" {
		return nil
	}
	if err := p.h.FS().WriteFile(file, []byte(content)); err != nil {
		return err
	}
	if vault.IsNote(file) {
		p.h.Vault().Update(file, content)
	}
	p.indexChanged()
	return nil
}

func (p *Plugin) createAndOpen(file string) {
	if err := p.createNote(file); err != nil {
		p.h.Toast(plugin.ToastError, "Could not create "+p.h.RelPath(file)+": "+plugin.ErrorReason(err))
		return
	}
	if _, err := p.navigate(file, buffer.Pos{}); err != nil {
		p.h.Toast(plugin.ToastError, "Could not open "+p.h.RelPath(file)+": "+plugin.ErrorReason(err))
		return
	}
	p.h.SetStatusMessage("Created " + p.h.RelPath(file))
}

func linkSource(d plugin.Document, link mdlink.Link) string {
	line := d.Buffer().Line(link.Line)
	if link.Start < 0 || link.End > len(line) || link.Start > link.End {
		return link.Target
	}
	return line[link.Start:link.End]
}

func (p *Plugin) linkContextMenu(ctx plugin.ContextInfo) []plugin.MenuItem {
	if ctx.Doc == nil {
		return nil
	}
	d := ctx.Doc
	if tag, ok := linkTagIn(ctx.Tags); ok {
		return p.linkMenuItems(d, tag)
	}
	if tag, ok := hashTagIn(ctx.Tags); ok {
		name := tag.tag.Name
		return []plugin.MenuItem{
			{Title: "Search Tag #" + name, Primary: true, Run: func() { p.openFinder(modeText, tagQuery(name)) }},
		}
	}
	return nil
}

func (p *Plugin) linkMenuItems(d plugin.Document, tag linkTag) []plugin.MenuItem {
	follow := plugin.MenuItem{Title: "Follow Link", Primary: true, Shortcut: p.h.CommandKeys(ID + ".follow"), Run: func() { p.follow(d, tag) }}
	switch {
	case tag.link.External:
		follow.Title = "Open Link in Browser"
	case tag.broken():
		follow.Title = "Create Note “" + tag.link.Target + "”"
		if _, ok := p.existingFile(d, tag.link.Target); ok {
			follow.Title = "Open File"
		}
	}
	source := linkSource(d, tag.link)
	copyTitle, copied := "Copy Link", source
	if tag.link.External {
		copyTitle, copied = "Copy Link Address", tag.link.Target
	}
	items := []plugin.MenuItem{
		follow,
		plugin.ActionItem(copyTitle, func() {
			p.h.CopyText(copied)
			p.h.SetStatusMessage("Copied " + copied)
		}),
	}
	if tag.target.Resolved && tag.link.Target != "" {
		items = append(items, plugin.ActionItem("Rename Target…", func() { p.promptRenameTarget(tag.target.Path) }))
	}
	return items
}

func (p *Plugin) renameTargetAtCursor() {
	d := p.h.ActiveDocument()
	if d == nil {
		return
	}
	tag, ok := p.linkAt(d, d.Buffer().Cursor())
	switch {
	case !ok:
		p.h.SetStatusMessage("No link under the cursor")
	case !tag.target.Resolved || tag.link.Target == "":
		p.h.SetStatusMessage("The link under the cursor does not point to a note")
	default:
		p.promptRenameTarget(tag.target.Path)
	}
}

func renamedPath(file, name string) string {
	name = strings.TrimSpace(name)
	if !vault.IsNote(name) {
		name += path.Ext(file)
	}
	return path.Join(path.Dir(file), name)
}

func (p *Plugin) promptRenameTarget(file string) {
	current := strings.TrimSuffix(path.Base(file), path.Ext(file))
	p.h.Prompt(plugin.PromptOptions{
		Title: "Rename target", Label: "New name for " + current + ". Links to it are updated.", Initial: current,
		Validate: func(value string) string {
			name := strings.TrimSpace(value)
			switch {
			case name == "" || strings.TrimSuffix(name, ".md") == "":
				return "Enter a name"
			case strings.ContainsAny(name, "/\\"):
				return "A name cannot contain a slash"
			case unportableName(name) != "":
				return unportableName(name)
			case name == current:
				return ""
			}
			target := renamedPath(file, name)
			if _, err := p.h.FS().Stat(target); err == nil && !strings.EqualFold(target, file) {
				return path.Base(target) + " already exists"
			}
			return ""
		},
		OnAccept: func(value string) {
			target := renamedPath(file, value)
			if target == file {
				return
			}
			mentioned, mentions := p.mentionsOf(file, current)
			links, err := p.h.RenamePath(file, target)
			if err != nil {
				p.h.Toast(plugin.ToastError, "Could not rename "+p.h.RelPath(file)+": "+plugin.ErrorReason(err))
				return
			}
			name := strings.TrimSuffix(path.Base(target), path.Ext(target))
			message := "Renamed to " + name
			if links > 0 {
				message += ", updated " + plural(links, "link")
			}
			p.offerMentionRename(message, current, name, mentioned, mentions)
		},
	})
}
