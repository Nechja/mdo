package slide

import (
	"html"
	"regexp"
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
)

func (w *htmlWriter) quote(b Block, attr string) {
	if b.Callout == "" {
		w.printf("<blockquote class=\"quote\"%s>\n", attr)
	} else {
		tone := calloutToneOf(b.Callout)
		w.printf("<blockquote class=\"callout callout-%s tone-%s\"%s>\n", esc(b.Callout), tone.name, attr)
		w.printf("<p class=\"callout-title\"><svg viewBox=\"0 0 16 16\" aria-hidden=\"true\">%s</svg><span>%s</span></p>\n", tone.icon, w.inline(b.Text))
	}
	for _, para := range b.Paras {
		w.printf("<p>%s</p>\n", w.inline(para))
	}
	w.b.WriteString("</blockquote>\n")
}

func (w *htmlWriter) style(d *Deck) {
	stripes := w.th.Stripes()
	stops := make([]string, len(stripes))
	for i, c := range stripes {
		stops[i] = c.Hex()
	}
	hard := hardStops(stripes)
	if len(stops) < 2 {
		stops = []string{w.fg(theme.MDHeading1), w.fg(theme.MDHeading2)}
		hard = strings.Join(stops, ",")
	}
	codeBG := w.th.Style(theme.MDCodeBlock).BG
	if !codeBG.IsSet() {
		codeBG = w.th.Style(theme.EditorBG).BG.Mix(w.th.Style(theme.Text).FG, 0.08)
	}
	w.printf("<style>\n:root{%s--code-bg:%s;--code-fg:%s;--inline:%s;--mark:%s;--warn:%s;--danger:%s;\n--gradient:linear-gradient(90deg,%s);--flag:linear-gradient(180deg,%s);--flag-x:linear-gradient(90deg,%s)}\n",
		w.paletteVars(Resolve(w.th, Style{})), codeBG.Hex(), w.fg(theme.CodePlain), w.fg(theme.MDInlineCode),
		w.th.Style(theme.MDHighlight).BG.Hex(), w.fg(theme.GutterWarning), w.fg(theme.GutterError), strings.Join(stops, ","), hard, hard)
	w.slideRules(d)
	for _, c := range markdown.CodeClasses() {
		if c.Class == "" {
			continue
		}
		w.printf("pre .%s{color:%s}\n", c.Class, w.fg(c.Role))
	}
	w.b.WriteString(htmlStyle)
	w.b.WriteString(printStyle())
	w.b.WriteString("</style>\n")
}

func (w *htmlWriter) fg(r theme.Role) string {
	return w.th.On(r, theme.EditorBG).FG.Hex()
}

