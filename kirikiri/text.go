package kirikiri

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"
)

var ErrCompiled = errors.New("a script of the game is compiled")

// The letters of Japanese Windows that take two bytes, a row of 192 for each
// first byte.
//
//go:embed cp932.bin
var packed932 []byte

var table932 = sync.OnceValue(func() []uint16 {
	z, err := zlib.NewReader(bytes.NewReader(packed932))
	if err != nil {
		panic(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		panic(err)
	}
	return units(b)
})

func units(b []byte) []uint16 {
	out := make([]uint16, len(b)/2)
	for i := range out {
		out[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return out
}

func from932(b []byte) string {
	var out strings.Builder
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c < 0x80:
			out.WriteByte(c)
		case c >= 0xa1 && c <= 0xdf:
			out.WriteRune(0xff61 + rune(c) - 0xa1)
		default:
			row, r := int(c)-0x81, rune(0)
			if c >= 0xe0 {
				row = int(c) - 0xe0 + 31
			}
			if i+1 < len(b) && c > 0x80 && c < 0xfd && b[i+1] >= 0x40 {
				r = rune(table932()[row*192+int(b[i+1])-0x40])
			}
			if r == 0 {
				r = utf8.RuneError
			} else {
				i++
			}
			out.WriteRune(r)
		}
	}
	return out.String()
}

// Script turns a script into text, whatever letters it was written in.
func Script(b []byte) (string, error) {
	switch {
	case bytes.HasPrefix(b, []byte("TJS2100\x00")):
		return "", ErrCompiled
	case bytes.HasPrefix(b, []byte{0xfe, 0xfe}) && len(b) > 2 && b[2] != 2:
		return "", ErrLocked
	case bytes.HasPrefix(b, []byte{0xfe, 0xfe}), bytes.HasPrefix(b, []byte{0xff, 0xfe}):
		s, _, err := Decode(b)
		return s, err
	case utf8.Valid(b):
		return strings.TrimPrefix(string(b), "\ufeff"), nil
	}
	return from932(b), nil
}

// Decode reads a text that the engine wrote: 0 plain, 1 with the bits of
// every letter changed around, 2 compressed. The engine's source says that
// the second is not meant to protect anything; saves come in all three.
func Decode(b []byte) (text string, form int, err error) {
	if len(b) >= 5 && b[0] == 0xfe && b[1] == 0xfe {
		form, b = int(b[2]), b[3:]
		if form != 1 && form != 2 {
			return "", 0, ErrSave
		}
	}
	if len(b) < 2 || b[0] != 0xff || b[1] != 0xfe {
		return "", 0, ErrSave
	}
	b = b[2:]
	if form == 2 {
		if len(b) < 16 {
			return "", 0, ErrSave
		}
		full := binary.LittleEndian.Uint64(b[8:])
		if full > largest {
			return "", 0, ErrSave
		}
		if b, err = inflate(b[16:], full); err != nil {
			return "", 0, ErrSave
		}
	}
	if len(b)%2 != 0 {
		return "", 0, ErrSave
	}
	list := units(b)
	if form == 1 {
		for i, c := range list {
			list[i] = swap(c)
		}
	}
	text = string(utf16.Decode(list))
	if !slices.Equal(utf16.Encode([]rune(text)), list) {
		return "", 0, ErrSave // half a letter: it could not be written back as it was
	}
	return text, form, nil
}

func swap(c uint16) uint16 { return c&0xaaaa>>1 | c&0x5555<<1 }

// Encode writes a text the way the engine does.
func Encode(text string, form int) []byte {
	var body []byte
	for _, c := range utf16.Encode([]rune(text)) {
		if form == 1 {
			c = swap(c)
		}
		body = binary.LittleEndian.AppendUint16(body, c)
	}
	var out []byte
	if form != 0 {
		out = []byte{0xfe, 0xfe, byte(form)}
	}
	out = append(out, 0xff, 0xfe)
	if form == 2 {
		var small bytes.Buffer
		z := zlib.NewWriter(&small)
		z.Write(body)
		z.Close()
		out = binary.LittleEndian.AppendUint64(out, uint64(small.Len()))
		out = binary.LittleEndian.AppendUint64(out, uint64(len(body)))
		body = small.Bytes()
	}
	return append(out, body...)
}
