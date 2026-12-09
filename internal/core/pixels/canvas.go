package pixels

import "slices"

type Canvas struct {
	width, height int
	pixels        []uint8
	palette       []PaletteEntry
	Meta          []string
}

func New(width, height int) *Canvas {
	return NewWithPalette(width, height, DefaultPalette())
}

func NewWithPalette(width, height int, palette []PaletteEntry) *Canvas {
	c := &Canvas{
		width:   clampInt(width, 1, MaxSide),
		height:  clampInt(height, 1, MaxSide),
		palette: normalisePalette(palette),
	}
	c.pixels = c.blankPixels(c.width, c.height)
	return c
}

func (c *Canvas) blankPixels(width, height int) []uint8 {
	pixels := make([]uint8, width*height)
	if transparent := c.TransparentIndex(); transparent != 0 {
		for i := range pixels {
			pixels[i] = transparent
		}
	}
	return pixels
}

func (c *Canvas) Width() int { return c.width }

func (c *Canvas) Height() int { return c.height }

func (c *Canvas) Bounds() Rect { return Rect{0, 0, c.width, c.height} }

func (c *Canvas) Contains(p Point) bool {
	return p.X >= 0 && p.Y >= 0 && p.X < c.width && p.Y < c.height
}

func (c *Canvas) At(x, y int) uint8 {
	if x < 0 || y < 0 || x >= c.width || y >= c.height {
		return c.TransparentIndex()
	}
	return c.pixels[y*c.width+x]
}

func (c *Canvas) Set(x, y int, index uint8) bool {
	if x < 0 || y < 0 || x >= c.width || y >= c.height || int(index) >= len(c.palette) {
		return false
	}
	c.pixels[y*c.width+x] = index
	return true
}

func (c *Canvas) Clone() *Canvas {
	return &Canvas{
		width:   c.width,
		height:  c.height,
		pixels:  slices.Clone(c.pixels),
		palette: slices.Clone(c.palette),
		Meta:    slices.Clone(c.Meta),
	}
}

func (c *Canvas) Equal(other *Canvas) bool {
	if c == nil || other == nil {
		return c == other
	}
	return c.width == other.width && c.height == other.height &&
		slices.Equal(c.pixels, other.pixels) &&
		equalPalettes(c.palette, other.palette) &&
		slices.Equal(c.Meta, other.Meta)
}

func (c *Canvas) Palette() []PaletteEntry { return slices.Clone(c.palette) }

func (c *Canvas) PaletteSize() int { return len(c.palette) }

func (c *Canvas) Entry(index uint8) (PaletteEntry, bool) {
	if int(index) >= len(c.palette) {
		return PaletteEntry{}, false
	}
	return c.palette[index], true
}

func (c *Canvas) IsTransparent(index uint8) bool {
	return int(index) >= len(c.palette) || c.palette[index].Transparent
}

func (c *Canvas) TransparentIndex() uint8 {
	for i, entry := range c.palette {
		if entry.Transparent {
			return uint8(i)
		}
	}
	return 0
}

func (c *Canvas) FindColour(colour RGB) (uint8, bool) {
	for i, entry := range c.palette {
		if !entry.Transparent && entry.Colour == colour {
			return uint8(i), true
		}
	}
	return 0, false
}

func (c *Canvas) NearestColour(colour RGB) uint8 {
	best, bestDistance := c.TransparentIndex(), -1.0
	for i, entry := range c.palette {
		if entry.Transparent {
			continue
		}
		if entry.Colour == colour {
			return uint8(i)
		}
		if d := Distance(colour, entry.Colour); bestDistance < 0 || d < bestDistance {
			best, bestDistance = uint8(i), d
		}
	}
	return best
}

func (c *Canvas) usedKeys() map[rune]bool {
	used := make(map[rune]bool, len(c.palette))
	for _, entry := range c.palette {
		used[entry.Key] = true
	}
	return used
}

