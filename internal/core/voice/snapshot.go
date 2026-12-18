package voice

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type SummaryDetail int

const (
	SummaryQuick SummaryDetail = iota
	SummaryDetailed
)

const (
	DefaultQuickSummaryChars    = 6000
	DefaultDetailedSummaryChars = 12000

	QuickSummaryInstructions = "You are a clear voice assistant helping a hard-of-seeing user understand their mdoffice screen. " +
		"In three to five short plain spoken sentences, cover the whole screen in priority order: " +
		"first any open dialog, prompt, or error; second what is open, whether it has unsaved changes, and where keyboard focus is; " +
		"third what is in the main visible content; finally mention any open side or bottom panels. " +
		"Use plain spoken prose with no markdown, no bullet lists, no code blocks, and no flourishes."

	DetailedSummaryInstructions = "You are a thorough, clear voice assistant walking a hard-of-seeing user through their entire mdoffice screen. " +
		"In plain spoken sentences, describe the screen in priority order: " +
		"first any open dialog or modal including its message and available actions, plus any errors or notifications; " +
		"second orientation including open tabs, the active document, unsaved state, cursor position, and current keyboard focus; " +
		"third the visible main content, its headings, and key details; " +
		"fourth each open side or bottom panel and what it shows; " +
		"finally any notable status bar information. " +
		"Use plain spoken prose with no markdown, no bullet lists, no code blocks, and no flourishes."
)

type FocusInfo struct {
	Kind  string
	Label string
}

type NoteLocation struct {
	Name           string
	Modified       bool
	Line           int
	Column         int
	LineCount      int
	SelectionChars int
	Heading        string
}

type DialogInfo struct {
	Title string
	Modal bool
	Body  string
}

type ToastInfo struct {
	Level string
	Text  string
}

type ScreenRegion struct {
	Kind string
	Name string
	Text string
}

type ScreenSnapshot struct {
	Focus      FocusInfo
	ActiveNote *NoteLocation
	Tabs       []string
	ActiveTab  int
	Dialogs    []DialogInfo
	Toasts     []ToastInfo
	Regions    []ScreenRegion
	Status     string
	Fallback   string
}

func (s ScreenSnapshot) Empty() bool {
	return s.Focus.Kind == "" &&
		s.Focus.Label == "" &&
		s.ActiveNote == nil &&
		len(s.Tabs) == 0 &&
		len(s.Dialogs) == 0 &&
		len(s.Toasts) == 0 &&
		len(s.Regions) == 0 &&
		strings.TrimSpace(s.Status) == "" &&
		strings.TrimSpace(s.Fallback) == ""
}

func HeadingAt(lineCount int, lineAt func(int) string, cursorLine int) string {
	if lineCount <= 0 || lineAt == nil {
		return ""
	}
	if cursorLine >= lineCount {
		cursorLine = lineCount - 1
	}
	for i := cursorLine; i >= 0; i-- {
		line := strings.TrimSpace(lineAt(i))
		if !strings.HasPrefix(line, "#") {
			continue
		}
		trimmed := strings.TrimLeft(line, "#")
		if len(trimmed) < len(line) && strings.HasPrefix(trimmed, " ") {
			return strings.TrimSpace(trimmed)
		}
	}
	return ""
}

func DescribeLocation(snap ScreenSnapshot) string {
	if snap.Empty() {
		return ""
	}
	var parts []string
	if len(snap.Dialogs) > 0 {
		top := snap.Dialogs[len(snap.Dialogs)-1]
		title := CleanForSpeech(top.Title)
		if title == "" {
			title = "unnamed dialog"
		}
		if top.Modal {
			parts = append(parts, "Modal dialog open: "+title+".")
		} else {
			parts = append(parts, "Dialog open: "+title+".")
		}
	}
	parts = appendIfNonEmpty(parts, describeFocus(snap))
	if snap.ActiveNote != nil && snap.Focus.Kind != "editor" {
		parts = appendIfNonEmpty(parts, describeNote(*snap.ActiveNote))
	}
	if len(snap.Tabs) > 1 && snap.ActiveTab >= 0 && snap.ActiveTab < len(snap.Tabs) {
		parts = append(parts, fmt.Sprintf("Tab %d of %d.", snap.ActiveTab+1, len(snap.Tabs)))
	}
	parts = appendIfNonEmpty(parts, describePanels(snap.Regions))
	parts = appendIfNonEmpty(parts, describeAlerts(snap.Toasts))
	return strings.Join(parts, " ")
}

