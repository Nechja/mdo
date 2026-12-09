package deck

import (
	"time"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/ui/draw"
)

const (
	revealDuration = 320 * time.Millisecond
	idleFrame      = 140 * time.Millisecond
	remoteFrame    = 66 * time.Millisecond
)

var zerocoolTransitions = []string{"hack", "glitch", "matrix"}

func remoteSession(getenv func(string) string) bool {
	return getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" || getenv("MDO_SLOW_LINK") != ""
}

func cheapen(spec slide.Transition, remote bool) slide.Transition {
	if !remote {
		return spec
	}
	switch spec.Name {
	case "dissolve", "matrix", "hack", "glitch", "typewriter", "zoom", "fade":
		spec.Name = "wipe"
	}
	spec.Duration = min(spec.Duration, 260*time.Millisecond)
	return spec
}

func frameEvery(remote bool) time.Duration {
	if remote {
		return remoteFrame
	}
	return frameInterval
}

func neonOf(th *theme.Theme) []theme.Color {
	neon := []theme.Color{theme.RGB(0x39, 0xff, 0x88), theme.RGB(0x00, 0xe5, 0xff), theme.RGB(0xff, 0x2b, 0xd6)}
	if th != nil && !th.Dark {
		for i := range neon {
			neon[i] = neon[i].Mix(theme.RGB(0, 0, 0), 0.4)
		}
	}
	return neon
}

func (v *presenter) look() string {
	if v.preview != nil && v.preview.Look != "" {
		return v.preview.Look
	}
	return v.state().meta.Look
}

func (v *presenter) startReveal(st *docState) {
	s := v.p.parsedSlide(st, v.index, false)
	if s == nil || v.reducedMotion() {
		return
	}
	effect := s.Build.Effect
	if effect == "" {
		if b, _ := slide.ParseBuild(v.p.styleOf(st, v.index).Value(slide.KeyBuild)); b.Effect != "" {
			effect = b.Effect
		}
	}
	if effect == "" || effect == "appear" {
		return
	}
	v.reveal = &reveal{index: v.index, step: v.step, effect: effect, started: time.Now()}
	v.animate()
}

func (v *presenter) drawReveal(c draw.Canvas, page *slide.Page, top int) {
	r := v.reveal
	if r == nil {
		return
	}
	elapsed := time.Since(r.started)
	if r.index != v.index || r.step != v.step || v.step == 0 || elapsed >= revealDuration || v.reducedMotion() {
		v.reveal = nil
		return
	}
	v.animate()
	e := slide.Transition{Easing: "ease-out"}.Ease(float64(elapsed) / float64(revealDuration))
	bg := c.StyleOn(theme.Text, theme.EditorBG).BG
	at := func(x, y, step int) draw.Cell {
		cell, ok := page.Cell(x, y, step, v.scroll)
		if !ok {
			return blankCell(bg)
		}
		if !cell.Style.BG.Set {
			cell.Style.BG = bg
		}
		return cell
	}
	shift := 0
	if r.effect == "slide" {
		shift = int((1 - e) * 10)
	}
	for y := 0; y < page.Height && top+y < c.Height(); y++ {
		var fresh []bool
		for x := 0; x < page.Width; x++ {
			before, _ := page.Cell(x, y, v.step-1, v.scroll)
			after, _ := page.Cell(x, y, v.step, v.scroll)
			if before != after {
				if fresh == nil {
					fresh = make([]bool, page.Width)
				}
				fresh[x] = true
			}
		}
		if fresh == nil {
			continue
		}
		for x := 0; x < page.Width; x++ {
			src := x - shift
			cell := at(x, y, v.step-1)
			if src >= 0 && fresh[src] {
				cell = at(src, y, v.step)
				cell.Style.FG = cell.Style.FG.Mix(cell.Style.BG, 1-e)
			}
			if cell.Width == 0 {
				continue
			}
			if cell.Text == "" {
				cell.Text, cell.Width = " ", 1
			}
			c.Set(x, top+y, cell.Text, int(cell.Width), cell.Style)
		}
	}
}

func (v *presenter) looping() bool { return v.effects() && v.mode == modeSlides }
