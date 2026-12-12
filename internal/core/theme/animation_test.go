package theme

import "testing"

func TestAnimatedBuiltinThemesExistAndPassContrastAtEveryPhase(t *testing.T) {
	reg := NewRegistry()
	wantIDs := []string{
		"neon-glow-dark",
		"aurora-pulse-dark",
		"ember-glow-dark",
		"bioluminescence-dark",
		"dragon-fire-dark",
		"bugs-dark",
		"rgbhell-dark",
		"spilled-beer-dark",
		"here-come-the-cats-dark",
	}
	phases := []float64{0.0, 0.25, 0.5, 0.75}

	for _, id := range wantIDs {
		th, ok := reg.Get(id)
		if !ok {
			t.Fatalf("missing built-in animated theme %q", id)
		}
		if !th.HasAnimation() {
			t.Errorf("%s: HasAnimation() = false, want true", id)
		}
		if th.Collection != CollectionAnimated {
			t.Errorf("%s: Collection = %q, want %q", id, th.Collection, CollectionAnimated)
		}
		if issues := th.ContrastIssues(); len(issues) > 0 {
			t.Errorf("%s: static contrast issues: %v", id, issues)
		}

		// Verify AnimationPhase wraps cleanly in [0, 1).
		for _, ms := range []int64{-500, 0, 1000, int64(th.Animation.PeriodMS), int64(th.Animation.PeriodMS)*3 + 123} {
			p := th.AnimationPhase(ms)
			if p < 0 || p >= 1 {
				t.Errorf("%s: AnimationPhase(%d) = %f, want [0, 1)", id, ms, p)
			}
		}

		seenGlow := map[Color]bool{}
		seenAccent := map[Color]bool{}
		tabBG := th.Style(TabActive).BG
		menuBG := th.Style(MenuBar).BG
		editorBG := th.Style(EditorBG).BG
		borderFG := th.Style(BorderFocused).FG
		tabAccent := th.Style(TabActive).UnderlineColor
		statusMode := th.Style(StatusMode)
		statusAccent := th.Style(StatusAccent)

		for _, phase := range phases {
			gBorder := th.GlowColor(borderFG, editorBG, phase, 3.0)
			if r := Contrast(gBorder, editorBG); r < 3.0 {
				t.Errorf("%s phase %.2f: GlowColor(BorderFocused) contrast %.2f < 3.0", id, phase, r)
			}
			seenGlow[gBorder] = true

			gTab := th.GlowColor(tabAccent, tabBG, phase, 3.0)
			if r := Contrast(gTab, tabBG); r < 3.0 {
				t.Errorf("%s phase %.2f: GlowColor(TabActive accent) contrast %.2f < 3.0", id, phase, r)
			}

			gText := th.GlowColor(borderFG, editorBG, phase, 4.5)
			if r := Contrast(gText, editorBG); r < 4.5 {
				t.Errorf("%s phase %.2f: GlowColor(text) contrast %.2f < 4.5", id, phase, r)
			}

			for offset := range 4 {
				acc := th.AnimatedAccent(phase, offset, menuBG, 3.0)
				if r := Contrast(acc, menuBG); r < 3.0 {
					t.Errorf("%s phase %.2f offset %d: AnimatedAccent contrast %.2f < 3.0", id, phase, offset, r)
				}
				if offset == 0 {
					seenAccent[acc] = true
				}
			}

			mBG, mFG := th.AnimatedBadge(statusMode.BG, statusMode.FG, phase)
			if r := Contrast(mFG, mBG); r < th.MinContrast(TierBody) {
				t.Errorf("%s phase %.2f: AnimatedBadge(StatusMode) contrast %.2f < %.1f", id, phase, r, th.MinContrast(TierBody))
			}

			aBG, aFG := th.AnimatedBadge(statusAccent.BG, statusAccent.FG, phase)
			if r := Contrast(aFG, aBG); r < th.MinContrast(TierBody) {
				t.Errorf("%s phase %.2f: AnimatedBadge(StatusAccent) contrast %.2f < %.1f", id, phase, r, th.MinContrast(TierBody))
			}

			tabFG := th.Style(TabActive).FG
			surf := th.GlowSurface(tabBG, th.AnimatedAccent(phase, 0, tabBG, 3.0), phase)
			if r := Contrast(tabFG, surf); r < th.MinContrast(TierBody) {
				t.Errorf("%s phase %.2f: TabActive FG on GlowSurface contrast %.2f < %.1f", id, phase, r, th.MinContrast(TierBody))
			}
		}

		if len(seenGlow) < 2 {
			t.Errorf("%s: GlowColor did not vary across phases (seen %d distinct colors)", id, len(seenGlow))
		}
		if len(seenAccent) < 2 {
			t.Errorf("%s: AnimatedAccent did not vary across phases (seen %d distinct colors)", id, len(seenAccent))
		}
	}
}

