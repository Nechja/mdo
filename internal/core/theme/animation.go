package theme

import "math"

type AnimationKind string

const (
	AnimNone    AnimationKind = ""
	AnimGlow    AnimationKind = "glow"
	AnimAurora  AnimationKind = "aurora"
	AnimShimmer AnimationKind = "shimmer"
	AnimFlame   AnimationKind = "flame"
	AnimBugs    AnimationKind = "bugs"
	AnimRGB     AnimationKind = "rgb"
	AnimBeer    AnimationKind = "beer"
	AnimCats    AnimationKind = "cats"
)

// Animation describes optional, subtle accent animation for a theme.
// Callers must freeze at phase 0 when reduced_motion is enabled.
type Animation struct {
	Kind      AnimationKind
	PeriodMS  int
	Intensity float64
}

func (t *Theme) HasAnimation() bool {
	return t != nil && t.Animation.Kind != AnimNone && t.Animation.PeriodMS > 0
}

// AnimationPhase converts an elapsed duration in milliseconds into a
// normalized phase in [0, 1). Returns 0 for static themes.
func (t *Theme) AnimationPhase(elapsedMS int64) float64 {
	if !t.HasAnimation() {
		return 0
	}
	period := int64(t.Animation.PeriodMS)
	rem := elapsedMS % period
	if rem < 0 {
		rem += period
	}
	return float64(rem) / float64(period)
}

func wrapPhase(phase float64) float64 {
	p := math.Mod(phase, 1)
	if p < 0 {
		p += 1
	}
	return p
}

func (t *Theme) animAmplitude() float64 {
	a := t.Animation.Intensity
	if a <= 0 {
		return 0.35
	}
	if a > 1 {
		return 1
	}
	return a
}

// GlowColor subtly modulates base at the given phase in [0, 1) according to
// the theme's animation kind, guaranteeing at least minContrast against bg
// when bg is set and minContrast > 0.
func (t *Theme) GlowColor(base, bg Color, phase, minContrast float64) Color {
	if !base.IsSet() {
		return base
	}
	if !t.HasAnimation() {
		if bg.IsSet() && minContrast > 0 {
			return base.WithContrast(minContrast, bg)
		}
		return base
	}

	p := wrapPhase(phase)
	wave := math.Sin(2 * math.Pi * p)
	amp := t.animAmplitude()
	l, c, h := base.OKLCH()

	switch t.Animation.Kind {
	case AnimAurora:
		if c < 0.11 {
			c = 0.11
			if _, _, ah := t.Accent(0).OKLCH(); ah != 0 {
				h = ah
			}
		}
		l = clampFloat(l+0.14*amp*wave, 0.10, 0.96)
		c = clampFloat(c+0.07*amp*wave, 0.04, 0.32)
		h = math.Mod(h+32*amp*wave+360, 360)
	case AnimShimmer:
		l = clampFloat(l+0.08*amp*wave, 0.08, 0.96)
		c = clampFloat(c+0.035*amp*wave, 0, 0.30)
	case AnimFlame:
		flicker := 0.6*math.Sin(2*math.Pi*p) + 0.3*math.Sin(6*math.Pi*p+1.1) + 0.1*math.Sin(10*math.Pi*p+2.3)
		l = clampFloat(l+0.09*amp*flicker, 0.10, 0.96)
		c = clampFloat(c+0.04*amp*flicker, 0, 0.32)
		h = math.Mod(h+22*amp*flicker+360, 360)
	case AnimBugs:
		l = clampFloat(l+0.045*amp*wave, 0.08, 0.96)
		c = clampFloat(c+0.02*amp*wave, 0, 0.28)
	case AnimRGB:
		l = clampFloat(0.76+0.04*amp*wave, 0.12, 0.94)
		c = clampFloat(0.22, 0, 0.30)
		h = math.Mod(p*360, 360)
	case AnimBeer:
		if c < 0.10 {
			c = 0.10
			if _, _, ah := t.Accent(0).OKLCH(); ah != 0 {
				h = ah
			}
		}
		slosh := 0.7*math.Sin(2*math.Pi*p) + 0.3*math.Sin(4*math.Pi*p+0.9)
		l = clampFloat(l+0.14*amp*slosh, 0.12, 0.96)
		c = clampFloat(c+0.06*amp*slosh, 0.04, 0.32)
		h = math.Mod(h+18*amp*slosh+360, 360)
	case AnimCats:
		if c < 0.10 {
			c = 0.10
			if _, _, ah := t.Accent(0).OKLCH(); ah != 0 {
				h = ah
			}
		}
		l = clampFloat(l+0.12*amp*wave, 0.12, 0.96)
		c = clampFloat(c+0.05*amp*wave, 0.04, 0.30)
		h = math.Mod(h+20*amp*wave+360, 360)
	default: // AnimGlow
		if c < 0.10 {
			c = 0.10
			if _, _, ah := t.Accent(0).OKLCH(); ah != 0 {
				h = ah
			}
		}
		l = clampFloat(l+0.18*amp*wave, 0.12, 0.96)
		c = clampFloat(c+0.08*amp*wave, 0.04, 0.34)
		h = math.Mod(h+28*amp*wave+360, 360)
	}

	out := FromOKLCH(l, c, h)
	if bg.IsSet() && minContrast > 0 {
		out = out.WithContrast(minContrast, bg)
	}
	return out
}