const htmlStyle = `*{box-sizing:border-box}
html,body{margin:0;height:100%;background:var(--bg);color:var(--fg);font-family:ui-monospace,"JetBrains Mono","Cascadia Code",Menlo,Consolas,monospace}
.slide{display:none;position:fixed;inset:0;padding:7vh 8vw 9vh;font-size:clamp(16px,2.4vw,34px);line-height:1.45;overflow:hidden auto;background:var(--paper,var(--bg));color:var(--fg)}
.slide.current,.slide.leaving{display:flex;flex-direction:column;justify-content:center}
.slide.current{z-index:2}.slide.leaving{z-index:1}
.content{position:relative;z-index:2;max-width:60em;width:100%;margin:0 auto}
h1{color:var(--h1);font-size:2.2em;line-height:1.1;margin:0 0 .5em;letter-spacing:.02em}
h2{color:var(--h2);font-size:1.5em;line-height:1.2;margin:0 0 .6em;padding-bottom:.2em;border-bottom:.12em solid var(--border);display:inline-block}
h3{color:var(--h3);font-size:1.15em;margin:.6em 0 .4em}
h4,h5,h6{color:var(--h3);margin:.5em 0 .3em}
p{margin:.5em 0}
a{color:var(--link)}
strong{color:var(--h1)}
.center{text-align:center}.right{text-align:right}
ul.center,ol.center{display:table;margin-left:auto;margin-right:auto;text-align:left}
ul,ol{margin:.4em 0;padding-left:1.4em}
li{margin:.25em 0}
li::marker{color:var(--accent)}
li.task{list-style:none;margin-left:-1.3em}
li.done{color:var(--muted)}
.box{color:var(--h2)}
code{color:var(--inline);background:var(--code-bg);padding:.05em .3em;border-radius:.2em}
pre{position:relative;background:var(--code-bg);color:var(--code-fg);padding:1em 1.2em;border-radius:.5em;overflow:auto;font-size:.8em;line-height:1.45;margin:.6em 0;box-shadow:0 .4em 1.2em rgba(0,0,0,.18)}
pre code{background:none;padding:0;color:inherit}
pre .lang{position:absolute;top:.3em;right:.8em;color:var(--muted);font-style:italic;font-size:.8em}
pre .line{display:inline-block;min-width:100%;padding:0 .5em;margin:0 -.5em;border-radius:.2em;transition:opacity .3s,background-color .3s}
pre.focus .line{opacity:.32}
pre.focus .line.on{opacity:1;background:color-mix(in srgb,var(--accent) 20%,transparent);box-shadow:inset .18em 0 var(--accent)}
blockquote{margin:.6em 0;padding:.2em 0 .2em 1em;border-left:.3em solid var(--quote);color:var(--muted);font-style:italic}
blockquote.callout{--c:var(--note);color:var(--fg);font-style:normal;border-left:.22em solid var(--c);background:color-mix(in srgb,var(--c) 13%,transparent);border-radius:.15em .5em .5em .15em;padding:.55em 1.1em .65em}
.callout.tone-tip{--c:var(--tip)}.callout.tone-important{--c:var(--important)}.callout.tone-warning{--c:var(--warning)}.callout.tone-caution{--c:var(--caution)}
.callout-title{display:flex;align-items:center;gap:.5em;font-weight:bold;color:var(--c);margin:0 0 .2em}
.callout-title svg{width:1.1em;height:1.1em;flex:none;fill:none;stroke:currentColor;stroke-width:1.5;stroke-linecap:round;stroke-linejoin:round}
.callout p:last-child{margin-bottom:0}
table{border-collapse:collapse;margin:.6em 0;font-size:.9em}
table.center{margin-left:auto;margin-right:auto}
th,td{border:1px solid var(--border);padding:.3em .8em}
th{color:var(--h3)}
hr{border:0;border-top:1px solid var(--border);margin:1em 0}
mark{background:var(--mark);color:inherit}
figure{margin:.6em 0}
figure.center{text-align:center}
figure img{max-width:100%;max-height:60vh;width:auto;height:auto;object-fit:contain;min-width:min(4em,100%);min-height:4em;image-rendering:pixelated}
.pictures{display:flex;flex-wrap:wrap;gap:1em;align-items:center;margin:.6em 0}
.pictures.center{justify-content:center}.pictures.right{justify-content:flex-end}
.pictures figure{flex:1 1 12em;margin:0;text-align:center}
.pictures figure img{max-height:45vh}
figure.art img{image-rendering:pixelated;image-rendering:crisp-edges}
figcaption{color:var(--muted);font-size:.7em;font-style:italic}
.art figcaption{display:none}
.math{color:var(--h3)}
.tex-unknown{color:#c0392b}
.tag,.wiki{color:var(--link)}
.footnotes{margin-top:1.5em;padding-top:.5em;border-top:1px solid var(--border);color:var(--muted);font-size:.65em;max-width:30em}
.layout-title .content,.layout-center .content{text-align:center}
.layout-title h1{font-size:3.2em;display:inline-block;background:var(--title);-webkit-background-clip:text;background-clip:text;color:transparent}
.layout-title h2{border:0;color:var(--fg)}
.layout-title p{color:var(--muted)}
.band{height:1.2em;max-width:22em;margin:.8em auto 1em;background:var(--flag);border-radius:.15em}
.byline{color:var(--muted);font-size:.8em}
.layout-code .content{max-width:none}
.columns{display:grid;grid-template-columns:repeat(var(--cols,2),minmax(0,1fr));gap:2.2em;align-items:center}
.columns.many{align-items:start;gap:1.6em;font-size:.86em}
.column{min-width:0}
.column>:first-child{margin-top:0}
.slide>header{position:fixed;left:2.2%;top:2.6%;color:var(--muted);font-size:.5em;letter-spacing:.12em;text-transform:uppercase;z-index:3}
footer{position:fixed;left:2.2%;right:2.2%;bottom:2%;display:flex;justify-content:space-between;color:var(--muted);font-size:.5em;z-index:3}
footer .page{font-variant-numeric:tabular-nums;letter-spacing:.06em}
.band-strip,.sash{position:absolute;pointer-events:none;z-index:1}
.band-strip.top{top:0;left:0;right:0;height:3.4%}
.band-strip.bottom{bottom:0;left:0;right:0;height:3.4%}
.band-strip.left{top:0;bottom:0;left:0;width:1.5%}
.band-strip.right{top:0;bottom:0;right:0;width:1.5%}
.band-strip.side{top:0;bottom:0;left:0;width:25%}
section.slide.band-side{padding-left:calc(25% + 5%);padding-right:6%}
section.slide.band-side>header,section.slide.band-side>footer{left:calc(25% + 2.2%)}
section.slide.band-left>header,section.slide.band-left>footer{left:3.4%}
section.slide.band-right>footer{right:3.4%}
section.slide.band-top>header{top:5.4%}
section.slide.band-bottom>footer{bottom:4.6%}
.sash{right:0;bottom:0;width:38%;height:62%;overflow:hidden}
.sash i{position:absolute;left:-20%;top:58%;width:160%;height:17%;transform:rotate(-38deg);box-shadow:0 0 1.4em rgba(0,0,0,.18)}
.banner{position:relative;z-index:0;color:var(--banner-ink);padding:.5em 0 .55em;margin:0 0 1.2em}
.banner::before{content:"";position:absolute;top:0;bottom:0;left:-100vmax;right:-100vmax;background:var(--banner);z-index:-1}
.banner::after{content:"";position:absolute;left:var(--fx,-100vmax);width:var(--fw,calc(100% + 200vmax));bottom:-.32em;height:.32em;background:var(--banner-flag)}
.slide .banner>h1,.slide .banner>h2,.slide .banner>h3,.slide .banner>h4{color:var(--banner-ink);-webkit-text-fill-color:var(--banner-ink);background:none;margin:0;border:0;padding:0;display:block}
.spotlight .content,.lead .content{text-align:center}
.spotlight ul,.spotlight ol,.lead ul,.lead ol{display:table;margin-left:auto;margin-right:auto;text-align:left}
.spotlight h1{font-size:2.8em}
.section-bar{width:5em;height:.7em;background:var(--flag);border-radius:.12em;margin:0 0 .7em}
.layout-section .content{max-width:none}
.layout-section .content>h1,.layout-section .content>h2{font-size:3.1em;line-height:1.05;border:0;display:block;margin:0 0 .35em;color:var(--h1)}
.layout-section .content>:not(h1):not(h2):not(.section-bar):not(.banner){color:var(--muted)}
.layout-statement .content,.layout-number .content,.layout-quote .content{text-align:center}
.hero>*{font-size:2.4em;line-height:1.15;margin:0 auto .35em;border:0;padding:0;display:block;color:var(--h1);text-wrap:balance;max-width:20em}
.hero>p{color:var(--fg)}
.layout-number .hero>*{font-size:6.2em;line-height:1;font-weight:800;letter-spacing:-.04em;color:var(--accent);margin-bottom:.12em}
.rest{color:var(--muted);margin-top:.6em}
.rest ul,.rest ol{display:table;margin-left:auto;margin-right:auto;text-align:left}
.pull{margin:0 auto;max-width:32em;text-align:left;position:relative}
.pull .mark{display:block;height:.42em;font-size:6em;line-height:.85;color:var(--accent);font-family:Georgia,"Times New Roman",serif;font-style:normal}
.pull blockquote{border:0;padding:0;margin:0;color:var(--fg);font-size:1.45em;line-height:1.35;font-style:italic;text-wrap:balance}
.pull .attribution{margin-top:1em;text-align:right;color:var(--muted);font-size:.85em;font-style:normal}
.media{position:absolute;top:0;bottom:0;width:46%;overflow:hidden;display:flex;align-items:center;justify-content:center;z-index:0;background:color-mix(in srgb,var(--fg) 6%,transparent)}
.layout-image-left .media{left:0}.layout-image-right .media{right:0}
section.slide.layout-image-left>header,section.slide.layout-image-left>footer{left:calc(46% + 2.2%)}
section.slide.layout-image-right>footer{right:calc(46% + 2.2%)}
section.slide.layout-image-left{padding-left:calc(46% + 5%);padding-right:6%}
section.slide.layout-image-right{padding-right:calc(46% + 5%);padding-left:6%}
.slide .media figure{margin:0;width:100%;height:100%}
.slide .media figure img{width:100%;height:100%;max-width:none;max-height:none;object-fit:cover}
.slide .media figure.art{display:flex;align-items:center;justify-content:center;padding:8%}
.slide .media figure.art img{object-fit:contain}
.slide .media figcaption{display:none}
.slide .media .pictures{width:100%;height:100%;margin:0;gap:0;flex-wrap:nowrap}
.slide .media .pictures figure{height:100%}
.layout-bleed .media{left:0;right:0;width:auto}
section.slide.layout-bleed>header{color:var(--fg);background:color-mix(in srgb,var(--bg) 82%,transparent);padding:.35em .8em;border-radius:.35em}
section.slide.layout-bleed{justify-content:flex-end;padding:0}
.layout-bleed .content{max-width:none;margin:0;padding:.9em 8% 1.6em;background:color-mix(in srgb,var(--bg) 90%,transparent);box-shadow:0 -.3em 1.2em rgba(0,0,0,.2)}
.layout-bleed .content>:first-child{margin-top:0}
.layout-bleed .content.bare{display:none}
.cards{display:grid;grid-template-columns:repeat(var(--cols,3),minmax(0,1fr));gap:.9em;margin-top:.6em;align-items:stretch}
.card{background:color-mix(in srgb,var(--c) 14%,var(--bg));border-radius:.7em;padding:.75em 1em .85em;border-top:.32em solid var(--c);font-size:.8em;box-shadow:0 .25em .9em rgba(0,0,0,.12)}
.card>:first-child{margin-top:0}.card>:last-child{margin-bottom:0}
.card h3{margin:0 0 .35em;color:var(--fg)}
.card>ul,.card>ol{list-style:none;padding:0}
[data-step].pending{visibility:hidden}
figure[style*="--w"] img{width:var(--w);max-width:var(--w)}
figure.diagram{--text:var(--fg);--row-bg:color-mix(in srgb,var(--fg) 5%,transparent);--mark-bg:var(--mark);--callout:var(--note);margin:.6em auto;text-align:center}
figure.diagram svg{width:min(100%,48em);max-height:62vh;height:auto}
#progress{position:fixed;left:0;bottom:0;height:.5vh;width:0;background:var(--gradient);background-size:100vw 100%;transition:width .2s;z-index:5}
.mdo-panel{position:fixed;z-index:6;background:var(--bg);color:var(--fg);border:1px solid var(--border);border-radius:.4em;font-size:max(14px,1.8vh);line-height:1.45;box-shadow:0 .3em 1.4em rgba(0,0,0,.35)}
.mdo-panel[hidden]{display:none}
#mdo-notes{left:2vw;right:2vw;bottom:2vh;max-height:35vh;overflow:auto;padding:.8em 1.2em;white-space:pre-wrap}
#mdo-keys{left:50%;top:50%;transform:translate(-50%,-50%);padding:1em 1.6em}
#mdo-keys h2{margin:0 0 .5em;font-size:1.2em;color:var(--h2)}
#mdo-keys td{padding:.15em .8em .15em 0;border:0;text-align:left}
#mdo-keys kbd{font:inherit;font-weight:bold;color:var(--accent)}
.slide.enter{animation-duration:var(--dur,.55s)!important;animation-timing-function:var(--ease,cubic-bezier(.2,.7,.2,1))!important;animation-fill-mode:both}
.slide[class*=leave-]{animation-duration:var(--dur,.55s)!important;animation-timing-function:var(--ease,cubic-bezier(.2,.7,.2,1))!important;animation-fill-mode:both}
.slide.enter[data-transition=fade]{animation-name:mdo-fade}
.slide.enter[data-transition=wipe]{animation-name:mdo-wipe}
.back .slide.enter[data-transition=wipe]{animation-name:mdo-wipe-back}
.slide.enter[data-transition=slide-left]{animation-name:mdo-push}
.back .slide.enter[data-transition=slide-left]{animation-name:mdo-push-back}
.slide.leave-slide-left{animation-name:mdo-push-out}
.back .slide.leave-slide-left{animation-name:mdo-push-out-back}
.slide.enter[data-transition=slide-right]{animation-name:mdo-push-back}
.back .slide.enter[data-transition=slide-right]{animation-name:mdo-push}
.slide.leave-slide-right{animation-name:mdo-push-out-back}
.back .slide.leave-slide-right{animation-name:mdo-push-out}
.slide.enter[data-transition=slide-up]{animation-name:mdo-up}
.back .slide.enter[data-transition=slide-up]{animation-name:mdo-down}
.slide.leave-slide-up{animation-name:mdo-up-out}
.back .slide.leave-slide-up{animation-name:mdo-down-out}
.slide.enter[data-transition=dissolve]{animation-name:mdo-dissolve}
.slide.enter[data-transition=zoom]{animation-name:mdo-zoom}
.slide.enter[data-transition=typewriter]{animation-name:mdo-type;animation-timing-function:steps(28,end)!important}
.slide.enter[data-transition=matrix]{animation-name:mdo-matrix}
.slide.enter[data-transition=hack]{animation-name:mdo-hack;animation-timing-function:steps(16,end)!important}
.slide.enter[data-transition=glitch]{animation-name:mdo-glitch;animation-timing-function:steps(10,end)!important}
.slide[data-build=fade] .rev{animation:mdo-fade .35s ease-out both}
.slide[data-build=slide] .rev{animation:mdo-rise .35s cubic-bezier(.2,.7,.2,1) both}
@keyframes mdo-fade{from{opacity:0}to{opacity:1}}
@keyframes mdo-wipe{from{clip-path:inset(0 100% 0 0)}to{clip-path:inset(0 0 0 0)}}
@keyframes mdo-wipe-back{from{clip-path:inset(0 0 0 100%)}to{clip-path:inset(0 0 0 0)}}
@keyframes mdo-push{from{transform:translateX(100%)}to{transform:none}}
@keyframes mdo-push-back{from{transform:translateX(-100%)}to{transform:none}}
@keyframes mdo-push-out{from{transform:none}to{transform:translateX(-100%)}}
@keyframes mdo-push-out-back{from{transform:none}to{transform:translateX(100%)}}
@keyframes mdo-up{from{transform:translateY(100%)}to{transform:none}}
@keyframes mdo-down{from{transform:translateY(-100%)}to{transform:none}}
@keyframes mdo-up-out{from{transform:none}to{transform:translateY(-100%)}}
@keyframes mdo-down-out{from{transform:none}to{transform:translateY(100%)}}
@keyframes mdo-dissolve{from{opacity:0;filter:blur(6px) contrast(1.6)}to{opacity:1;filter:none}}
@keyframes mdo-zoom{from{clip-path:circle(0% at 50% 50%)}to{clip-path:circle(75% at 50% 50%)}}
@keyframes mdo-type{from{clip-path:inset(0 100% 0 0)}to{clip-path:inset(0 0 0 0)}}
@keyframes mdo-matrix{0%{clip-path:inset(0 0 100% 0);filter:hue-rotate(90deg) saturate(3) brightness(1.4)}70%{filter:hue-rotate(40deg) saturate(2)}100%{clip-path:inset(0 0 0 0);filter:none}}
@keyframes mdo-hack{0%{clip-path:inset(0 100% 0 0);filter:hue-rotate(120deg) saturate(3)}60%{filter:hue-rotate(60deg) saturate(2)}100%{clip-path:inset(0 0 0 0);filter:none}}
@keyframes mdo-glitch{0%{opacity:0;transform:translate(-2%,0);filter:drop-shadow(4px 0 #ff2bd6) drop-shadow(-4px 0 #00e5ff)}20%{opacity:1;transform:translate(2%,1%);clip-path:inset(10% 0 60% 0)}40%{transform:translate(-1%,-1%);clip-path:inset(50% 0 20% 0)}60%{transform:translate(1%,0);clip-path:inset(0 0 0 0);filter:drop-shadow(2px 0 #ff2bd6) drop-shadow(-2px 0 #00e5ff)}100%{transform:none;filter:none}}
@keyframes mdo-rise{from{opacity:0;transform:translateX(-1.2em)}to{opacity:1;transform:none}}
@media (prefers-reduced-motion:reduce){.slide{animation:none!important}.slide .rev{animation:none!important}pre .line,#progress{transition:none}}
@page{size:13.333in 7.5in;margin:0}
`