func TestStaticThemesAreUnchangedByAnimationHelpers(t *testing.T) {
	th := NewRegistry().GetOrDefault(DefaultID)
	if th.HasAnimation() {
		t.Fatalf("%s: expected static default theme", th.ID)
	}
	if p := th.AnimationPhase(1234); p != 0 {
		t.Errorf("static AnimationPhase = %f, want 0", p)
	}
	base := th.Style(BorderFocused).FG
	bg := th.Style(EditorBG).BG
	if got := th.GlowColor(base, bg, 0.25, 0); got != base {
		t.Errorf("static GlowColor changed %s -> %s", base, got)
	}
	if got := th.AnimatedAccent(0.5, 0, Color{}, 0); got != th.Accent(0) {
		t.Errorf("static AnimatedAccent = %s, want %s", got, th.Accent(0))
	}
}

func TestBugPositionsStayInBoundsAndMoveDeterministically(t *testing.T) {
	if got := BugOffset(0.5, 0); got != 0 {
		t.Errorf("BugOffset(0.5, 0) = %d, want 0", got)
	}
	if got := BugOffset(0.5, 1); got != 0 {
		t.Errorf("BugOffset(0.5, 1) = %d, want 0", got)
	}
	if got := BugPositions(0.25, 0, 2); len(got) != 0 {
		t.Errorf("BugPositions(span=0) = %v, want empty", got)
	}

	seen := map[int]bool{}
	for _, phase := range []float64{0.0, 0.125, 0.25, 0.5, 0.75, 0.9} {
		pos := BugOffset(phase, 20)
		if pos < 0 || pos >= 20 {
			t.Errorf("BugOffset(%.3f, 20) = %d out of [0, 20)", phase, pos)
		}
		seen[pos] = true

		bugs := BugPositions(phase, 20, 2)
		if len(bugs) != 2 {
			t.Fatalf("BugPositions(%.3f, 20, 2) len = %d, want 2", phase, len(bugs))
		}
		if bugs[0].Pos == bugs[1].Pos {
			t.Errorf("phase %.3f: bugs collided at %d", phase, bugs[0].Pos)
		}
		for i, b := range bugs {
			if b.Pos < 0 || b.Pos >= 20 {
				t.Errorf("phase %.3f bug %d: pos %d out of [0, 20)", phase, i, b.Pos)
			}
		}
		// Deterministic check
		again := BugPositions(phase, 20, 2)
		if bugs[0] != again[0] || bugs[1] != again[1] {
			t.Errorf("BugPositions not deterministic at phase %.3f", phase)
		}
	}
	if len(seen) < 3 {
		t.Errorf("BugOffset barely moved across phases: %v", seen)
	}
}

func TestRGBHellSweepsFullHueSpectrumWithContrast(t *testing.T) {
	th, ok := NewRegistry().Get("rgbhell-dark")
	if !ok {
		t.Fatal("missing rgbhell-dark")
	}
	bg := th.Style(EditorBG).BG
	hues := map[int]bool{}
	for i := range 12 {
		c := th.AnimatedAccent(float64(i)/12.0, 0, bg, 4.5)
		if r := Contrast(c, bg); r < 4.5 {
			t.Errorf("rgbhell phase %d/12: contrast %.2f < 4.5", i, r)
		}
		_, _, h := c.OKLCH()
		hues[int(h/60)] = true
	}
	if len(hues) < 5 {
		t.Errorf("rgbhell covered only %d/6 hue sextants: %v", len(hues), hues)
	}
}

