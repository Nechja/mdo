package imagecell

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io/fs"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

func solid(w, h int, c color.NRGBA) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func encodePNG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFitKeepsAspectWithSquarePixelsInHalfCells(t *testing.T) {
	cases := []struct {
		pw, ph, cols, rows int
		w, h               int
	}{
		{100, 100, 40, 40, 40, 20},
		{100, 100, 80, 10, 20, 10},
		{200, 50, 40, 40, 40, 5},
		{10, 10, 80, 40, 10, 5},
		{3, 3, 80, 40, 3, 2},
		{1000, 1, 40, 40, 40, 1},
		{1, 1000, 40, 40, 1, 40},
		{64, 32, 0, 10, 0, 0},
	}
	for _, c := range cases {
		im := FromImage(solid(c.pw, c.ph, color.NRGBA{A: 255}))
		w, h := im.Fit(c.cols, c.rows)
		if w != c.w || h != c.h {
			t.Errorf("%dx%d px in %dx%d cells = %dx%d, want %dx%d", c.pw, c.ph, c.cols, c.rows, w, h, c.w, c.h)
		}
		if w > c.cols || h > c.rows {
			t.Errorf("%dx%d px overflows %dx%d cells", c.pw, c.ph, c.cols, c.rows)
		}
	}
}

func TestCellsPutTopPixelInForegroundAndBottomInBackground(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 2, 3))
	red, green, blue := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 255, 0, 255}, color.NRGBA{0, 0, 255, 255}
	m.SetNRGBA(0, 0, red)
	m.SetNRGBA(1, 0, red)
	m.SetNRGBA(0, 1, green)
	m.SetNRGBA(1, 1, green)
	m.SetNRGBA(0, 2, blue)
	m.SetNRGBA(1, 2, blue)
	bg := color.RGBA{10, 20, 30, 255}
	cells := FromImage(m).Cells(10, 10, ModeTrueColor, bg)
	if len(cells) != 2 || len(cells[0]) != 2 {
		t.Fatalf("got %dx%d cells", len(cells), len(cells[0]))
	}
	if c := cells[0][1]; c.Text != UpperHalf || c.FG != (color.RGBA{255, 0, 0, 255}) || c.BG != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("first row cell = %+v", c)
	}
	if c := cells[1][0]; c.FG != (color.RGBA{0, 0, 255, 255}) || c.BG != bg {
		t.Errorf("the odd last pixel row should sit on the background: %+v", c)
	}
}

func TestTransparencyBlendsOntoTheBackground(t *testing.T) {
	bg := color.RGBA{200, 100, 0, 255}
	if got := Blend(color.NRGBA{0, 0, 255, 0}, bg); got != bg {
		t.Errorf("fully transparent = %v, want background %v", got, bg)
	}
	if got := Blend(color.NRGBA{0, 0, 255, 255}, bg); got != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("opaque = %v", got)
	}
	if got := Blend(color.NRGBA{0, 0, 255, 128}, bg); got != (color.RGBA{100, 50, 128, 255}) {
		t.Errorf("half = %v", got)
	}
}

func TestDownscaleAveragesAreasAndIgnoresColourOfTransparentPixels(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		m.SetNRGBA(0, y, color.NRGBA{255, 255, 255, 255})
		m.SetNRGBA(1, y, color.NRGBA{0, 0, 0, 255})
		m.SetNRGBA(2, y, color.NRGBA{255, 0, 0, 255})
		m.SetNRGBA(3, y, color.NRGBA{0, 255, 0, 0})
	}
	got := boxScale(m, 2, 1)
	if got[0] != (color.NRGBA{128, 128, 128, 255}) {
		t.Errorf("black and white average = %v", got[0])
	}
	if got[1] != (color.NRGBA{255, 0, 0, 128}) {
		t.Errorf("red beside a transparent green = %v, want pure red at half alpha", got[1])
	}
}

func TestHugeImagesAreShrunkOnDecodeKeepingAspect(t *testing.T) {
	im, err := Decode(bytes.NewReader(encodePNG(t, solid(2000, 500, color.NRGBA{9, 8, 7, 255}))))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := im.Size(); w != MaxSide || h != MaxSide/4 {
		t.Errorf("size after decode = %dx%d", w, h)
	}
	if w, h := im.SourceSize(); w != 2000 || h != 500 {
		t.Errorf("source size = %dx%d", w, h)
	}
	if c := im.At(100, 100); c != (color.NRGBA{9, 8, 7, 255}) {
		t.Errorf("colour after shrink = %v", c)
	}
}

