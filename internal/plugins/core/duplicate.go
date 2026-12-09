package core

import (
	"bytes"
	"errors"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"mdoffice/internal/plugin"
)

var errNotText = errors.New("only text files can be duplicated")

func (p *Plugin) canDuplicateActive() bool {
	d := p.h.ActiveDocument()
	return d != nil && !d.Untitled() && p.h.VirtualKey(d) == ""
}

func (p *Plugin) duplicateActive() {
	if p.canDuplicateActive() {
		p.duplicate(p.h.ActiveDocument().Path())
	}
}

func (p *Plugin) duplicate(file string) {
	content, err := p.currentText(file)
	if err != nil {
		p.fail("Duplicate", err)
		return
	}
	target := copyName(file, func(candidate string) bool {
		_, err := p.h.FS().Stat(candidate)
		return err == nil
	})
	if err := p.h.CheckDerivedWrite(target); err != nil {
		p.fail("Duplicate", err)
		return
	}
	d := p.h.NewDocument(content)
	if err := p.h.SaveDocumentAs(d, target); err != nil {
		return
	}
	p.h.SetStatusMessage("Duplicated " + path.Base(file) + " as " + p.h.RelPath(target))
}

func (p *Plugin) currentText(file string) (string, error) {
	for _, d := range p.h.Documents() {
		if d.Path() == file {
			return d.Buffer().Text(), nil
		}
	}
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", errNotText
	}
	return string(data), nil
}

func copyName(file string, exists func(string) bool) string {
	ext := path.Ext(file)
	stem := strings.TrimSuffix(file, ext)
	candidate := stem + " copy" + ext
	for n := 2; exists(candidate); n++ {
		candidate = stem + " copy " + strconv.Itoa(n) + ext
	}
	return candidate
}

func (p *Plugin) duplicateMenuItem(ctx plugin.ContextInfo) []plugin.MenuItem {
	if ctx.Path == "" || ctx.IsDir {
		return nil
	}
	target := ctx.Path
	return []plugin.MenuItem{plugin.ActionItem("Duplicate File", func() { p.duplicate(target) })}
}
