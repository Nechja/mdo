package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const pictureNote = "# Pictures\n\nIMAGE: sunset\nafter the picture\n"

func pictureLines(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("filler " + string(rune('a'+i%26)) + "\n")
	}
	return b.String()
}

func graphicsSent(s *rig.Screen, prefix string) int {
	n := 0
	for _, g := range s.Graphics {
		if strings.HasPrefix(g, prefix) {
			n++
		}
	}
	return n
}

func waitGraphics(t *testing.T, tm *rig.Term, prefix string, count int) *rig.Screen {
	t.Helper()
	return tm.WaitForFunc("graphics escape "+prefix, func(s *rig.Screen) bool { return graphicsSent(s, prefix) >= count })
}

func pictureTerm(t *testing.T, env ...string) *rig.Term {
	t.Helper()
	dir := pluginVault(t, map[string]string{"Pictures.md": pictureNote + pictureLines(80)})
	tm := startPlugin(t, launch{dir: dir, args: []string{"Pictures.md"}, env: env, rows: 30})
	tm.WaitFor("after the picture")
	return tm
}

func TestTheRigAndGraphicsOffReportNoTerminalGraphics(t *testing.T) {
	t.Parallel()
	for name, env := range map[string][]string{"probed": nil, "off": {"MDO_GRAPHICS=off"}, "tmux": {"TMUX=/tmp/tmux-1/default,1,0"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tm := pictureTerm(t, env...)
			pluginRun(tm, "testplugin.color-depth")
			pluginRun(tm, "testplugin.graphics-caps")
			s := tm.WaitFor("graphics kitty false sixel false")
			if graphicsSent(s, "Ga=t") > 0 || graphicsSent(s, "Ga=p") > 0 || graphicsSent(s, "sixel") > 0 {
				t.Fatalf("graphics were drawn without terminal support: %q", s.Graphics)
			}
			probed := graphicsSent(s, "Gi=31") > 0
			if probed != (name == "probed") {
				t.Fatalf("probe sent %v for %s: %q", probed, name, s.Graphics)
			}
			if strings.Contains(s.Text(), "Gi=31") || strings.Contains(s.Text(), "62;1;6") {
				t.Fatalf("a probe reply leaked into the screen:\n%s", s.Text())
			}
			quit(t, tm)
		})
	}
}

func TestKittyGraphicsTransmitOncePlaceHideUnderOverlaysAndDeleteWhenScrolledAway(t *testing.T) {
	t.Parallel()
	tm := pictureTerm(t, "MDO_GRAPHICS=kitty")
	pluginRun(tm, "testplugin.graphics-caps")
	tm.WaitFor("graphics kitty true sixel false")
	s := waitGraphics(t, tm, "Ga=p,i=7,p=1,c=8,r=3", 1)
	if n := graphicsSent(s, "Ga=t,f=100,t=d,i=7"); n != 1 {
		t.Fatalf("the picture should be transmitted once, got %d: %q", n, s.Graphics)
	}
	_, y, _ := s.Find("IMAGE: sunset")
	if !strings.Contains(s.Text(), "after the picture") {
		t.Fatalf("the text under the picture is missing:\n%s", s.Text())
	}
	if _, after, _ := s.Find("after the picture"); after != y+4 {
		t.Fatalf("the picture should reserve 3 rows under its line: image line %d, next line %d", y, after)
	}
	tm.Press("f1")
	tm.WaitFor("Type a command")
	s = waitGraphics(t, tm, "Ga=d,d=i,i=7", 1)
	tm.Press("esc")
	tm.WaitGone("Type a command")
	s = waitGraphics(t, tm, "Ga=p,i=7", 2)
	if n := graphicsSent(s, "Ga=t,f=100"); n != 1 {
		t.Fatalf("showing the picture again should not retransmit it: %q", s.Graphics)
	}
	tm.Press("ctrl+end")
	tm.WaitGone("after the picture")
	waitGraphics(t, tm, "Ga=d,d=i,i=7", 2)
	tm.Press("ctrl+home")
	tm.WaitFor("after the picture")
	waitGraphics(t, tm, "Ga=p,i=7", 3)
	tm.Resize(100, 28)
	s = waitGraphics(t, tm, "Ga=p,i=7", 4)
	if n := graphicsSent(s, "Ga=t,f=100"); n != 1 {
		t.Fatalf("a resize should re-place the picture without retransmitting it: %q", s.Graphics)
	}
	quit(t, tm)
}

func TestSixelGraphicsDrawAfterTheFrameAndRedrawWhenThePictureMoves(t *testing.T) {
	t.Parallel()
	tm := pictureTerm(t, "MDO_GRAPHICS=sixel")
	pluginRun(tm, "testplugin.graphics-caps")
	tm.WaitFor("graphics kitty false sixel true")
	s := waitGraphics(t, tm, "sixel \"1;1;80;60", 1)
	if graphicsSent(s, "Ga=") > 0 {
		t.Fatalf("a sixel terminal was sent kitty graphics: %q", s.Graphics)
	}
	tm.Press("ctrl+down")
	waitGraphics(t, tm, "sixel \"1;1;80;60", 2)
	quit(t, tm)
}