var printRules = [][2]string{
	{".slide", "display:flex!important;flex-direction:column;justify-content:center;position:relative;inset:auto;width:13.333in;height:7.5in;padding:.45in 1.07in .68in;font-size:30px;overflow:hidden;break-after:page;page-break-after:always;break-inside:avoid;animation:none!important;clip-path:none;transform:none"},
	{".slide:last-of-type", "break-after:auto;page-break-after:auto"},
	{".slide footer", "position:absolute;left:2.2%;right:2.2%;bottom:2%"},
	{".slide>header", "position:absolute"},
	{"figure img", "max-height:4.5in"},
	{"#progress", "display:none"},
	{".mdo-panel", "display:none!important"},
	{"[data-step].pending", "visibility:visible"},
	{"pre .line", "opacity:1!important;transition:none"},
	{"pre .line.mark", "background:color-mix(in srgb,var(--accent) 20%,transparent);box-shadow:inset .18em 0 var(--accent)"},
}

func printStyle() string {
	var media, class strings.Builder
	for _, r := range printRules {
		media.WriteString(r[0] + "{" + r[1] + "}")
		class.WriteString(".printing " + r[0] + "{" + r[1] + "}")
	}
	return "@media print{html,body{-webkit-print-color-adjust:exact;print-color-adjust:exact}" + media.String() + "}\n" + class.String() + "\n"
}