func pngHeader(w, h uint32) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	chunk := make([]byte, 0, 17)
	chunk = append(chunk, "IHDR"...)
	chunk = binary.BigEndian.AppendUint32(chunk, w)
	chunk = binary.BigEndian.AppendUint32(chunk, h)
	chunk = append(chunk, 8, 6, 0, 0, 0)
	b.Write(binary.BigEndian.AppendUint32(nil, 13))
	b.Write(chunk)
	b.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(chunk)))
	return b.Bytes()
}

func TestDecodeRefusesTooManyPixelsBeforeDecoding(t *testing.T) {
	if w, h, _, err := DecodeConfig(bytes.NewReader(pngHeader(20000, 20000))); err != nil || w != 20000 || h != 20000 {
		t.Fatalf("the crafted header does not read as 20000x20000: %d %d %v", w, h, err)
	}
	if _, err := Decode(bytes.NewReader(pngHeader(20000, 20000))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("a 400 megapixel header gave %v, want ErrTooLarge", err)
	}
}

func TestAnimatedGIFUsesTheFirstFrame(t *testing.T) {
	pal := color.Palette{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}}
	first := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	second := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	for i := range second.Pix {
		second.Pix[i] = 1
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	im, err := Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	if c := im.At(1, 1); c != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("gif pixel = %v, want the first frame's red", c)
	}
}

func TestQuantizeTo256AndTo16(t *testing.T) {
	cases := []struct {
		c      color.RGBA
		i256   int
		i16    int
		reason string
	}{
		{color.RGBA{255, 0, 0, 255}, 196, 9, "pure red"},
		{color.RGBA{0, 0, 0, 255}, 16, 0, "black"},
		{color.RGBA{255, 255, 255, 255}, 231, 15, "white"},
		{color.RGBA{128, 128, 128, 255}, 244, 8, "mid grey prefers the grey ramp"},
		{color.RGBA{60, 60, 230, 255}, 62, 12, "bright blue"},
		{color.RGBA{0, 200, 0, 255}, 40, 2, "dark green"},
	}
	for _, c := range cases {
		if got := Index256(c.c); got != c.i256 {
			t.Errorf("%s: 256 index %d (%v), want %d (%v)", c.reason, got, Palette256[got], c.i256, Palette256[c.i256])
		}
		if got := Index16(c.c); got != c.i16 {
			t.Errorf("%s: 16 index %d, want %d", c.reason, got, c.i16)
		}
	}
	cells := FromImage(solid(1, 2, color.NRGBA{250, 5, 5, 255})).Cells(4, 4, Mode16, color.RGBA{A: 255})
	if cells[0][0].FG != Palette16[9] || cells[0][0].BG != Palette16[9] {
		t.Errorf("Mode16 cell = %+v", cells[0][0])
	}
}

func TestPlaceholderFramesTheLabelAndThePath(t *testing.T) {
	rows := Placeholder("A cat", "pics/cat.png", 40, 6, true)
	got := make([]string, len(rows))
	for i, r := range rows {
		got[i] = Text(r)
	}
	expect := []string{
		"+----------------+",
		"| [image: A cat] |",
		"| pics/cat.png   |",
		"+----------------+",
	}
	if len(got) != len(expect) {
		t.Fatalf("placeholder = %q", got)
	}
	for i := range expect {
		if got[i] != expect[i] {
			t.Errorf("row %d = %q, want %q", i, got[i], expect[i])
		}
	}
	narrow := Placeholder("A very long description", "", 12, 3, false)
	if s := Text(narrow[1]); s != "│ [image:… │" {
		t.Errorf("narrow = %q", s)
	}
	if one := Placeholder("x", "", 30, 1, false); len(one) != 1 {
		t.Errorf("one row = %d rows", len(one))
	}
}

type countingFS struct {
	fstest.MapFS
	reads int
}

func (c *countingFS) Stat(path string) (fs.FileInfo, error) { return c.MapFS.Stat(path) }

