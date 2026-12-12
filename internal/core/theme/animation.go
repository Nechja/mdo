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

type Animation struct {
	Kind      AnimationKind
	PeriodMS  int
	Intensity float64
}

func (t *Theme) HasAnimation() bool {
	return t != nil && t.Animation.Kind != AnimNone && t.Animation.PeriodMS > 0
}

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

type animBehavior struct {
	auraLo, auraHi float64
	accentStep     float64
	useRing        bool
	rgbSweep       bool
	modulate       func(t *Theme, l, c, h, p, wave, amp float64) (float64, float64, float64)
}

var defaultAnimBehavior = animBehavior{
	auraLo: 0.12, auraHi: 0.32, accentStep: 0.07, useRing: true,
	modulate: func(t *Theme, l, c, h, _, wave, amp float64) (float64, float64, float64) {
		c, h = t.liftChroma(c, h, 0.10)
		return clampFloat(l+0.18*amp*wave, 0.12, 0.96),
			clampFloat(c+0.08*amp*wave, 0.04, 0.34),
			math.Mod(h+28*amp*wave+360, 360)
	},
}

var animBehaviors = map[AnimationKind]animBehavior{
	AnimGlow: defaultAnimBehavior,
	AnimAurora: {
		auraLo: 0.12, auraHi: 0.30, accentStep: 0.06, useRing: true,
		modulate: func(t *Theme, l, c, h, _, wave, amp float64) (float64, float64, float64) {
			c, h = t.liftChroma(c, h, 0.11)
			return clampFloat(l+0.14*amp*wave, 0.10, 0.96),
				clampFloat(c+0.07*amp*wave, 0.04, 0.32),
				math.Mod(h+32*amp*wave+360, 360)
		},
	},
	AnimShimmer: {
		auraLo: 0.10, auraHi: 0.28, accentStep: 0.06, useRing: true,
		modulate: func(_ *Theme, l, c, h, _, wave, amp float64) (float64, float64, float64) {
			return clampFloat(l+0.08*amp*wave, 0.08, 0.96),
				clampFloat(c+0.035*amp*wave, 0, 0.30),
				h
		},
	},
	AnimFlame: {
		auraLo: 0.12, auraHi: 0.32, accentStep: 0.08, useRing: true,
		modulate: func(_ *Theme, l, c, h, p, _, amp float64) (float64, float64, float64) {
			flicker := 0.6*math.Sin(2*math.Pi*p) + 0.3*math.Sin(6*math.Pi*p+1.1) + 0.1*math.Sin(10*math.Pi*p+2.3)
			return clampFloat(l+0.09*amp*flicker, 0.10, 0.96),
				clampFloat(c+0.04*amp*flicker, 0, 0.32),
				math.Mod(h+22*amp*flicker+360, 360)
		},
	},
	AnimBugs: {
		auraLo: 0.10, auraHi: 0.28, accentStep: 0.06, useRing: false,
		modulate: func(_ *Theme, l, c, h, _, wave, amp float64) (float64, float64, float64) {
			return clampFloat(l+0.045*amp*wave, 0.08, 0.96),
				clampFloat(c+0.02*amp*wave, 0, 0.28),
				h
		},
	},
	AnimRGB: {
		auraLo: 0.12, auraHi: 0.32, accentStep: 0.075, rgbSweep: true,
		modulate: func(_ *Theme, _, _, _, p, wave, amp float64) (float64, float64, float64) {
			return clampFloat(0.76+0.04*amp*wave, 0.12, 0.94),
				0.22,
				math.Mod(p*360, 360)
		},
	},
	AnimBeer: {
		auraLo: 0.12, auraHi: 0.30, accentStep: 0.07, useRing: true,
		modulate: func(t *Theme, l, c, h, p, _, amp float64) (float64, float64, float64) {
			c, h = t.liftChroma(c, h, 0.10)
			slosh := 0.7*math.Sin(2*math.Pi*p) + 0.3*math.Sin(4*math.Pi*p+0.9)
			return clampFloat(l+0.14*amp*slosh, 0.12, 0.96),
				clampFloat(c+0.06*amp*slosh, 0.04, 0.32),
				math.Mod(h+18*amp*slosh+360, 360)
		},
	},
	AnimCats: {
		auraLo: 0.10, auraHi: 0.28, accentStep: 0.07, useRing: true,
		modulate: func(t *Theme, l, c, h, _, wave, amp float64) (float64, float64, float64) {
			c, h = t.liftChroma(c, h, 0.10)
			return clampFloat(l+0.12*amp*wave, 0.12, 0.96),
				clampFloat(c+0.05*amp*wave, 0.04, 0.30),
				math.Mod(h+20*amp*wave+360, 360)
		},
	},
}

