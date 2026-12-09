package pixels

import (
	"mdoffice/internal/core/theme"
	"sort"
)

type weightedColour struct {
	colour RGB
	count  int
}

type colourBox struct {
	colours []weightedColour
	total   int
	channel int
	spread  int
}

func channelValue(c RGB, channel int) int {
	switch channel {
	case 0:
		return int(c.R)
	case 1:
		return int(c.G)
	}
	return int(c.B)
}

func newColourBox(colours []weightedColour) colourBox {
	box := colourBox{colours: colours}
	for _, weighted := range colours {
		box.total += weighted.count
	}
	for channel := 0; channel < 3; channel++ {
		low, high := 255, 0
		for _, weighted := range colours {
			value := channelValue(weighted.colour, channel)
			low, high = min(low, value), max(high, value)
		}
		if high-low > box.spread {
			box.channel, box.spread = channel, high-low
		}
	}
	return box
}

func (b colourBox) split() (colourBox, colourBox) {
	sort.SliceStable(b.colours, func(i, j int) bool {
		return channelValue(b.colours[i].colour, b.channel) < channelValue(b.colours[j].colour, b.channel)
	})
	cut, running := 1, 0
	for i, weighted := range b.colours[:len(b.colours)-1] {
		running += weighted.count
		cut = i + 1
		if running*2 >= b.total {
			break
		}
	}
	return newColourBox(b.colours[:cut]), newColourBox(b.colours[cut:])
}

func (b colourBox) average() RGB {
	var red, green, blue int
	for _, weighted := range b.colours {
		red += int(weighted.colour.R) * weighted.count
		green += int(weighted.colour.G) * weighted.count
		blue += int(weighted.colour.B) * weighted.count
	}
	half := b.total / 2
	return theme.RGB(uint8((red+half)/b.total), uint8((green+half)/b.total), uint8((blue+half)/b.total))
}

func Quantise(pixels []RGB, maxColours int) []RGB {
	maxColours = clampInt(maxColours, 1, MaxPaletteSize-1)
	positions := make(map[RGB]int)
	var histogram []weightedColour
	for _, colour := range pixels {
		position, seen := positions[colour]
		if !seen {
			position = len(histogram)
			positions[colour] = position
			histogram = append(histogram, weightedColour{colour: colour})
		}
		histogram[position].count++
	}
	if len(histogram) <= maxColours {
		colours := make([]RGB, len(histogram))
		for i, weighted := range histogram {
			colours[i] = weighted.colour
		}
		return colours
	}
	boxes := []colourBox{newColourBox(histogram)}
	for len(boxes) < maxColours {
		widest, score := -1, 0
		for i, box := range boxes {
			if len(box.colours) > 1 && box.spread*box.total > score {
				widest, score = i, box.spread*box.total
			}
		}
		if widest < 0 {
			break
		}
		left, right := boxes[widest].split()
		boxes[widest] = left
		boxes = append(boxes, right)
	}
	averages := make([]RGB, len(boxes))
	for i, box := range boxes {
		averages[i] = box.average()
	}
	return distinctColours(averages)
}
