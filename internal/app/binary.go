package app

import "unicode/utf8"

const (
	binarySample  = 64 << 10
	binaryPercent = 20
)

func looksBinary(data []byte) bool {
	sample := data[:min(len(data), binarySample)]
	bad := 0
	for i := 0; i < len(sample); {
		r, size := utf8.DecodeRune(sample[i:])
		if r == utf8.RuneError && size <= 1 && len(sample)-i >= utf8.UTFMax || controlByte(r) {
			bad += size
		}
		i += size
	}
	return bad*100 > len(sample)*binaryPercent
}

func controlByte(r rune) bool {
	switch r {
	case '\t', '\n', '\r', '\f', '\v', 0x1b:
		return false
	}
	return r < 0x20 || r == 0x7f
}
