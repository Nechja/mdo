package pixels

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"mdoffice/internal/core/theme"
)

const (
	MaxImportSide         = 2048
	MaxExportSide         = 8192
	DefaultImportColours  = 32
	DefaultAlphaThreshold = 128
)

var ErrImageTooLarge = errors.New("pixels: image is too large to import")

type ImportOptions struct {
	Width          int
	Height         int
	Palette        []PaletteEntry
	MaxColours     int
	AlphaThreshold int
}

func EncodePNG(c *Canvas, scale int) ([]byte, error) {
	scale = clampInt(scale, 1, max(1, MaxExportSide/max(c.width, c.height)))
	palette := make(color.Palette, len(c.palette))
	for i, entry := range c.palette {
		if entry.Transparent {
			palette[i] = color.NRGBA{}
			continue
		}
		palette[i] = color.NRGBA{entry.Colour.R, entry.Colour.G, entry.Colour.B, 0xFF}
	}
	img := image.NewPaletted(image.Rect(0, 0, c.width*scale, c.height*scale), palette)
	for y := 0; y < c.height*scale; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+c.width*scale]
		for x := range row {
			row[x] = c.pixels[(y/scale)*c.width+x/scale]
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

func PNGSize(data []byte) (width, height int, err error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	if config.Width < 1 || config.Height < 1 || config.Width > MaxImportSide || config.Height > MaxImportSide {
		return 0, 0, ErrImageTooLarge
	}
	return config.Width, config.Height, nil
}

type PNGInfo struct {
	Width   int
	Height  int
	Scale   int
	Colours int
}

func InspectPNG(data []byte) (PNGInfo, error) {
	width, height, err := PNGSize(data)
	if err != nil {
		return PNGInfo{}, err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return PNGInfo{}, err
	}
	return PNGInfo{Width: width, Height: height, Scale: BlockScale(img), Colours: opaqueColours(img, DefaultAlphaThreshold)}, nil
}

func pixelKey(img image.Image, x, y int) uint64 {
	r, g, b, a := img.At(x, y).RGBA()
	return uint64(r)<<48 | uint64(g)<<32 | uint64(b)<<16 | uint64(a)
}

func greatestDivisor(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func BlockScale(img image.Image) int {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	scale := greatestDivisor(width, height)
	for y := 0; y < height && scale > 1; y++ {
		previous := pixelKey(img, bounds.Min.X, bounds.Min.Y+y)
		for x := 1; x < width && scale > 1; x++ {
			current := pixelKey(img, bounds.Min.X+x, bounds.Min.Y+y)
			if current != previous {
				scale = greatestDivisor(scale, x)
			}
			previous = current
		}
	}
	for x := 0; x < width && scale > 1; x++ {
		previous := pixelKey(img, bounds.Min.X+x, bounds.Min.Y)
		for y := 1; y < height && scale > 1; y++ {
			current := pixelKey(img, bounds.Min.X+x, bounds.Min.Y+y)
			if current != previous {
				scale = greatestDivisor(scale, y)
			}
			previous = current
		}
	}
	return max(1, scale)
}

func opaqueColours(img image.Image, threshold int) int {
	bounds := img.Bounds()
	seen := make(map[color.NRGBA]bool)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			n := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if int(n.A) < threshold {
				continue
			}
			n.A = 0xFF
			seen[n] = true
			if len(seen) >= MaxPaletteSize {
				return len(seen)
			}
		}
	}
	return len(seen)
}

func FitSize(sourceWidth, sourceHeight, width, height int) (int, int) {
	if sourceWidth < 1 || sourceHeight < 1 || width < 1 || height < 1 {
		return max(1, width), max(1, height)
	}
	byWidth := max(1, (sourceHeight*width+sourceWidth/2)/sourceWidth)
	byHeight := max(1, (sourceWidth*height+sourceHeight/2)/sourceHeight)
	switch {
	case byWidth <= height && (byHeight > width || width*byWidth >= byHeight*height):
		return width, byWidth
	case byHeight <= width:
		return byHeight, height
	}
	return min(width, byHeight), min(height, byWidth)
}

