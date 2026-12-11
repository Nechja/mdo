package export

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
)

type cssVariable struct {
	name string
	role theme.Role
}

var cssVariables = append(proseVariables, codeVariables()...)

func codeVariables() []cssVariable {
	var out []cssVariable
	for _, c := range markdown.CodeClasses() {
		if c.Class != "" {
			out = append(out, cssVariable{"code-" + c.Class, c.Role})
		}
	}
	return out
}

func codeRules() string {
	var b strings.Builder
	for _, c := range markdown.CodeClasses() {
		if c.Class == "" {
			continue
		}
		fmt.Fprintf(&b, ".%s{color:var(--code-%s)", c.Class, c.Class)
		if c.Role == theme.CodeComment {
			b.WriteString(";font-style:italic")
		}
		if c.Role == theme.CodeHeading {
			b.WriteString(";font-weight:bold")
		}
		b.WriteString("}")
	}
	return b.String()
}

var proseVariables = []cssVariable{
	{"text", theme.Text},
	{"muted", theme.TextMuted},
	{"border", theme.Border},
	{"h1", theme.MDHeading1},
	{"h2", theme.MDHeading2},
	{"h3", theme.MDHeading3},
	{"h4", theme.MDHeading4},
	{"h5", theme.MDHeading5},
	{"h6", theme.MDHeading6},
	{"bold", theme.MDBold},
	{"italic", theme.MDItalic},
	{"strike", theme.MDStrikethrough},
	{"link", theme.MDLinkText},
	{"wikilink", theme.MDWikilink},
	{"broken", theme.MDWikilinkBroken},
	{"tag", theme.MDTag},
	{"footnote", theme.MDFootnote},
	{"inline-code", theme.MDInlineCode},
	{"quote", theme.MDBlockquote},
	{"quote-mark", theme.MDBlockquoteMarker},
	{"callout", theme.MDCallout},
	{"list-mark", theme.MDListMarker},
	{"task-done", theme.MDTaskChecked},
	{"task-done-text", theme.MDTaskCheckedText},
	{"table-head", theme.MDTableHeader},
	{"table-line", theme.MDTablePipe},
	{"rule", theme.MDHorizontalRule},
	{"code", theme.CodePlain},
}

type Look struct {
	Theme         *theme.Theme
	PrintFriendly bool
	Neutral       bool
	Paper         string
	PageNumbers   bool
}

const neutralID = "neutral"

var (
	neutralInk     = theme.MustHex("#1f1f1f")
	neutralMuted   = theme.MustHex("#5f6368")
	neutralLink    = theme.MustHex("#1a4fa0")
	neutralBroken  = theme.MustHex("#a33a3a")
	neutralLine    = theme.MustHex("#c8c8c8")
	neutralSurface = theme.MustHex("#f4f4f4")
	neutralMark    = theme.MustHex("#fff1a8")
)

func (l Look) id() string {
	if l.Neutral {
		return neutralID
	}
	return l.Theme.ID
}

func (l Look) neutralInk(role theme.Role) theme.Color {
	switch role {
	case theme.TextMuted, theme.MDBlockquote, theme.MDFootnote, theme.MDTaskCheckedText, theme.MDStrikethrough, theme.CodeComment, theme.MDTag:
		return neutralMuted
	case theme.MDLinkText, theme.MDWikilink:
		return neutralLink
	case theme.MDWikilinkBroken:
		return neutralBroken
	case theme.Border, theme.MDTablePipe, theme.MDHorizontalRule, theme.MDBlockquoteMarker, theme.MDCallout:
		return neutralLine
	}
	return neutralInk
}

const bodyPrintContrast = 10

var paper = theme.MustHex("#ffffff")

func (l Look) background() theme.Color {
	if l.PrintFriendly || l.Neutral {
		return paper
	}
	return l.Theme.Style(theme.EditorBG).BG
}

