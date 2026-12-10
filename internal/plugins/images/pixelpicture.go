package images

import (
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const (
	pixelPictureScale   = 8
	maxPixelPictureNote = 64 << 10
)

type pixelPicture string

func mayHoldDrawing(file string, info fs.FileInfo) bool {
	return strings.EqualFold(filepath.Ext(file), ".md") && info.Size() <= maxPixelPictureNote
}

func firstDrawing(src ports.FS, note string) (*px.Canvas, bool) {
	data, err := src.ReadFile(note)
	if err != nil || !strings.Contains(string(data), "```"+px.BlockLanguage) {
		return nil, false
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for _, b := range px.FindBlocks(lines) {
		if canvas, _ := px.ParseLines(b.Body(lines)); canvas != nil && canvas.Width() > 0 && canvas.Height() > 0 {
			return canvas, true
		}
	}
	return nil, false
}

func pixelPictureItem(src ports.FS, abs, rel string) (plugin.PickItem, bool) {
	if _, ok := firstDrawing(src, abs); !ok {
		return plugin.PickItem{}, false
	}
	stem := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	return plugin.PickItem{
		Label: stem, Detail: "pixel picture · " + rel, FilterText: rel,
		Icon: icons.Image, HasIcon: true, Data: pixelPicture(abs),
	}, true
}

func pixelPreview(src ports.FS, note string) []string {
	canvas, ok := firstDrawing(src, note)
	if !ok {
		return []string{"No drawing in this note"}
	}
	size := strconv.Itoa(canvas.Width()) + "×" + strconv.Itoa(canvas.Height()) + " px"
	return []string{"Pixel picture, " + size, "", "Enter saves it as a PNG in " + assetsFolder + "/ and links it here."}
}

func (p *Plugin) insertPixelPicture(d plugin.Document, note string) {
	if d.Untitled() {
		p.h.Toast(plugin.ToastWarn, "Save the note first, so the picture has a folder to go in")
		return
	}
	canvas, ok := firstDrawing(p.h.FS(), note)
	if !ok {
		p.h.Toast(plugin.ToastWarn, "That note has no drawing to insert")
		return
	}
	data, err := px.EncodePNG(canvas, pixelPictureScale)
	if err != nil {
		p.h.Toast(plugin.ToastError, "Save the picture as a PNG: "+err.Error())
		return
	}
	stem := strings.TrimSuffix(filepath.Base(note), filepath.Ext(note))
	target, _, err := p.storeInAssets(d, stem+".png", data)
	if err != nil {
		p.h.Toast(plugin.ToastError, "Save the picture as a PNG: "+err.Error())
		return
	}
	p.insertPicture(d, target)
	p.recheckAll()
	p.h.Toast(plugin.ToastSuccess, "Saved "+stem+" as a PNG in "+assetsFolder+"/ · insert it again after editing the drawing")
}