func ImportPNG(data []byte, options ImportOptions) (*Canvas, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width < 1 || config.Height < 1 || config.Width > MaxImportSide || config.Height > MaxImportSide {
		return nil, ErrImageTooLarge
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return ImportImage(img, options)
}

func ImportImage(img image.Image, options ImportOptions) (*Canvas, error) {
	if img == nil {
		return nil, ErrImageTooLarge
	}
	bounds := img.Bounds()
	if bounds.Dx() < 1 || bounds.Dy() < 1 || bounds.Dx() > MaxImportSide || bounds.Dy() > MaxImportSide {
		return nil, ErrImageTooLarge
	}
	threshold := options.AlphaThreshold
	if threshold <= 0 {
		threshold = DefaultAlphaThreshold
	}
	if exact, ok := importPaletted(img, options, min(threshold, 255)); ok {
		return exact, nil
	}
	source := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(source, source.Bounds(), img, bounds.Min, draw.Src)
	width, height := importSize(bounds.Dx(), bounds.Dy(), options.Width, options.Height)
	colours, opaque := resampleImage(source, width, height, min(threshold, 255))
	if options.Palette != nil {
		return matchToPalette(width, height, colours, opaque, options.Palette), nil
	}
	return matchToGeneratedPalette(width, height, colours, opaque, options.MaxColours), nil
}

func importPaletted(img image.Image, options ImportOptions, threshold int) (*Canvas, bool) {
	paletted, ok := img.(*image.Paletted)
	bounds := img.Bounds()
	if !ok || options.Palette != nil || len(paletted.Palette) == 0 || len(paletted.Palette) >= MaxPaletteSize {
		return nil, false
	}
	width, height := importSize(bounds.Dx(), bounds.Dy(), options.Width, options.Height)
	step := bounds.Dx() / width
	if step < 1 || width*step != bounds.Dx() || height*step != bounds.Dy() || (step > 1 && BlockScale(img)%step != 0) {
		return nil, false
	}
	limit := options.MaxColours
	if limit <= 0 {
		limit = DefaultImportColours
	}
	entries := make([]PaletteEntry, len(paletted.Palette))
	opaque, transparent := 0, false
	for i, c := range paletted.Palette {
		n := color.NRGBAModel.Convert(c).(color.NRGBA)
		if int(n.A) < threshold {
			entries[i], transparent = PaletteEntry{Transparent: true}, true
			continue
		}
		entries[i] = PaletteEntry{Colour: theme.RGB(n.R, n.G, n.B)}
		opaque++
	}
	if opaque > limit {
		return nil, false
	}
	shift := uint8(0)
	if !transparent {
		shift = 1
	}
	canvas := NewWithPalette(width, height, entries)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			index := paletted.ColorIndexAt(bounds.Min.X+x*step, bounds.Min.Y+y*step)
			if int(index) >= len(entries) {
				return nil, false
			}
			canvas.pixels[y*canvas.width+x] = index + shift
		}
	}
	return canvas, true
}

func importSize(sourceWidth, sourceHeight, width, height int) (int, int) {
	switch {
	case width > 0 && height > 0:
	case width > 0:
		height = (sourceHeight*width + sourceWidth/2) / sourceWidth
	case height > 0:
		width = (sourceWidth*height + sourceHeight/2) / sourceHeight
	case sourceWidth >= sourceHeight && sourceWidth > MaxSide:
		width, height = MaxSide, (sourceHeight*MaxSide+sourceWidth/2)/sourceWidth
	case sourceHeight > MaxSide:
		width, height = (sourceWidth*MaxSide+sourceHeight/2)/sourceHeight, MaxSide
	default:
		width, height = sourceWidth, sourceHeight
	}
	return clampInt(width, 1, MaxSide), clampInt(height, 1, MaxSide)
}

func resampleImage(source *image.NRGBA, width, height, alphaThreshold int) ([]RGB, []bool) {
	sourceWidth, sourceHeight := source.Bounds().Dx(), source.Bounds().Dy()
	colours := make([]RGB, width*height)
	opaque := make([]bool, width*height)
	for y := 0; y < height; y++ {
		y0 := y * sourceHeight / height
		y1 := max(y0+1, (y+1)*sourceHeight/height)
		for x := 0; x < width; x++ {
			x0 := x * sourceWidth / width
			x1 := max(x0+1, (x+1)*sourceWidth/width)
			var red, green, blue, alpha, count int
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					offset := sy*source.Stride + sx*4
					a := int(source.Pix[offset+3])
					red += int(source.Pix[offset]) * a
					green += int(source.Pix[offset+1]) * a
					blue += int(source.Pix[offset+2]) * a
					alpha += a
					count++
				}
			}
			if alpha == 0 || alpha/count < alphaThreshold {
				continue
			}
			opaque[y*width+x] = true
			colours[y*width+x] = theme.RGB(uint8(red/alpha), uint8(green/alpha), uint8(blue/alpha))
		}
	}
	return colours, opaque
}

func matchToPalette(width, height int, colours []RGB, opaque []bool, palette []PaletteEntry) *Canvas {
	canvas := NewWithPalette(width, height, palette)
	nearest := make(map[RGB]uint8)
	for offset, colour := range colours {
		if !opaque[offset] {
			continue
		}
		index, known := nearest[colour]
		if !known {
			index = canvas.NearestColour(colour)
			nearest[colour] = index
		}
		canvas.pixels[offset] = index
	}
	return canvas
}

func matchToGeneratedPalette(width, height int, colours []RGB, opaque []bool, maxColours int) *Canvas {
	if maxColours <= 0 {
		maxColours = DefaultImportColours
	}
	visible := make([]RGB, 0, len(colours))
	for offset, colour := range colours {
		if opaque[offset] {
			visible = append(visible, colour)
		}
	}
	generated := Quantise(visible, maxColours)
	palette := make([]PaletteEntry, len(generated))
	for i, colour := range generated {
		palette[i] = PaletteEntry{Colour: colour}
	}
	return matchToPalette(width, height, colours, opaque, palette)
}