func Printing(page string) string {
	return strings.Replace(page, `<html lang="en">`, `<html lang="en" class="printing">`, 1)
}

const htmlScript = `<script>
(function(){
var slides=[].slice.call(document.querySelectorAll('.slide')),index=0,step=0,ready=false,root=document.documentElement;
var still=window.matchMedia?window.matchMedia('(prefers-reduced-motion: reduce)'):{matches:false};
function steps(i){return +slides[i].dataset.steps||1}
function marks(el,s){[].forEach.call(el.querySelectorAll('pre[data-marks]'),function(pre){
var r=pre.dataset.marks.split('-'),at=Math.max(+r[0],Math.min(+r[1],s)),any=false;
[].forEach.call(pre.querySelectorAll('.line'),function(l){var on=(' '+(l.dataset.on||'')+' ').indexOf(' '+at+' ')>=0;l.classList.toggle('on',on);any=any||on});
pre.classList.toggle('focus',any)})}
function show(i,s){
var was=index;
index=Math.max(0,Math.min(slides.length-1,i));step=Math.max(0,Math.min(steps(index)-1,s));
var cur=slides[index],moved=ready&&index!==was,t=cur.dataset.transition;
slides.forEach(function(el,n){el.classList.remove('enter','leaving','leave-slide-left','leave-slide-right','leave-slide-up');el.classList.toggle('current',n===index)});
if(moved&&t&&t!=='none'&&!still.matches&&!root.classList.contains('printing')){
root.classList.toggle('back',index<was);slides[was].classList.add('leaving');if(t.indexOf('slide-')===0)slides[was].classList.add('leave-'+t);
void cur.offsetWidth;cur.classList.add('enter')}
[].forEach.call(cur.querySelectorAll('[data-step]'),function(el){var was=el.classList.contains('pending');el.classList.toggle('pending',+el.dataset.step>step);el.classList.toggle('rev',was&&!moved&&+el.dataset.step===step&&!still.matches)});
marks(cur,step);
if(!root.classList.contains('printing')){fitOne(cur);flags(cur)}
document.getElementById('progress').style.width=((index+(step+1)/steps(index))/slides.length*100)+'%';
if(location.hash!=='#'+(index+1))history.replaceState(null,'','#'+(index+1));
if(ready)showNotes();
ready=true;
}
slides.forEach(function(el){el.addEventListener('animationend',function(e){if(e.target!==el||!el.classList.contains('current'))return;
el.classList.remove('enter');slides.forEach(function(o){o.classList.remove('leaving','leave-slide-left','leave-slide-right','leave-slide-up')})})});
function next(){if(step<steps(index)-1)show(index,step+1);else show(index+1,0)}
function prev(){if(step>0)show(index,step-1);else if(index>0)show(index-1,steps(index-1)-1)}
function panel(id,html){var el=document.createElement('div');el.id=id;el.className='mdo-panel';el.hidden=true;el.innerHTML=html;document.body.appendChild(el);return el}
var notes=panel('mdo-notes',''),keys=panel('mdo-keys','<h2>Keys</h2><table>'+[
['F','full screen'],['&rarr; Space Enter PgDn','next step or slide'],['&larr; Backspace PgUp','previous'],['Home / End','first / last slide'],
['N','speaker notes'],['?','this help'],['Click','next, or previous on the left quarter'],['Esc','close this']
].map(function(k){return '<tr><td><kbd>'+k[0]+'</kbd></td><td>'+k[1]+'</td></tr>'}).join('')+'</table>');
function noteText(){var a=slides[index].querySelector('aside.notes');return a?a.textContent:'No speaker notes on this slide.'}
function showNotes(){if(!notes.hidden)notes.textContent='Notes for slide '+(index+1)+': '+noteText()}
document.addEventListener('keydown',function(e){
if(e.ctrlKey||e.metaKey||e.altKey)return;
switch(e.key){
case'ArrowRight':case' ':case'Enter':case'PageDown':next();break;
case'ArrowLeft':case'Backspace':case'PageUp':prev();break;
case'Home':show(0,0);break;
case'End':show(slides.length-1,0);break;
case'f':case'F':if(document.documentElement.requestFullscreen)document.documentElement.requestFullscreen();break;
case'n':case'N':notes.hidden=!notes.hidden;showNotes();break;
case'?':keys.hidden=!keys.hidden;break;
case'Escape':if(keys.hidden&&notes.hidden)return;keys.hidden=true;notes.hidden=true;break;
default:return}
e.preventDefault()});
document.addEventListener('click',function(e){if(e.target.closest('a')||e.target.closest('#mdo-notes'))return;if(!keys.hidden){keys.hidden=true;return}if(e.clientX<window.innerWidth/4)prev();else next()});
window.addEventListener('hashchange',function(){var n=parseInt(location.hash.slice(1),10);if(n&&n-1!==index)show(n-1,0)});
function fitOne(el){var c=el.querySelector('.content');if(!c)return;c.style.zoom='';
var cs=getComputedStyle(el),room=el.clientHeight-parseFloat(cs.paddingTop)-parseFloat(cs.paddingBottom);
for(var i=0;i<6;i++){var h=c.getBoundingClientRect().height;if(h<=room+1)break;c.style.zoom=(parseFloat(c.style.zoom)||1)*room/h*0.98}}
function flags(el){var c=el.querySelector('.content'),z=c&&parseFloat(c.style.zoom)||1,box=el.getBoundingClientRect();
[].forEach.call(el.querySelectorAll('.banner'),function(b){var r=b.getBoundingClientRect();b.style.setProperty('--fx',((box.left-r.left)/z)+'px');b.style.setProperty('--fw',(box.width/z)+'px')})}
function fit(){slides.forEach(function(el){fitOne(el);flags(el)})}
var printing=root.classList.contains('printing');
window.addEventListener('resize',function(){if(!root.classList.contains('printing')){fitOne(slides[index]);flags(slides[index])}});
window.addEventListener('beforeprint',function(){root.classList.add('printing');fit()});
window.addEventListener('afterprint',function(){if(!printing){root.classList.remove('printing');slides.forEach(function(el){var c=el.querySelector('.content');if(c)c.style.zoom=''});fitOne(slides[index]);flags(slides[index])}});
show((parseInt(location.hash.slice(1),10)||1)-1,0);
if(printing)fit();
})();
</script>
`