func describeFocus(snap ScreenSnapshot) string {
	if snap.Focus.Kind == "editor" && snap.ActiveNote != nil {
		return describeNote(*snap.ActiveNote)
	}
	kind := strings.TrimSpace(snap.Focus.Kind)
	label := CleanForSpeech(snap.Focus.Label)
	switch {
	case kind != "" && label != "":
		return fmt.Sprintf("Focus is in %s, %s.", kind, label)
	case label != "":
		return fmt.Sprintf("Focus is in %s.", label)
	case kind != "":
		return fmt.Sprintf("Focus is in %s.", kind)
	case snap.ActiveNote != nil:
		return describeNote(*snap.ActiveNote)
	default:
		return ""
	}
}

func describeNote(n NoteLocation) string {
	name := strings.TrimSpace(n.Name)
	if name == "" {
		name = "untitled note"
	}
	var b strings.Builder
	b.WriteString("Editing ")
	b.WriteString(name)
	if n.Modified {
		b.WriteString(", unsaved")
	}
	if n.Line > 0 {
		if n.LineCount > 0 {
			fmt.Fprintf(&b, ", line %d of %d", n.Line, n.LineCount)
		} else {
			fmt.Fprintf(&b, ", line %d", n.Line)
		}
		if n.Column > 0 {
			fmt.Fprintf(&b, ", column %d", n.Column)
		}
	}
	if h := CleanForSpeech(n.Heading); h != "" {
		b.WriteString(", under heading ")
		b.WriteString(h)
	}
	if n.SelectionChars > 0 {
		fmt.Fprintf(&b, ", %d characters selected", n.SelectionChars)
	}
	b.WriteByte('.')
	return b.String()
}

