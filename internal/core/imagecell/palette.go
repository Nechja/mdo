package imagecell

import "image/color"

var cubeLevels = [6]uint8{0, 95, 135, 175, 215, 255}

var Palette16 = [16]color.RGBA{
	{0, 0, 0, 255}, {205, 0, 0, 255}, {0, 205, 0, 255}, {205, 205, 0, 255},
	{0, 0, 238, 255}, {205, 0, 205, 255}, {0, 205, 205, 255}, {229, 229, 229, 255},
	{127, 127, 127, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}, {255, 255, 0, 255},
	{92, 92, 255, 255}, {255, 0, 255, 255}, {0, 255, 255, 255}, {255, 255, 255, 255},
}

var Palette256 = func() [256]color.RGBA {
	var p [256]color.RGBA
	copy(p[:16], Palette16[:])
	for i := range 216 {
		p[16+i] = color.RGBA{cubeLevels[i/36], cubeLevels[i/6%6], cubeLevels[i%6], 255}
	}
	for i := range 24 {
		v := uint8(8 + 10*i)
		p[232+i] = color.RGBA{v, v, v, 255}
	}
	return p
}()

func cubeStep(v uint8) int {
	switch {
	case v < 48:
		return 0
	case v < 115:
		return 1
	}
	return min(5, (int(v)-35)/40)
}

func Index256(c color.RGBA) int {
	r, g, b := cubeStep(c.R), cubeStep(c.G), cubeStep(c.B)
	cube := 16 + 36*r + 6*g + b
	mean := (int(c.R) + int(c.G) + int(c.B)) / 3
	grey := 232 + min(23, max(0, (mean-3)/10))
	if distance(c, Palette256[grey]) < distance(c, Palette256[cube]) {
		return grey
	}
	return cube
}

func Index16(c color.RGBA) int {
	best, bestD := 0, int(^uint(0)>>1)
	for i, p := range Palette16 {
		if d := distance(c, p); d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func distance(a, b color.RGBA) int {
	rm := (int(a.R) + int(b.R)) / 2
	dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
	return ((512+rm)*dr*dr)>>8 + 4*dg*dg + ((767-rm)*db*db)>>8
}