func (c *countingFS) ReadFile(path string) ([]byte, error) {
	c.reads++
	return c.MapFS.ReadFile(path)
}

func TestCacheReusesDecodesUntilModTimeOrSizeChanges(t *testing.T) {
	red := encodePNG(t, solid(4, 4, color.NRGBA{255, 0, 0, 255}))
	blue := encodePNG(t, solid(4, 4, color.NRGBA{0, 0, 255, 255}))
	when := time.Unix(1000, 0)
	src := &countingFS{MapFS: fstest.MapFS{"a.png": {Data: red, ModTime: when}}}
	c := NewCache(2)
	for range 3 {
		if _, err := c.Load(src, "a.png"); err != nil {
			t.Fatal(err)
		}
	}
	if src.reads != 1 {
		t.Fatalf("read %d times for an unchanged file", src.reads)
	}
	src.MapFS["a.png"] = &fstest.MapFile{Data: blue, ModTime: when.Add(time.Second)}
	im, _ := c.Load(src, "a.png")
	if im.At(0, 0) != (color.NRGBA{0, 0, 255, 255}) || src.reads != 2 {
		t.Fatalf("a newer file was not decoded again (reads %d)", src.reads)
	}
	bigger := encodePNG(t, solid(5, 4, color.NRGBA{0, 255, 0, 255}))
	src.MapFS["a.png"] = &fstest.MapFile{Data: bigger, ModTime: when.Add(time.Second)}
	if im, _ := c.Load(src, "a.png"); im.At(0, 0) != (color.NRGBA{0, 255, 0, 255}) {
		t.Fatal("a file with a new size but the same time was not decoded again")
	}
	src.MapFS["b.png"] = &fstest.MapFile{Data: red, ModTime: when}
	src.MapFS["c.png"] = &fstest.MapFile{Data: red, ModTime: when}
	c.Load(src, "b.png")
	c.Load(src, "c.png")
	if c.Len() != 2 {
		t.Fatalf("cache holds %d entries, limit 2", c.Len())
	}
	delete(src.MapFS, "c.png")
	if _, err := c.Load(src, "c.png"); err == nil {
		t.Fatal("a deleted file still loads from the cache")
	}
}

func TestPNGHasTheAskedSizeAndBlendsOntoTheBackground(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		m.SetNRGBA(x, 0, color.NRGBA{255, 0, 0, 255})
		m.SetNRGBA(x, 1, color.NRGBA{0, 0, 255, 0})
	}
	im := FromImage(m)
	bg := color.RGBA{10, 200, 30, 255}
	for _, size := range [][2]int{{2, 1}, {40, 20}, {2, 20}, {40, 1}} {
		out, err := png.Decode(bytes.NewReader(im.PNG(size[0], size[1], bg)))
		if err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		if b := out.Bounds(); b.Dx() != size[0] || b.Dy() != size[1] {
			t.Fatalf("PNG(%d, %d) is %dx%d", size[0], size[1], b.Dx(), b.Dy())
		}
	}
	out, _ := png.Decode(bytes.NewReader(im.PNG(40, 20, bg)))
	if r, g, b, a := out.At(5, 0).RGBA(); r>>8 != 255 || g>>8 != 0 || b>>8 != 0 || a>>8 != 255 {
		t.Errorf("top of the enlarged picture = %d %d %d %d, want opaque red", r>>8, g>>8, b>>8, a>>8)
	}
	if r, g, b, a := out.At(5, 19).RGBA(); r>>8 != 10 || g>>8 != 200 || b>>8 != 30 || a>>8 != 255 {
		t.Errorf("transparent bottom = %d %d %d %d, want the opaque background", r>>8, g>>8, b>>8, a>>8)
	}
	if im.PNG(0, 5, bg) != nil {
		t.Error("a zero-width PNG was encoded")
	}
}