// AnimatedAccent returns a softly animated accent color at phase [0, 1) with an
// optional spatial offset (e.g. cell column or tab index), enforcing at least
// minContrast against bg when bg is set and minContrast > 0.
func (t *Theme) AnimatedAccent(phase float64, offset int, bg Color, minContrast float64) Color {
	if !t.HasAnimation() {
		out := t.Accent(offset)
		if bg.IsSet() && minContrast > 0 {
			return out.WithContrast(minContrast, bg)
		}
		return out
	}

	p := wrapPhase(phase + float64(offset)*0.06)
	switch t.Animation.Kind {
	case AnimRGB:
		pRGB := wrapPhase(phase + float64(offset)*0.075)
		wave := math.Sin(2 * math.Pi * pRGB)
		out := FromOKLCH(clampFloat(0.76+0.04*t.animAmplitude()*wave, 0.12, 0.94), 0.22, pRGB*360)
		if bg.IsSet() && minContrast > 0 {
			out = out.WithContrast(minContrast, bg)
		}
		return out
	case AnimGlow, AnimAurora, AnimShimmer, AnimFlame, AnimBeer, AnimCats:
		ring := t.animRing()
		if len(ring) >= 2 {
			stepPhase := p
			if t.Animation.Kind == AnimFlame {
				stepPhase = wrapPhase(phase + float64(offset)*0.08)
			} else if t.Animation.Kind == AnimGlow || t.Animation.Kind == AnimBeer || t.Animation.Kind == AnimCats {
				stepPhase = wrapPhase(phase + float64(offset)*0.07)
			}
			pos := stepPhase * float64(len(ring))
			i := int(pos) % len(ring)
			j := (i + 1) % len(ring)
			frac := pos - math.Floor(pos)
			// Smoothstep easing for silky transitions between stops.
			frac = frac * frac * (3 - 2*frac)
			base := ring[i].Mix(ring[j], frac)
			return t.GlowColor(base, bg, stepPhase, minContrast)
		}
	}
	return t.GlowColor(t.Accent(offset), bg, p, minContrast)
}

// GlowSurface blends a visible, smoothly breathing neon aura (10%–28%, or
// 12%–32% for AnimGlow/AnimRGB/AnimFlame) of accent into baseBG (e.g.
// TabActive.BG) while keeping foreground text readable.
func (t *Theme) GlowSurface(baseBG, accent Color, phase float64) Color {
	if !t.HasAnimation() || !baseBG.IsSet() || !accent.IsSet() {
		return baseBG
	}
	p := wrapPhase(phase)
	pulse := 0.5 + 0.5*math.Sin(2*math.Pi*p)
	amp := clampFloat(t.animAmplitude(), 0.5, 1.0)
	lo, hi := 0.10, 0.28
	switch t.Animation.Kind {
	case AnimGlow, AnimRGB, AnimFlame:
		lo, hi = 0.12, 0.32
	case AnimAurora, AnimBeer:
		lo, hi = 0.12, 0.30
	}
	mix := lo + (hi-lo)*pulse*amp
	return baseBG.Mix(accent, mix)
}

// BugState describes a single deterministically crawling bug within a [0, span)
// empty chrome strip.
type BugState struct {
	Pos   int
	Right bool
	Step  int
}

// BugOffset returns a deterministic ping-pong position in [0, span) for phase.
func BugOffset(phase float64, span int) int {
	if span <= 1 {
		return 0
	}
	p := wrapPhase(phase)
	// Ping-pong 0 -> 1 -> 0 across one full phase cycle.
	tri := 2 * p
	if tri > 1 {
		tri = 2 - tri
	}
	pos := int(math.Floor(tri * float64(span)))
	if pos >= span {
		pos = span - 1
	}
	return pos
}

