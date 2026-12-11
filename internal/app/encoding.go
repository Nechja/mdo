package app

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
	"unicode/utf8"

	"mdoffice/internal/ports"
)

type textEncoding int

const (
	utf8Text textEncoding = iota
	utf16LittleEndian
	utf16BigEndian
)

type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

func (e textEncoding) order() byteOrder {
	if e == utf16BigEndian {
		return binary.BigEndian
	}
	return binary.LittleEndian
}

func (e textEncoding) String() string {
	switch e {
	case utf16LittleEndian:
		return "UTF-16 LE"
	case utf16BigEndian:
		return "UTF-16 BE"
	}
	return "UTF-8"
}

func encodingOf(raw []byte) textEncoding {
	switch {
	case len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE && (len(raw) < 4 || raw[2] != 0 || raw[3] != 0):
		return utf16LittleEndian
	case len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF:
		return utf16BigEndian
	}
	return utf8Text
}

func decodeText(raw []byte) ([]byte, textEncoding, bool) {
	enc := encodingOf(raw)
	if enc == utf8Text {
		return raw, enc, true
	}
	body := raw[2:]
	if len(body)%2 != 0 {
		return raw, utf8Text, false
	}
	units := make([]uint16, len(body)/2)
	for i := range units {
		units[i] = enc.order().Uint16(body[2*i:])
	}
	runes := utf16.Decode(units)
	out := make([]byte, 0, len(runes))
	for _, r := range runes {
		out = utf8.AppendRune(out, r)
	}
	if !bytes.Equal(encodeText(out, enc), raw) {
		return raw, utf8Text, false
	}
	return out, enc, true
}

func encodeText(text []byte, enc textEncoding) []byte {
	if enc == utf8Text {
		return text
	}
	out := make([]byte, 2, 2+2*len(text))
	enc.order().PutUint16(out, 0xFEFF)
	for _, unit := range utf16.Encode([]rune(string(text))) {
		out = enc.order().AppendUint16(out, unit)
	}
	return out
}

type decodingFS struct{ ports.FS }

func (f decodingFS) ReadFile(p string) ([]byte, error) {
	data, err := f.FS.ReadFile(p)
	if err != nil {
		return nil, err
	}
	text, _, _ := decodeText(data)
	return text, nil
}
