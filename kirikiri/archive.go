// Package kirikiri reads the archives, scripts and shared saves of KiriKiri
// games made with KAG, and finds what their galleries ask for.
package kirikiri

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/adler32"
	"io"
	"strings"
	"unicode/utf16"
)

var (
	ErrLocked  = errors.New("the game's files were locked by its maker")
	ErrArchive = errors.New("an archive of the game is damaged or of an unknown kind")
)

const (
	mark    = "XP3\r\n \n\x1a\x8b\x67\x01"
	largest = 256 << 20 // of an index or a script
)

// Archive is a file with other files in it.
type Archive struct {
	r     io.ReaderAt
	size  int64
	names []string
	files map[string]entry
}

type entry struct {
	size  uint64
	sum   uint32
	parts []part
}

type part struct {
	packed           bool
	at, full, stored uint64
}

// Open reads the list of files. The archive may stand behind a program.
func Open(r io.ReaderAt, size int64) (*Archive, error) {
	a := &Archive{r: r, size: size, files: map[string]entry{}}
	start, err := a.find()
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	head := start + uint64(len(mark)) // where it says where the list is
	for range 100 {
		b, err := a.bytes(head, 8)
		if err != nil {
			return nil, err
		}
		at := start + le.Uint64(b)
		if b, err = a.bytes(at, 9); err != nil {
			return nil, err
		}
		flag, n := b[0], le.Uint64(b[1:])
		at += 9
		var list []byte
		if flag&7 == 1 {
			if b, err = a.bytes(at, 8); err == nil {
				list, err = a.unpack(at+8, n, le.Uint64(b))
			}
			at += 8
		} else if flag&7 == 0 {
			list, err = a.bytes(at, n)
		} else {
			err = ErrArchive
		}
		if err != nil {
			return nil, err
		}
		if err := a.list(list, start); err != nil {
			return nil, err
		}
		if flag&0x80 == 0 {
			return a, nil
		}
		head = at + n
	}
	return nil, ErrArchive
}

func (a *Archive) find() (uint64, error) {
	b, err := a.bytes(0, uint64(len(mark)))
	if err != nil {
		return 0, err
	}
	if string(b) == mark {
		return 0, nil
	}
	if b[0] != 'M' || b[1] != 'Z' {
		return 0, ErrArchive
	}
	const step = 1 << 20
	for at := int64(0); at < a.size; at += step {
		b := make([]byte, min(step+16, a.size-at))
		if _, err := a.r.ReadAt(b, at); err != nil && err != io.EOF {
			return 0, err
		}
		for i := 0; i < step && i+len(mark) <= len(b); i += 16 {
			if string(b[i:i+len(mark)]) == mark {
				return uint64(at) + uint64(i), nil
			}
		}
	}
	return 0, ErrArchive
}

func (a *Archive) bytes(at, n uint64) ([]byte, error) {
	if n > largest || at > uint64(a.size) || n > uint64(a.size)-at {
		return nil, ErrArchive
	}
	b := make([]byte, n)
	if _, err := a.r.ReadAt(b, int64(at)); err != nil && err != io.EOF {
		return nil, err
	}
	return b, nil
}

func (a *Archive) unpack(at, stored, full uint64) ([]byte, error) {
	b, err := a.bytes(at, stored)
	if err != nil {
		return nil, err
	}
	if full > largest {
		return nil, ErrArchive
	}
	return inflate(b, full)
}

func inflate(b []byte, full uint64) ([]byte, error) {
	z, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, ErrArchive
	}
	out, err := io.ReadAll(io.LimitReader(z, int64(full)+1))
	if err != nil || uint64(len(out)) != full {
		return nil, ErrArchive
	}
	return out, nil
}

// chunk takes the next named piece off a list.
func chunk(b []byte) (name string, data, rest []byte, ok bool) {
	if len(b) < 12 {
		return "", nil, nil, false
	}
	n := binary.LittleEndian.Uint64(b[4:])
	if n > uint64(len(b)-12) {
		return "", nil, nil, false
	}
	return string(b[:4]), b[12 : 12+n], b[12+n:], true
}

func (a *Archive) list(b []byte, start uint64) error {
	le := binary.LittleEndian
	for len(b) > 0 {
		name, file, rest, ok := chunk(b)
		if !ok {
			return ErrArchive
		}
		if b = rest; name != "File" {
			continue
		}
		var e entry
		title := ""
		for len(file) > 0 {
			kind, data, rest, ok := chunk(file)
			if !ok {
				return ErrArchive
			}
			file = rest
			switch {
			case kind == "info" && len(data) >= 22:
				if le.Uint32(data)>>31 == 1 {
					return ErrLocked
				}
				e.size = le.Uint64(data[4:])
				n := int(le.Uint16(data[20:]))
				if len(data) < 22+2*n {
					return ErrArchive
				}
				title = string(utf16.Decode(units(data[22 : 22+2*n])))
			case kind == "adlr" && len(data) >= 4:
				e.sum = le.Uint32(data)
			case kind == "segm":
				for ; len(data) >= 28; data = data[28:] {
					how := le.Uint32(data) & 7
					if how > 1 {
						return ErrArchive
					}
					e.parts = append(e.parts, part{how == 1, start + le.Uint64(data[4:]), le.Uint64(data[12:]), le.Uint64(data[20:])})
				}
			}
		}
		if title == "" {
			return ErrArchive
		}
		if _, twice := a.files[title]; !twice {
			a.names = append(a.names, title)
		}
		a.files[title] = e
	}
	return nil
}

// Names are the files in it, as they are written there.
func (a *Archive) Names() []string { return a.names }

// Read gives one file. A file that does not come out as it went in was
// encrypted, and is not opened.
func (a *Archive) Read(name string) ([]byte, error) {
	e, ok := a.files[name]
	if !ok || e.size > largest {
		return nil, ErrArchive
	}
	var out []byte
	for _, p := range e.parts {
		if p.full > e.size {
			return nil, ErrArchive
		}
		var b []byte
		var err error
		if p.packed {
			if b, err = a.unpack(p.at, p.stored, p.full); err == ErrArchive && p.at <= uint64(a.size) && p.stored <= uint64(a.size)-p.at {
				err = ErrLocked
			}
		} else {
			b, err = a.bytes(p.at, p.full)
		}
		if err != nil {
			return nil, err
		}
		if out = append(out, b...); uint64(len(out)) > e.size {
			return nil, ErrArchive
		}
	}
	if adler32.Checksum(out) != e.sum {
		return nil, ErrLocked
	}
	return out, nil
}

// Base is the name of a file without its folders, in small letters: the
// engine finds files that way.
func Base(name string) string {
	return strings.ToLower(name[strings.LastIndexAny(name, `/\>`)+1:])
}