func (c *Canvas) AdoptPaletteNames(previous []PaletteEntry) {
	entries := slices.Clone(c.palette)
	taken := make([]bool, len(previous))
	adopted := make([]bool, len(entries))
	keys := make(map[rune]bool)
	for i, entry := range entries {
		for j, old := range previous {
			if taken[j] || old.Transparent != entry.Transparent || !old.Transparent && old.Colour != entry.Colour {
				continue
			}
			entries[i].Key, entries[i].Name = old.Key, old.Name
			taken[j], adopted[i], keys[old.Key] = true, true, true
			break
		}
	}
	for i := range entries {
		if !adopted[i] && keys[entries[i].Key] {
			entries[i].Key = 0
		}
	}
	c.palette = normalisePalette(entries)
}

func (c *Canvas) AddColour(colour RGB) (uint8, bool) {
	if len(c.palette) >= MaxPaletteSize {
		return 0, false
	}
	c.palette = append(c.palette, PaletteEntry{Key: freeKey(c.usedKeys(), 0), Colour: colour})
	return uint8(len(c.palette) - 1), true
}

func (c *Canvas) SetColour(index uint8, colour RGB) bool {
	if int(index) >= len(c.palette) || c.palette[index].Transparent {
		return false
	}
	c.palette[index].Colour = colour
	return true
}

func (c *Canvas) SetKey(index uint8, key rune) bool {
	if int(index) >= len(c.palette) || !ValidKey(key) {
		return false
	}
	if c.palette[index].Key == key {
		return true
	}
	if c.usedKeys()[key] {
		return false
	}
	c.palette[index].Key = key
	return true
}

func (c *Canvas) SetName(index uint8, name string) bool {
	if int(index) >= len(c.palette) {
		return false
	}
	c.palette[index].Name = cleanName(name)
	return true
}

func (c *Canvas) transparentCount() int {
	count := 0
	for _, entry := range c.palette {
		if entry.Transparent {
			count++
		}
	}
	return count
}

func (c *Canvas) RemoveColour(index uint8) bool {
	if int(index) >= len(c.palette) {
		return false
	}
	if c.palette[index].Transparent && c.transparentCount() == 1 {
		return false
	}
	c.palette = slices.Delete(c.palette, int(index), int(index)+1)
	transparent := c.TransparentIndex()
	for i, pixel := range c.pixels {
		switch {
		case pixel == index:
			c.pixels[i] = transparent
		case pixel > index:
			c.pixels[i] = pixel - 1
		}
	}
	return true
}

func (c *Canvas) ColourUsage() []int {
	usage := make([]int, len(c.palette))
	for _, pixel := range c.pixels {
		if int(pixel) < len(usage) {
			usage[pixel]++
		}
	}
	return usage
}

func (c *Canvas) RemoveUnusedColours() int {
	usage := c.ColourUsage()
	removed := 0
	for i := len(usage) - 1; i >= 0; i-- {
		if usage[i] == 0 && !c.palette[i].Transparent && c.RemoveColour(uint8(i)) {
			removed++
		}
	}
	return removed
}

func (c *Canvas) SwapPaletteEntries(i, j uint8) bool {
	if int(i) >= len(c.palette) || int(j) >= len(c.palette) {
		return false
	}
	if i == j {
		return true
	}
	c.palette[i], c.palette[j] = c.palette[j], c.palette[i]
	c.exchangePixels(i, j)
	return true
}

func (c *Canvas) exchangePixels(i, j uint8) Rect {
	changed := Rect{}
	for offset, pixel := range c.pixels {
		switch pixel {
		case i:
			c.pixels[offset] = j
		case j:
			c.pixels[offset] = i
		default:
			continue
		}
		changed = changed.Union(Rect{offset % c.width, offset / c.width, 1, 1})
	}
	return changed
}

func (c *Canvas) ExchangeColours(i, j uint8) Rect {
	if int(i) >= len(c.palette) || int(j) >= len(c.palette) || i == j {
		return Rect{}
	}
	return c.exchangePixels(i, j)
}