var imgSource = regexp.MustCompile(`<img src="([^"]*)"`)

func ExportHTML(d *Deck, th *theme.Theme, title string, embed ...func(src string) (string, bool)) string {
	page := exportHTML(d, th, title)
	if len(embed) == 0 || embed[0] == nil {
		return page
	}
	return imgSource.ReplaceAllStringFunc(page, func(m string) string {
		src := html.UnescapeString(imgSource.FindStringSubmatch(m)[1])
		if strings.HasPrefix(src, "data:") {
			return m
		}
		if uri, ok := embed[0](src); ok {
			return `<img src="` + uri + `"`
		}
		return m
	})
}

func exportHTML(d *Deck, th *theme.Theme, title string) string {
	w := &htmlWriter{th: th}
	if d.Meta.Title != "" {
		title = d.Meta.Title
	}
	w.printf("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<meta name=\"generator\" content=\"MDO Deck\">\n<title>%s</title>\n", esc(title))
	w.style(d)
	if d.Meta.Look == "zerocool" {
		w.b.WriteString(zerocoolCSS)
		w.b.WriteString("</head>\n<body class=\"zerocool\">\n")
	} else {
		w.b.WriteString("</head>\n<body>\n")
	}
	for _, s := range d.Slides {
		w.slide(d, s)
	}
	w.b.WriteString("<div id=\"progress\"></div>\n")
	w.b.WriteString(htmlScript)
	w.b.WriteString("</body>\n</html>\n")
	return w.b.String()
}