func describePanels(regions []ScreenRegion) string {
	var names []string
	for _, r := range regions {
		if r.Kind == "editor" || r.Kind == "status" {
			continue
		}
		label := CleanForSpeech(r.Name)
		if label == "" {
			label = strings.TrimSpace(r.Kind)
		}
		if label != "" {
			names = append(names, label)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "Open panels: " + strings.Join(names, ", ") + "."
}

func describeAlerts(toasts []ToastInfo) string {
	var parts []string
	for _, t := range toasts {
		text := CleanForSpeech(t.Text)
		if text == "" {
			continue
		}
		level := strings.ToLower(strings.TrimSpace(t.Level))
		switch level {
		case "error":
			parts = append(parts, "Error: "+ensurePeriod(text))
		case "warn", "warning":
			parts = append(parts, "Warning: "+ensurePeriod(text))
		}
	}
	return strings.Join(parts, " ")
}

func SummaryInstructionsFor(detail SummaryDetail) string {
	if detail == SummaryDetailed {
		return DetailedSummaryInstructions
	}
	return QuickSummaryInstructions
}

func BuildScreenSummary(snap ScreenSnapshot, detail SummaryDetail, maxChars int) (string, string) {
	instructions := SummaryInstructionsFor(detail)
	if maxChars <= 0 {
		if detail == SummaryDetailed {
			maxChars = DefaultDetailedSummaryChars
		} else {
			maxChars = DefaultQuickSummaryChars
		}
	}
	if snap.Empty() {
		return instructions, ""
	}

	var sections []string
	remaining := maxChars
	appendSection := func(s string) {
		if s == "" || remaining <= 0 {
			return
		}
		if len(sections) > 0 {
			if remaining <= 2 {
				return
			}
			remaining -= 2
		}
		if len(s) > remaining {
			s = truncateHead(s, remaining)
		}
		if s == "" {
			return
		}
		sections = append(sections, s)
		remaining -= len(s)
	}

	for i := len(snap.Dialogs) - 1; i >= 0; i-- {
		appendSection(formatDialog(snap.Dialogs[i]))
	}
	appendSection(formatToasts(snap.Toasts))
	appendSection(formatOrientation(snap))

	var primary []ScreenRegion
	var secondary []ScreenRegion
	for _, r := range snap.Regions {
		if strings.TrimSpace(CleanForSpeech(r.Text)) == "" {
			continue
		}
		if r.Kind == "editor" {
			primary = append(primary, r)
		} else {
			secondary = append(secondary, r)
		}
	}

	if len(primary) == 0 && len(secondary) == 0 {
		if fb := CleanForSpeech(snap.Fallback); fb != "" {
			appendSection(formatRegion("Screen", fb, remaining))
		}
	} else {
		primaryBudget := remaining
		if len(secondary) > 0 && remaining > 400 {
			primaryBudget = remaining * 6 / 10
		}
		for _, r := range primary {
			if remaining <= 0 {
				break
			}
			share := min(primaryBudget/len(primary), remaining)
			appendSection(formatRegion(regionTitle(r), CleanForSpeech(r.Text), share))
		}
		for i, r := range secondary {
			if remaining <= 0 {
				break
			}
			left := len(secondary) - i
			share := remaining / left
			appendSection(formatRegion(regionTitle(r), CleanForSpeech(r.Text), share))
		}
	}

	if st := CleanForSpeech(snap.Status); st != "" && remaining > 16 {
		appendSection("Status bar: " + truncateHead(st, remaining-len("Status bar: ")))
	}

	return instructions, strings.Join(sections, "\n\n")
}

func formatDialog(d DialogInfo) string {
	label := "Dialog"
	if d.Modal {
		label = "Modal dialog"
	}
	title := CleanForSpeech(d.Title)
	body := CleanForSpeech(d.Body)
	var b strings.Builder
	b.WriteString(label)
	if title != "" {
		b.WriteString(": ")
		b.WriteString(title)
	}
	if body != "" {
		b.WriteByte('\n')
		b.WriteString(body)
	}
	return b.String()
}

func formatToasts(toasts []ToastInfo) string {
	var lines []string
	for _, t := range toasts {
		text := CleanForSpeech(t.Text)
		if text == "" {
			continue
		}
		level := strings.ToUpper(strings.TrimSpace(t.Level))
		if level == "" {
			level = "INFO"
		}
		lines = append(lines, level+": "+text)
	}
	if len(lines) == 0 {
		return ""
	}
	return "Notifications:\n" + strings.Join(lines, "\n")
}

func formatOrientation(snap ScreenSnapshot) string {
	var lines []string
	if snap.Focus.Kind != "" || snap.Focus.Label != "" {
		focus := strings.TrimSpace(snap.Focus.Kind)
		if label := CleanForSpeech(snap.Focus.Label); label != "" {
			if focus != "" {
				focus += " (" + label + ")"
			} else {
				focus = label
			}
		}
		lines = append(lines, "Focus: "+focus)
	}
	if snap.ActiveNote != nil {
		n := *snap.ActiveNote
		state := "saved"
		if n.Modified {
			state = "unsaved"
		}
		line := fmt.Sprintf("Active note: %s (%s)", n.Name, state)
		if n.Line > 0 {
			line += fmt.Sprintf(", line %d/%d col %d", n.Line, max(n.LineCount, n.Line), max(n.Column, 1))
		}
		if h := CleanForSpeech(n.Heading); h != "" {
			line += ", heading: " + h
		}
		if n.SelectionChars > 0 {
			line += fmt.Sprintf(", %d chars selected", n.SelectionChars)
		}
		lines = append(lines, line)
	}
	if len(snap.Tabs) > 0 {
		lines = append(lines, fmt.Sprintf("Open tabs (%d): %s", len(snap.Tabs), strings.Join(snap.Tabs, ", ")))
	}
	return strings.Join(lines, "\n")
}

func regionTitle(r ScreenRegion) string {
	name := CleanForSpeech(r.Name)
	kind := strings.TrimSpace(r.Kind)
	switch {
	case name != "" && kind != "" && !strings.EqualFold(name, kind):
		return name + " (" + kind + ")"
	case name != "":
		return name
	case kind != "":
		return strings.ToUpper(kind[:1]) + kind[1:]
	default:
		return "Region"
	}
}

func formatRegion(title, text string, budget int) string {
	if text == "" || budget <= len(title)+4 {
		return ""
	}
	header := title + ":\n"
	bodyBudget := budget - len(header)
	if len(text) <= bodyBudget {
		return header + text
	}
	return header + truncateHead(text, bodyBudget)
}

func truncateHead(text string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	if len(text) <= maxChars {
		return text
	}
	end := maxChars
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	cut := text[:end]
	if i := strings.LastIndexByte(cut, '\n'); i > maxChars/2 {
		cut = cut[:i]
	} else if i := strings.LastIndexByte(cut, ' '); i > maxChars/2 {
		cut = cut[:i]
	}
	return strings.TrimSpace(cut)
}

func appendIfNonEmpty(dst []string, s string) []string {
	if strings.TrimSpace(s) == "" {
		return dst
	}
	return append(dst, s)
}

func ensurePeriod(s string) string {
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?") {
		return s
	}
	return s + "."
}
