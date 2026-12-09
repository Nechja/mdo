package ui

import (
	"bytes"
	"image"
	_ "image/png"
	"strconv"
	"strings"
)

const sixelLevels = 6

func encodeSixel(data []byte, w, h int) string {
	if len(data) == 0 || w <= 0 || h <= 0 {
		return ""
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	src := img.Bounds()
	if src.Empty() {
		return ""
	}
	pixels := make([]int, w*h)
	used := map[int]bool{}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, a := img.At(src.Min.X+x*src.Dx()/w, src.Min.Y+y*src.Dy()/h).RGBA()
			if a < 0x8000 {
				pixels[y*w+x] = -1
				continue
			}
			idx := level(r)*sixelLevels*sixelLevels + level(g)*sixelLevels + level(b)
			pixels[y*w+x] = idx
			used[idx] = true
		}
	}
	var out strings.Builder
	out.WriteString("\x1bP0;1;0q\"1;1;" + strconv.Itoa(w) + ";" + strconv.Itoa(h))
	for idx := range sixelLevels * sixelLevels * sixelLevels {
		if !used[idx] {
			continue
		}
		r, g, b := idx/(sixelLevels*sixelLevels), idx/sixelLevels%sixelLevels, idx%sixelLevels
		out.WriteString("#" + strconv.Itoa(idx) + ";2;" + percent(r) + ";" + percent(g) + ";" + percent(b))
	}
	row := make([]byte, w)
	for band := 0; band < h; band += 6 {
		colours := map[int]bool{}
		for y := band; y < min(band+6, h); y++ {
			for x := 0; x < w; x++ {
				if p := pixels[y*w+x]; p >= 0 {
					colours[p] = true
				}
			}
		}
		first := true
		for idx := range sixelLevels * sixelLevels * sixelLevels {
			if !colours[idx] {
				continue
			}
			if !first {
				out.WriteByte('$')
			}
			first = false
			for x := 0; x < w; x++ {
				bits := 0
				for dy := 0; dy < 6 && band+dy < h; dy++ {
					if pixels[(band+dy)*w+x] == idx {
						bits |= 1 << dy
					}
				}
				row[x] = byte(63 + bits)
			}
			out.WriteString("#" + strconv.Itoa(idx))
			writeRuns(&out, row)
		}
		out.WriteByte('-')
	}
	out.WriteString("\x1b\\")
	return out.String()
}

func level(c uint32) int { return int(c>>8) * (sixelLevels - 1) / 255 }

func percent(l int) string { return strconv.Itoa(l * 100 / (sixelLevels - 1)) }

func writeRuns(out *strings.Builder, row []byte) {
	for i := 0; i < len(row); {
		j := i
		for j < len(row) && row[j] == row[i] {
			j++
		}
		if n := j - i; n > 3 {
			out.WriteString("!" + strconv.Itoa(n))
			out.WriteByte(row[i])
		} else {
			for range n {
				out.WriteByte(row[i])
			}
		}
		i = j
	}
}
