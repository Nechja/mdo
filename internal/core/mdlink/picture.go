package mdlink

import "path/filepath"

var wikiPictureFolders = []string{"assets", "attachments", "images"}

func PictureCandidates(noteDir, vaultRoot, target string, wiki bool) []string {
	if filepath.IsAbs(target) {
		return []string{filepath.Clean(target), filepath.Join(vaultRoot, target)}
	}
	out := []string{filepath.Join(noteDir, target), filepath.Join(vaultRoot, target)}
	if wiki {
		for _, dir := range wikiPictureFolders {
			out = append(out, filepath.Join(noteDir, dir, target), filepath.Join(vaultRoot, dir, target))
		}
	}
	return out
}