func (l Look) surface(role theme.Role) theme.Color {
	if l.Neutral && role == theme.MDHighlight {
		return neutralMark
	}
	if l.Neutral {
		return neutralSurface
	}
	bg := l.Theme.Style(role).BG
	if !bg.IsSet() {
		bg = l.Theme.Style(theme.MDCodeBlock).BG
	}
	if !bg.IsSet() {
		bg = l.Theme.Style(theme.CurrentLine).BG
	}
	if !bg.IsSet() {
		return l.background()
	}
	if !l.PrintFriendly {
		return bg
	}
	if bg.Luminance() < 0.5 {
		return paper.Mix(bg, 0.07)
	}
	return bg.Mix(paper, 0.55)
}

func (l Look) ink(role theme.Role, on theme.Color) theme.Color {
	if l.Neutral {
		return l.neutralInk(role)
	}
	fg := l.Theme.Style(role).FG
	if !fg.IsSet() {
		fg = l.Theme.Style(theme.Text).FG
	}
	if !l.PrintFriendly {
		return fg
	}
	want := l.Theme.MinContrast(theme.TierBody)
	if role == theme.Text || role == theme.MDBold {
		want = max(want, bodyPrintContrast)
	}
	return fg.WithContrast(want, on)
}

func (l Look) variables() string {
	var b strings.Builder
	bg := l.background()
	fmt.Fprintf(&b, "--bg:%s;", bg.Hex())
	fmt.Fprintf(&b, "--code-bg:%s;", l.surface(theme.MDCodeBlock).Hex())
	fmt.Fprintf(&b, "--inline-code-bg:%s;", l.surface(theme.MDInlineCode).Hex())
	fmt.Fprintf(&b, "--mark-bg:%s;", l.surface(theme.MDHighlight).Hex())
	fmt.Fprintf(&b, "--mark:%s;", l.ink(theme.MDHighlight, l.surface(theme.MDHighlight)).Hex())
	fmt.Fprintf(&b, "--row-bg:%s;", l.surface(theme.CurrentLine).Hex())
	for _, v := range cssVariables {
		on := bg
		if strings.HasPrefix(v.name, "code") {
			on = l.surface(theme.MDCodeBlock)
		}
		if v.name == "inline-code" {
			on = l.surface(theme.MDInlineCode)
		}
		fmt.Fprintf(&b, "--%s:%s;", v.name, l.ink(v.role, on).Hex())
	}
	return b.String()
}

const (
	stripeVisible = 1.5
	stripeLegible = 2.2
)

type stripe struct {
	fill     string
	hairline string
}

func (l Look) stripes() []stripe {
	if l.Neutral {
		return nil
	}
	bg := l.background()
	out := make([]stripe, len(l.Theme.Stripes()))
	for i, c := range l.Theme.Stripes() {
		out[i].fill = c.Hex()
		if theme.Contrast(c, bg) < stripeVisible {
			out[i].hairline = c.WithContrast(stripeLegible, bg).Hex()
		}
	}
	return out
}

func (s stripe) style() string {
	if s.hairline == "" {
		return "background:" + s.fill
	}
	return "background:" + s.fill + ";box-shadow:inset 0 1px 0 " + s.hairline + ",inset 0 -1px 0 " + s.hairline
}

func (l Look) gradient() string {
	stripes := l.Theme.Stripes()
	if len(stripes) == 0 || l.Neutral {
		return "var(--border)"
	}
	bg := l.background()
	stops := make([]string, 0, len(stripes))
	for i, c := range stripes {
		from, to := 100*float64(i)/float64(len(stripes)), 100*float64(i+1)/float64(len(stripes))
		stops = append(stops, fmt.Sprintf("%s %.2f%% %.2f%%", c.WithContrast(stripeLegible, bg).Hex(), from, to))
	}
	return "linear-gradient(90deg," + strings.Join(stops, ",") + ")"
}