func TestBeerBubblesAndCatParadeAreInBoundsNonOverlappingAndDeterministic(t *testing.T) {
	if got := BeerBubbles(0.5, 0, 3); len(got) != 0 {
		t.Errorf("BeerBubbles(span=0) = %v, want empty", got)
	}
	if got := CatParade(0.5, 4, 5, 2); len(got) != 0 {
		t.Errorf("CatParade(span < catWidth) = %v, want empty", got)
	}

	seenStages := map[int]bool{}
	seenCatPos := map[int]bool{}
	for _, phase := range []float64{0.0, 0.15, 0.35, 0.55, 0.75, 0.9} {
		bubbles := BeerBubbles(phase, 18, 4)
		if len(bubbles) != 4 {
			t.Fatalf("phase %.2f: BeerBubbles len = %d, want 4", phase, len(bubbles))
		}
		used := map[int]bool{}
		for _, b := range bubbles {
			if b.Pos < 0 || b.Pos >= 18 {
				t.Errorf("phase %.2f: bubble pos %d out of [0, 18)", phase, b.Pos)
			}
			if used[b.Pos] {
				t.Errorf("phase %.2f: bubbles overlapped at %d", phase, b.Pos)
			}
			used[b.Pos] = true
			if b.Stage < 0 || b.Stage > 3 {
				t.Errorf("phase %.2f: bubble stage %d out of 0..3", phase, b.Stage)
			}
			seenStages[b.Stage] = true
		}

		cats := CatParade(phase, 24, 5, 2)
		if len(cats) == 0 {
			t.Fatalf("phase %.2f: CatParade returned no cats", phase)
		}
		for i, c := range cats {
			if c.Pos < 0 || c.Pos+5 > 24 {
				t.Errorf("phase %.2f: cat %d pos %d out of [0, 19]", phase, i, c.Pos)
			}
			if i == 0 {
				seenCatPos[c.Pos] = true
			}
			for j := i + 1; j < len(cats); j++ {
				if c.Pos < cats[j].Pos+5 && cats[j].Pos < c.Pos+5 {
					t.Errorf("phase %.2f: cats %d (%d) and %d (%d) overlapped", phase, i, c.Pos, j, cats[j].Pos)
				}
			}
		}
		// Deterministic check
		again := CatParade(phase, 24, 5, 2)
		if len(again) != len(cats) || again[0] != cats[0] {
			t.Errorf("CatParade not deterministic at phase %.2f", phase)
		}
	}
	if len(seenStages) < 3 {
		t.Errorf("BeerBubbles barely fizzed across phases: %v", seenStages)
	}
	if len(seenCatPos) < 4 {
		t.Errorf("CatParade barely moved across phases: %v", seenCatPos)
	}
}

func TestGlowColorLiftsAchromaticBaseWithZeroHueAccent(t *testing.T) {
	// Construct a theme whose Accent(0) is a vivid hue-0 (red/pink) color.
	th := Build(Spec{
		ID:           "zero-hue-test",
		Name:         "Zero Hue Test",
		Dark:         true,
		Background:   MustHex("#101010"),
		Foreground:   MustHex("#f0f0f0"),
		Accents:      []Color{FromOKLCH(0.65, 0.22, 0)},
		ExactAccents: true,
		Animation:    Animation{Kind: AnimGlow, PeriodMS: 2000, Intensity: 0.8},
	})
	gray := RGB(120, 120, 120)
	got := th.GlowColor(gray, th.Style(EditorBG).BG, 0.25, 3.0)
	_, ch, _ := got.OKLCH()
	if ch < 0.08 {
		t.Errorf("GlowColor(%s) stayed nearly grey (chroma %.3f); expected lifted chroma", gray, ch)
	}
}

func TestRegistryStepHandlesEmptyAndLargeNegativeOffsets(t *testing.T) {
	empty := &Registry{}
	if got := empty.Next("anything"); got != nil {
		t.Errorf("empty.Next = %v, want nil", got)
	}
	if got := empty.Prev("anything"); got != nil {
		t.Errorf("empty.Prev = %v, want nil", got)
	}

	reg := NewRegistry()
	if got := reg.step(DefaultID, -1000); got == nil {
		t.Errorf("step with large negative offset returned nil")
	}
}
