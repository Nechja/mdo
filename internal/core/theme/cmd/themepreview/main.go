package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"mdoffice/internal/core/theme"
)

func main() {
	only := flag.String("theme", "", "show only this theme id")
	roles := flag.Bool("roles", false, "list every role with its colors and contrast")
	summary := flag.Bool("summary", false, "plain one-line-per-theme summary")
	width := flag.Int("width", 72, "width of the stripe bars")
	flag.Parse()

	reg := theme.NewRegistry()
	list := reg.List()
	if *only != "" {
		t, ok := reg.Get(*only)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown theme %q\n", *only)
			os.Exit(1)
		}
		list = []*theme.Theme{t}
	}
	for _, t := range list {
		if *summary {
			printSummary(t)
			continue
		}
		printSample(t, *width)
		if *roles {
			printRoles(t)
		}
		fmt.Println()
	}
}

func sgr(s theme.Style, fallbackBG theme.Color) string {
	var p []string
	if s.Bold {
		p = append(p, "1")
	}
	if s.Faint {
		p = append(p, "2")
	}
	if s.Italic {
		p = append(p, "3")
	}
	if s.Strike {
		p = append(p, "9")
	}
	switch s.Underline {
	case theme.UnderlineSingle:
		p = append(p, "4")
	case theme.UnderlineDouble:
		p = append(p, "4:2")
	case theme.UnderlineCurly:
		p = append(p, "4:3")
	case theme.UnderlineDotted:
		p = append(p, "4:4")
	case theme.UnderlineDashed:
		p = append(p, "4:5")
	}
	if s.UnderlineColor.IsSet() {
		r, g, b := s.UnderlineColor.RGB8()
		p = append(p, fmt.Sprintf("58:2::%d:%d:%d", r, g, b))
	}
	if s.FG.IsSet() {
		r, g, b := s.FG.RGB8()
		p = append(p, fmt.Sprintf("38;2;%d;%d;%d", r, g, b))
	}
	bg := s.BG
	if !bg.IsSet() {
		bg = fallbackBG
	}
	if bg.IsSet() {
		r, g, b := bg.RGB8()
		p = append(p, fmt.Sprintf("48;2;%d;%d;%d", r, g, b))
	}
	return "\x1b[" + strings.Join(p, ";") + "m"
}

const reset = "\x1b[0m"

func bar(cs []theme.Color) string {
	var b strings.Builder
	for _, c := range cs {
		r, g, bl := c.RGB8()
		fmt.Fprintf(&b, "\x1b[48;2;%d;%d;%dm ", r, g, bl)
	}
	return b.String() + reset
}

func printSummary(t *theme.Theme) {
	worst, worstRole := 99.0, ""
	for _, p := range theme.Pairings() {
		if p.Tier != theme.TierBody || p.Underline {
			continue
		}
		fg, bg := t.Style(p.Role).FG, t.Style(p.On).BG
		if !fg.IsSet() || !bg.IsSet() {
			continue
		}
		if c := theme.Contrast(fg, bg); c < worst {
			worst, worstRole = c, p.Role.String()+" on "+p.On.String()
		}
	}
	minD := 9.0
	acc := t.Accents()
	for i := range acc {
		for j := i + 1; j < len(acc); j++ {
			minD = min(minD, theme.Distance(acc[i], acc[j]))
		}
	}
	var hs []string
	for _, a := range acc {
		l, c, h := a.OKLCH()
		hs = append(hs, fmt.Sprintf("%s(L%.2f C%.2f h%3.0f)", a.Hex(), l, c, h))
	}
	fmt.Printf("%-18s bg=%s sel=%s text=%s issues=%d worst-body=%.2f (%s) min-accent-dist=%.3f\n    accents: %s\n",
		t.ID, t.Style(theme.EditorBG).BG, t.Style(theme.Selection).BG, t.Style(theme.Text).FG,
		len(t.ContrastIssues()), worst, worstRole, minD, strings.Join(hs, " "))
}