// BugPositions returns count deterministically crawling bugs inside [0, span),
// avoiding overlaps when span is wide enough.
func BugPositions(phase float64, span, count int) []BugState {
	if span <= 0 || count <= 0 {
		return nil
	}
	if count > span {
		count = span
	}
	out := make([]BugState, 0, count)
	used := make(map[int]bool, count)
	for i := range count {
		// Stagger each bug's phase and direction so they scuttle independently.
		p := wrapPhase(phase + float64(i)*0.37)
		if i%2 == 1 {
			p = wrapPhase(1 - p)
		}
		pos := BugOffset(p, span)
		if used[pos] && span > 1 {
			pos = (pos + 1) % span
		}
		used[pos] = true
		right := p < 0.5
		if i%2 == 1 {
			right = !right
		}
		step := int(math.Floor(p*float64(max(span, 4))*2)) & 1
		out = append(out, BugState{Pos: pos, Right: right, Step: step})
	}
	return out
}

// BubbleState describes a single fizzing carbonation bubble within [0, span).
// Stage cycles 0..3 (tiny dot -> rising bubble -> pop).
type BubbleState struct {
	Pos   int
	Stage int
}

// BeerBubbles returns up to count deterministic, non-overlapping fizzing
// bubbles distributed across [0, span).
func BeerBubbles(phase float64, span, count int) []BubbleState {
	if span <= 0 || count <= 0 {
		return nil
	}
	if count > span {
		count = span
	}
	p := wrapPhase(phase)
	out := make([]BubbleState, 0, count)
	used := make(map[int]bool, count)
	for i := range count {
		// Spread bubbles across the strip with a gentle drift and staggered fizz stage.
		bp := wrapPhase(p + float64(i)*0.29)
		base := (i*span)/count + span/(2*count)
		drift := int(math.Round(math.Sin(2 * math.Pi * bp)))
		pos := ((base+drift)%span + span) % span
		for used[pos] {
			pos = (pos + 1) % span
		}
		used[pos] = true
		stage := int(math.Floor(bp*8)) % 4
		out = append(out, BubbleState{Pos: pos, Stage: stage})
	}
	return out
}

// CatState describes a single marching cat of width catWidth within
// [0, span-catWidth].
type CatState struct {
	Pos    int
	Step   int
	Accent int
}

// CatParade returns up to count non-overlapping cats marching smoothly
// left-to-right across [0, span-catWidth].
func CatParade(phase float64, span, catWidth, count int) []CatState {
	if span <= 0 || catWidth <= 0 || count <= 0 || span < catWidth {
		return nil
	}
	// Cap count so cats keep at least 2 cells of breathing room between them.
	slot := catWidth + 2
	maxCats := max(1, span/slot)
	if count > maxCats {
		count = maxCats
	}
	travel := span - catWidth + 1 // number of valid starting positions [0..span-catWidth]
	p := wrapPhase(phase)
	out := make([]CatState, 0, count)
	for i := range count {
		cp := wrapPhase(p + float64(i)/float64(count))
		pos := int(math.Floor(cp * float64(travel)))
		if pos >= travel {
			pos = travel - 1
		}
		// Ensure strict non-overlap with previously placed cats.
		overlaps := false
		for _, prev := range out {
			if pos < prev.Pos+catWidth+1 && prev.Pos < pos+catWidth+1 {
				overlaps = true
				break
			}
		}
		if overlaps {
			continue
		}
		step := int(math.Floor(cp*float64(max(travel, 4))*2)) & 1
		out = append(out, CatState{Pos: pos, Step: step, Accent: i % 4})
	}
	return out
}

// AnimatedBadge breathes a solid badge background (such as StatusMode or
// StatusAccent) while keeping fg at least TierBody contrast against the
// animated background.
func (t *Theme) AnimatedBadge(baseBG, textFG Color, phase float64) (bg, fg Color) {
	if !t.HasAnimation() || !baseBG.IsSet() {
		return baseBG, textFG
	}
	bg = t.GlowColor(baseBG, Color{}, phase, 0)
	fg = textFG
	if fg.IsSet() {
		fg = fg.WithContrast(t.MinContrast(TierBody), bg)
	}
	return bg, fg
}

func (t *Theme) animRing() []Color {
	if len(t.stripes) >= 2 {
		return t.stripes
	}
	return t.palette[:]
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