const baseCSS = `*{box-sizing:border-box}
html{background:var(--bg);color-scheme:%[1]s}
body{margin:0;background:var(--bg);color:var(--text);font:16px/1.65 system-ui,-apple-system,"Segoe UI",Roboto,"Noto Sans","Helvetica Neue",sans-serif;-webkit-print-color-adjust:exact;print-color-adjust:exact;overflow-wrap:break-word}
.stripes{display:flex;height:10px;box-shadow:0 1px 0 var(--border)}
.stripes span{flex:1}
main{max-width:46rem;margin:0 auto;padding:2.5rem 1.5rem 4rem}
.doc-title{margin:0 0 1.5rem;color:var(--muted);font-size:.85rem;letter-spacing:.08em;text-transform:uppercase}
.doc-title+.doc-meta{margin-top:-1.1rem}
.doc-meta{margin:0 0 1.5rem;color:var(--muted);font-size:.9rem}
.toc{margin:0 0 2rem;padding:.8em 1.1em;border:1px solid var(--border);border-radius:8px;background:var(--row-bg)}
.toc-title{margin:0 0 .3em;color:var(--muted);font-size:.8rem;font-weight:700;letter-spacing:.08em;text-transform:uppercase}
.toc ul{list-style:none;margin:0;padding:0}
.toc li{margin:.1em 0}
.toc a{text-decoration:none}
.toc-2{padding-left:1.2em}.toc-3{padding-left:2.4em}.toc-4{padding-left:3.6em}.toc-5{padding-left:4.8em}.toc-6{padding-left:6em}
h1,h2,h3,h4,h5,h6{line-height:1.25;margin:2em 0 .6em}
h1{color:var(--h1);font-size:2.1rem;margin-top:0;padding-bottom:.35em;border-bottom:3px solid var(--border);border-image:%[2]s 1}
h2{color:var(--h2);font-size:1.55rem;padding-bottom:.25em;border-bottom:1px solid var(--border)}
h3{color:var(--h3);font-size:1.25rem}
h4{color:var(--h4);font-size:1.08rem}
h5{color:var(--h5);font-size:1rem}
h6{color:var(--h6);font-size:.9rem;letter-spacing:.04em;text-transform:uppercase}
p{margin:0 0 1em}
strong{color:var(--bold)}
em{color:var(--italic)}
strong em,em strong{color:var(--bold)}
h1 strong,h2 strong,h3 strong,h4 strong,h5 strong,h6 strong,h1 em,h2 em,h3 em,h4 em,h5 em,h6 em,a strong,a em{color:inherit}
del{color:var(--strike)}
mark{background:var(--mark-bg);color:var(--mark);padding:0 .2em;border-radius:3px}
a{color:var(--link);text-decoration-thickness:1px;text-underline-offset:2px}
a.wikilink{color:var(--wikilink);text-decoration-style:dotted}
.wikilink.broken{color:var(--broken);text-decoration:underline dashed;text-underline-offset:2px}
.tag{color:var(--tag);font-size:.9em}
math[display=block]{margin:.8em 0;overflow-x:auto;overflow-y:hidden}
.tex-unknown{color:#c0392b}
code,pre{font-family:ui-monospace,"SF Mono","JetBrains Mono","Cascadia Code",Menlo,Consolas,"DejaVu Sans Mono",monospace}
code{font-size:.9em}
:not(pre)>code{color:var(--inline-code);background:var(--inline-code-bg);padding:.12em .35em;border-radius:4px}
pre.code{position:relative;margin:0 0 1.2em;padding:1em 1.1em;background:var(--code-bg);color:var(--code);border:1px solid var(--border);border-radius:8px;overflow-x:auto;line-height:1.5;tab-size:4}
pre.code[data-lang]::before{content:attr(data-lang);position:absolute;top:.35em;right:.7em;color:var(--muted);font-size:.7rem;letter-spacing:.06em;text-transform:uppercase}
%[3]s
blockquote{margin:0 0 1.2em;padding:.1em 0 .1em 1.1em;border-left:4px solid var(--quote-mark);color:var(--quote)}
blockquote>:last-child,.callout>:last-child,li>:last-child{margin-bottom:0}
.callout{margin:0 0 1.2em;padding:.8em 1.1em;border:1px solid var(--border);border-left:4px solid var(--callout);border-radius:0 8px 8px 0;background:var(--row-bg)}
.callout-title{margin:0 0 .4em;color:var(--callout);font-weight:700}
ul,ol{margin:0 0 1em;padding-left:1.6em}
li{margin:.2em 0}
.loose>li{margin:0}
.loose>li+li{margin-top:1em}
li::marker{color:var(--list-mark)}
li.task{list-style:none;position:relative}
li.task>input{position:absolute;left:-1.45em;top:.42em;margin:0;accent-color:var(--task-done)}
li.task.done>.task-text{color:var(--task-done-text);text-decoration:line-through}
.table-wrap{overflow-x:auto;margin:0 0 1.2em}
table{border-collapse:collapse;font-variant-numeric:tabular-nums}
th,td{padding:.4em .9em;border:1px solid var(--table-line);text-align:left}
th{color:var(--table-head);background:var(--row-bg)}
td.computed{font-weight:600}
.al{text-align:left}.ac{text-align:center}.ar{text-align:right}
hr{border:0;height:2px;margin:2.2em 0;background:var(--rule)}
figure.pixels{margin:0 0 1.2em}
figure.diagram{margin:0 0 1.2em;overflow-x:auto}
figure.diagram svg{max-width:100%%;height:auto}
figure.pixels img,img.pixels{image-rendering:pixelated;image-rendering:crisp-edges;max-width:100%%;height:auto;border:1px solid var(--border);border-radius:4px}
img{max-width:100%%}
sup.fn{line-height:0}
sup.fn a{color:var(--footnote);text-decoration:none;padding-left:.1em}
.footnotes{margin-top:3em;padding-top:1em;border-top:1px solid var(--border);color:var(--muted);font-size:.9rem}
.footnotes a.back{text-decoration:none;margin-left:.4em;color:var(--footnote)}
.page-break{height:0;margin:3em 0;border-top:1px dashed var(--border)}
.title-page{padding:30vh 0 4rem;text-align:center}
.cover-title{margin:0 0 .6em;color:var(--h1);font-size:2.6rem;font-weight:700;line-height:1.2}
.cover-meta{color:var(--muted)}
@media print{li.task>input{appearance:none;-webkit-appearance:none;width:.85em;height:.85em;border:1.5px solid #000;border-radius:2px;background:#fff;opacity:1}li.task>input:checked{background:#000;box-shadow:inset 0 0 0 2px #fff}li.task.done>.task-text{color:var(--text)}.page-break{margin:0;border:0;break-before:page}main{max-width:none;padding:1.5rem 0}pre.code{white-space:pre-wrap;overflow:visible}h1,h2,h3,h4,h5,h6{break-after:avoid}pre:not(.long),table:not(.long),blockquote,.callout,figure,.toc,li,tr{break-inside:avoid}p{orphans:3;widows:3}a{text-decoration-thickness:auto}}
`

func (l Look) CSS() string {
	scheme := "light"
	if l.Theme.Dark && !l.PrintFriendly && !l.Neutral {
		scheme = "dark"
	}
	css := ":root{" + l.variables() + "}\n" + fmt.Sprintf(baseCSS, scheme, l.gradient(), codeRules())
	if l.Paper != "" {
		css += "@page{size:" + l.Paper + "}\n"
	}
	css += figureCSS
	if l.PageNumbers {
		css += pageNumberCSS
	}
	return css
}

const (
	figureCSS       = "figure.numbered{margin:0 0 1.2em;text-align:center}figure.numbered figcaption{margin-top:.4em;color:var(--muted);font-size:.9rem}.figure-number{font-weight:700}\n"
	pageNumberCSS   = "@page{@bottom-center{content:counter(page);font:10pt sans-serif;color:#5f6368}}\n"
	coverUnnumbered = "@page:first{@bottom-center{content:none}}\n"
)