func TestIDChangesWithContentSizeAndBackground(t *testing.T) {
	bg := color.RGBA{0, 0, 0, 255}
	red := FromImage(solid(8, 8, color.NRGBA{255, 0, 0, 255}))
	alsoRed := FromImage(solid(8, 8, color.NRGBA{255, 0, 0, 255}))
	blue := FromImage(solid(8, 8, color.NRGBA{0, 0, 255, 255}))
	base := red.ID(80, 40, bg)
	if base == 0 || base != alsoRed.ID(80, 40, bg) || base != red.ID(80, 40, bg) {
		t.Fatalf("equal pictures got different or zero ids")
	}
	for name, other := range map[string]uint32{
		"content":    blue.ID(80, 40, bg),
		"width":      red.ID(81, 40, bg),
		"height":     red.ID(80, 41, bg),
		"background": red.ID(80, 40, color.RGBA{255, 255, 255, 255}),
	} {
		if other == base {
			t.Errorf("the id does not change with the %s", name)
		}
	}
	done := make(chan uint32)
	for range 8 {
		go func() { done <- blue.ID(10, 10, bg) }()
	}
	first := <-done
	for range 7 {
		if <-done != first {
			t.Fatal("concurrent ids differ")
		}
	}
}

type gateFS struct {
	fstest.MapFS
	mu      sync.Mutex
	active  int
	peak    int
	entered chan struct{}
	release chan struct{}
}

func (g *gateFS) Stat(path string) (fs.FileInfo, error) { return g.MapFS.Stat(path) }

func (g *gateFS) ReadFile(path string) ([]byte, error) {
	g.mu.Lock()
	g.active++
	g.peak = max(g.peak, g.active)
	g.mu.Unlock()
	g.entered <- struct{}{}
	<-g.release
	g.mu.Lock()
	g.active--
	g.mu.Unlock()
	return g.MapFS.ReadFile(path)
}

func TestNoMoreThanTwoPicturesDecodeAtOnce(t *testing.T) {
	data := encodePNG(t, solid(4, 4, color.NRGBA{255, 0, 0, 255}))
	src := &gateFS{MapFS: fstest.MapFS{}, entered: make(chan struct{}, 8), release: make(chan struct{})}
	for _, name := range []string{"a.png", "b.png", "c.png", "d.png", "e.png"} {
		src.MapFS[name] = &fstest.MapFile{Data: data, ModTime: time.Unix(1, 0)}
	}
	c := NewCache(8)
	var wg sync.WaitGroup
	for name := range src.MapFS {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Load(src, name); err != nil {
				t.Error(err)
			}
		}()
	}
	for range len(src.MapFS) {
		<-src.entered
		src.mu.Lock()
		active := src.active
		src.mu.Unlock()
		if active > DecodeSlots {
			t.Errorf("%d decodes run at once, the cap is %d", active, DecodeSlots)
		}
		src.release <- struct{}{}
	}
	wg.Wait()
	if src.peak > DecodeSlots || src.peak == 0 {
		t.Fatalf("peak concurrent decodes %d, cap %d", src.peak, DecodeSlots)
	}
}

func TestPeekReturnsOnlyWhatTheCacheStillHolds(t *testing.T) {
	data := encodePNG(t, solid(4, 4, color.NRGBA{255, 0, 0, 255}))
	src := &countingFS{MapFS: fstest.MapFS{"a.png": {Data: data, ModTime: time.Unix(1, 0)}, "b.png": {Data: data, ModTime: time.Unix(1, 0)}}}
	c := NewCache(1)
	if _, ok := c.Peek("a.png"); ok {
		t.Fatal("peek found a picture that was never loaded")
	}
	loaded, _ := c.Load(src, "a.png")
	if im, ok := c.Peek("a.png"); !ok || im != loaded {
		t.Fatal("peek missed a cached picture")
	}
	c.Load(src, "b.png")
	if _, ok := c.Peek("a.png"); ok {
		t.Fatal("peek returned a picture the cache had evicted")
	}
	if src.reads != 2 {
		t.Fatalf("peek read the file: %d reads", src.reads)
	}
}

func TestAnEightThousandSquarePictureIsRefusedBeforeItIsDecoded(t *testing.T) {
	if _, err := Decode(bytes.NewReader(pngHeader(8000, 8000))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("an 8000×8000 header gave %v, want ErrTooLarge", err)
	}
	if peak := int64(DecodeSlots) * MaxSourcePixels * 4; peak > 300<<20 {
		t.Fatalf("decoding at most %d pictures of %d pixels can need %d MB", DecodeSlots, MaxSourcePixels, peak>>20)
	}
}