func animBehaviorFor(kind AnimationKind) animBehavior {
	if b, ok := animBehaviors[kind]; ok {
		return b
	}
	return defaultAnimBehavior
}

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
	l, c, h = animBehaviorFor(t.Animation.Kind).modulate(t, l, c, h, p, wave, amp)

	out := FromOKLCH(l, c, h)
	if bg.IsSet() && minContrast > 0 {
		out = out.WithContrast(minContrast, bg)
	}
	return out
}

func (t *Theme) AnimatedAccent(phase float64, offset int, bg Color, minContrast float64) Color {
	if !t.HasAnimation() {
		out := t.Accent(offset)
		if bg.IsSet() && minContrast > 0 {
			return out.WithContrast(minContrast, bg)
		}
		return out
	}

	beh := animBehaviorFor(t.Animation.Kind)
	stepPhase := wrapPhase(phase + float64(offset)*beh.accentStep)
	if beh.rgbSweep {
		wave := math.Sin(2 * math.Pi * stepPhase)
		l, c, h := beh.modulate(t, 0, 0, 0, stepPhase, wave, t.animAmplitude())
		out := FromOKLCH(l, c, h)
		if bg.IsSet() && minContrast > 0 {
			out = out.WithContrast(minContrast, bg)
		}
		return out
	}
	if beh.useRing {
		if ring := t.animRing(); len(ring) >= 2 {
			pos := stepPhase * float64(len(ring))
			i := int(pos) % len(ring)
			j := (i + 1) % len(ring)
			frac := pos - math.Floor(pos)

			frac = frac * frac * (3 - 2*frac)
			base := ring[i].Mix(ring[j], frac)
			return t.GlowColor(base, bg, stepPhase, minContrast)
		}
	}
	return t.GlowColor(t.Accent(offset), bg, stepPhase, minContrast)
}

func (t *Theme) GlowSurface(baseBG, accent Color, phase float64) Color {
	if !t.HasAnimation() || !baseBG.IsSet() || !accent.IsSet() {
		return baseBG
	}
	p := wrapPhase(phase)
	pulse := 0.5 + 0.5*math.Sin(2*math.Pi*p)
	amp := clampFloat(t.animAmplitude(), 0.5, 1.0)
	beh := animBehaviorFor(t.Animation.Kind)
	mix := beh.auraLo + (beh.auraHi-beh.auraLo)*pulse*amp
	return baseBG.Mix(accent, mix)
}

type BugState struct {
	Pos   int
	Right bool
	Step  int
}

func BugOffset(phase float64, span int) int {
	if span <= 1 {
		return 0
	}
	p := wrapPhase(phase)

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

type BubbleState struct {
	Pos   int
	Stage int
}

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

type CatState struct {
	Pos    int
	Step   int
	Accent int
}

func CatParade(phase float64, span, catWidth, count int) []CatState {
	if span <= 0 || catWidth <= 0 || count <= 0 || span < catWidth {
		return nil
	}

	slot := catWidth + 2
	maxCats := max(1, span/slot)
	if count > maxCats {
		count = maxCats
	}
	travel := span - catWidth + 1
	p := wrapPhase(phase)
	out := make([]CatState, 0, count)
	for i := range count {
		cp := wrapPhase(p + float64(i)/float64(count))
		pos := int(math.Floor(cp * float64(travel)))
		if pos >= travel {
			pos = travel - 1
		}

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

func (t *Theme) liftChroma(c, h, minC float64) (float64, float64) {
	if c < minC {
		c = minC
		if _, ac, ah := t.Accent(0).OKLCH(); ac > 0 {
			h = ah
		}
	}
	return c, h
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