func printSample(t *theme.Theme, width int) {
	ed := t.Style(theme.EditorBG).BG
	line := func(parts ...string) {
		fmt.Println(strings.Join(parts, "") + sgr(t.Style(theme.EditorBG), ed) + "\x1b[K" + reset)
	}
	st := func(r theme.Role, text string) string { return sgr(t.Style(r), ed) + text + reset }
	onSurf := func(r, surface theme.Role, text string) string {
		return sgr(t.On(r, surface), ed) + text + reset
	}
	sp := sgr(t.Style(theme.EditorBG), ed) + " " + reset

	fmt.Printf("%s  (%s)\n", t.Name, t.ID)
	fmt.Println(bar(t.StripeBar(width)))
	fmt.Println(bar(t.StripeGradient(width)))
	fmt.Println(st(theme.MenuBar, " File  Edit  View ") + st(theme.MenuItemSelected, " Insert ") + st(theme.MenuBar, " Help "+strings.Repeat(" ", max(0, width-31))))
	fmt.Println(st(theme.TabActive, " notes.md ") + st(theme.TabInactive, " todo.md ") + st(theme.TabModified, "●") + st(theme.TabInactive, " ") + st(theme.TabHover, " draft.md ") + st(theme.TabBar, strings.Repeat(" ", max(0, width-31))))
	for i := 1; i <= 6; i++ {
		r := theme.HeadingRole(i)
		line(st(theme.LineNumber, fmt.Sprintf(" %2d ", i)), st(theme.MDHeadingMarker, strings.Repeat("#", i)+" "), st(r, fmt.Sprintf("Heading %d", i)),
			st(theme.TextMuted, fmt.Sprintf("   %s %.1f:1", t.Style(r).FG, theme.Contrast(t.Style(r).FG, ed))))
	}
	line(st(theme.LineNumber, "  7 "), st(theme.Text, "Plain text, "), st(theme.MDBold, "bold"), sp, st(theme.MDItalic, "italic"), sp,
		st(theme.MDStrikethrough, "struck"), sp, st(theme.MDHighlight, "==highlight=="), sp, st(theme.MDInlineCode, "`code`"), sp,
		st(theme.MDLinkText, "link"), st(theme.MDLinkURL, "(https://x.y)"))
	cur := func(r theme.Role, text string) string { return onSurf(r, theme.CurrentLine, text) }
	fmt.Println(cur(theme.LineNumberActive, "  8 ") + cur(theme.Text, "Current line with ") + cur(theme.MDWikilink, "[[wikilink]]") + cur(theme.Text, " ") +
		cur(theme.MDWikilinkBroken, "[[broken]]") + cur(theme.Text, " ") + cur(theme.MDTag, "#tag") + cur(theme.Text, " ") + cur(theme.MDFootnote, "[^1]") +
		cur(theme.Text, " ") + cur(theme.DiagSpelling, "mispeled") + cur(theme.Text, " ") + cur(theme.DiagGrammar, "grammar") + sgr(t.Style(theme.CurrentLine), ed) + "\x1b[K" + reset)
	sel := func(r theme.Role, text string) string { return onSurf(r, theme.Selection, text) }
	line(st(theme.LineNumber, "  9 "), sel(theme.Text, "Selected text "), sel(theme.MDHeading1, "h1"), sel(theme.Text, " "), sel(theme.MDHeading3, "h3"), sel(theme.Text, " "),
		sel(theme.MDLinkURL, "dim"), sp, st(theme.FindMatch, "find"), sp, st(theme.FindMatchActive, "active"), sp, st(theme.MatchingBracket, "("), sp, st(theme.Cursor, "C"))
	line(st(theme.LineNumber, " 10 "), st(theme.MDListMarker, "- "), st(theme.MDTaskUnchecked, "[ ] "), st(theme.Text, "todo  "),
		st(theme.MDTaskChecked, "[x] "), st(theme.MDTaskCheckedText, "done"), sp, st(theme.MDOrderedMarker, "1. "), st(theme.MDBlockquoteMarker, "> "),
		st(theme.MDBlockquote, "quote"), sp, st(theme.MDCallout, "[!note]"), sp, st(theme.MDMath, "$x^2$"), sp, st(theme.MDEmbed, "![[embed]]"))
	code := func(r theme.Role, text string) string { return onSurf(r, theme.MDCodeBlock, text) }
	fmt.Println(st(theme.LineNumber, " 11 ") + code(theme.CodeKeyword, "func") + code(theme.CodePlain, " ") + code(theme.CodeFunction, "main") + code(theme.CodePunctuation, "() { ") +
		code(theme.CodeVariable, "x") + code(theme.CodeOperator, " := ") + code(theme.CodeNumber, "42") + code(theme.CodePunctuation, "; ") + code(theme.CodeType, "string") +
		code(theme.CodePunctuation, "(") + code(theme.CodeString, `"hi"`) + code(theme.CodePunctuation, ") } ") + code(theme.CodeComment, "// note") + sgr(t.Style(theme.MDCodeBlock), ed) + "\x1b[K" + reset)
	fmt.Println(st(theme.Sidebar, " vault ") + st(theme.SidebarDirectory, " notes/ ") + st(theme.SidebarItem, " a.md ") + st(theme.SidebarItemSelected, " b.md ") +
		st(theme.PickerItem, " pick") + onSurf(theme.PickerMatch, theme.PickerItem, "er") + st(theme.PickerItemSelected, " sel") + onSurf(theme.PickerMatch, theme.PickerItemSelected, "ect ") +
		st(theme.Button, " Cancel ") + st(theme.ButtonFocused, " OK ") + st(theme.ButtonDanger, " Delete ") + st(theme.Input, " input ") + st(theme.InputPlaceholder, "placeholder "))
	fmt.Println(st(theme.StatusMode, " EDIT ") + st(theme.StatusAccent, " main ") + st(theme.StatusBar, " Ln 8, Col 3 ") + st(theme.StatusMuted, " 120 words ") +
		st(theme.ToastInfo, " info ") + st(theme.ToastSuccess, " saved ") + st(theme.ToastWarn, " warn ") + st(theme.ToastError, " error ") + st(theme.Tooltip, " tooltip "))
	if issues := t.ContrastIssues(); len(issues) > 0 {
		for _, i := range issues {
			fmt.Println("  CONTRAST: " + i.String())
		}
	}
}

func printRoles(t *theme.Theme) {
	seen := map[theme.Role]bool{}
	for _, p := range theme.Pairings() {
		s := t.Style(p.Role)
		fg := s.FG
		part := "fg"
		if p.Underline {
			fg, part = s.UnderlineColor, "ul"
		}
		bg := t.Style(p.On).BG
		if !fg.IsSet() || !bg.IsSet() {
			continue
		}
		seen[p.Role] = true
		show := t.On(p.Role, p.On)
		fmt.Printf("  %s %-22s %s %s on %-20s %s %5.2f:1 (min %.1f)\n",
			sgr(show, bg)+" Sample "+reset, p.Role, part, fg, p.On, bg, theme.Contrast(fg, bg), t.MinContrast(p.Tier))
	}
	for _, r := range theme.Roles() {
		if !seen[r] {
			s := t.Style(r)
			fmt.Printf("  %s %-22s fg %s bg %s (no contrast requirement)\n", sgr(s, s.BG)+" Sample "+reset, r, s.FG, s.BG)
		}
	}
}