const zerocoolCSS = `<style>
body.zerocool::after{content:"";position:fixed;inset:0;pointer-events:none;z-index:6;background:repeating-linear-gradient(to bottom,rgba(0,0,0,0) 0,rgba(0,0,0,0) 2px,rgba(0,0,0,.22) 3px,rgba(0,0,0,0) 4px),radial-gradient(ellipse at center,rgba(0,0,0,0) 55%,rgba(0,0,0,.55) 100%)}
body.zerocool h1,body.zerocool h2{text-shadow:0 0 .35em currentColor;animation:zc-flicker 4s infinite steps(1)}
body.zerocool .slide h1:first-of-type::after,body.zerocool .layout-title h1::after{content:"█";margin-left:.25em;animation:zc-blink 1.06s infinite steps(1)}
body.zerocool .layout-title,body.zerocool .layout-section{background-image:linear-gradient(transparent 60%,rgba(255,43,214,.10) 60%),repeating-linear-gradient(90deg,rgba(255,43,214,.28) 0 1px,transparent 1px 7%),repeating-linear-gradient(0deg,rgba(255,43,214,.22) 0 1px,transparent 1px 5%);background-blend-mode:screen}
@keyframes zc-blink{50%{opacity:0}}
@keyframes zc-flicker{0%,100%{opacity:1}47%{opacity:.86}48%{opacity:1}83%{opacity:.93}}
@media (prefers-reduced-motion:reduce){body.zerocool h1,body.zerocool h2,body.zerocool h1::after{animation:none!important}body.zerocool::after{display:none}}
@media print{body.zerocool::after{display:none}body.zerocool h1::after{content:none}}
</style>
`