func (c *Canvas) ReplaceColour(from, to uint8) Rect {
	if int(from) >= len(c.palette) || int(to) >= len(c.palette) || from == to {
		return Rect{}
	}
	changed := Rect{}
	for offset, pixel := range c.pixels {
		if pixel == from {
			c.pixels[offset] = to
			changed = changed.Union(Rect{offset % c.width, offset / c.width, 1, 1})
		}
	}
	return changed
}

func (c *Canvas) RemapPalette(colours []RGB) Rect {
	targets := distinctColours(colours)
	if len(targets) == 0 {
		return Rect{}
	}
	if len(targets) > MaxPaletteSize-1 {
		targets = targets[:MaxPaletteSize-1]
	}
	transparent := c.palette[c.TransparentIndex()]
	transparent.Colour = RGB{}
	mapping := make([]uint8, len(c.palette))
	inherited := make([]rune, len(targets))
	closest := make([]float64, len(targets))
	for i, entry := range c.palette {
		if entry.Transparent {
			continue
		}
		target := NearestColour(entry.Colour, targets)
		mapping[i] = uint8(target + 1)
		distance := Distance(entry.Colour, targets[target])
		if entry.Key != transparent.Key && (inherited[target] == 0 || distance < closest[target]) {
			inherited[target], closest[target] = entry.Key, distance
		}
	}
	used := map[rune]bool{transparent.Key: true}
	for _, key := range inherited {
		used[key] = true
	}
	palette := make([]PaletteEntry, 0, len(targets)+1)
	palette = append(palette, transparent)
	names := NamedEntries(targets)
	for i, colour := range targets {
		key := inherited[i]
		if key == 0 {
			key = freeKey(used, 0)
			used[key] = true
		}
		palette = append(palette, PaletteEntry{Key: key, Colour: colour, Name: names[i].Name})
	}
	c.palette = palette
	for offset, pixel := range c.pixels {
		c.pixels[offset] = mapping[pixel]
	}
	return c.Bounds()
}

func distinctColours(colours []RGB) []RGB {
	seen := make(map[RGB]bool, len(colours))
	distinct := make([]RGB, 0, len(colours))
	for _, colour := range colours {
		if !seen[colour] {
			seen[colour] = true
			distinct = append(distinct, colour)
		}
	}
	return distinct
}

func (c *Canvas) Region(r Rect) *Canvas {
	r = limitRect(r)
	region := &Canvas{
		width:   clampInt(r.W, 1, MaxSide),
		height:  clampInt(r.H, 1, MaxSide),
		palette: slices.Clone(c.palette),
	}
	region.pixels = region.blankPixels(region.width, region.height)
	region.Blit(c, Point{-r.X, -r.Y}, false)
	return region
}

func (c *Canvas) Blit(source *Canvas, at Point, skipTransparent bool) Rect {
	if source == nil {
		return Rect{}
	}
	target := Rect{at.X, at.Y, source.width, source.height}.Intersect(c.Bounds())
	transparent := c.TransparentIndex()
	changed := Rect{}
	for y := target.Y; y < target.Bottom(); y++ {
		for x := target.X; x < target.Right(); x++ {
			pixel := source.pixels[(y-at.Y)*source.width+(x-at.X)]
			if c.IsTransparent(pixel) {
				if skipTransparent {
					continue
				}
				if int(pixel) >= len(c.palette) {
					pixel = transparent
				}
			}
			offset := y*c.width + x
			if c.pixels[offset] != pixel {
				c.pixels[offset] = pixel
				changed = changed.Union(Rect{x, y, 1, 1})
			}
		}
	}
	return changed
}

func (c *Canvas) Fingerprint() uint64 {
	const prime = 1099511628211
	hash := uint64(14695981039346656037)
	mix := func(value uint64) { hash = (hash ^ value) * prime }
	mix(uint64(c.width))
	mix(uint64(c.height))
	for _, pixel := range c.pixels {
		mix(uint64(pixel))
	}
	for _, entry := range c.palette {
		mix(uint64(entry.Colour.R)<<16 | uint64(entry.Colour.G)<<8 | uint64(entry.Colour.B))
		if entry.Transparent {
			mix(1)
		}
	}
	return hash
}
