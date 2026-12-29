package testgames

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/adler32"
	"maps"
	"slices"
	"unicode/utf16"
)

// XP3Options says how an archive is written.
type XP3Options struct {
	Compress  bool
	Protected bool // the maker asked programs not to take it apart
	Scramble  bool // as a plug-in of the maker would
}

// Pack writes an archive of KiriKiri.
func Pack(files map[string]string, o XP3Options) string {
	le := binary.LittleEndian
	squeeze := func(b []byte) []byte {
		var out bytes.Buffer
		z := zlib.NewWriter(&out)
		z.Write(b)
		z.Close()
		return out.Bytes()
	}
	chunk := func(name string, data []byte) []byte {
		return append(le.AppendUint64([]byte(name), uint64(len(data))), data...)
	}
	out := le.AppendUint64([]byte(XP3), 0) // filled in below
	var index []byte
	for _, name := range slices.Sorted(maps.Keys(files)) {
		data := []byte(files[name])
		sum := adler32.Checksum(data)
		var flag, protected uint32
		stored := slices.Clone(data)
		if o.Compress {
			flag, stored = 1, squeeze(data)
		}
		if o.Scramble {
			for i := range stored {
				stored[i] ^= 0x55
			}
		}
		if o.Protected {
			protected = 1 << 31
		}
		wide := utf16.Encode([]rune(name))
		info := le.AppendUint32(nil, protected)
		info = le.AppendUint64(info, uint64(len(data)))
		info = le.AppendUint64(info, uint64(len(stored)))
		info = le.AppendUint16(info, uint16(len(wide)))
		for _, c := range append(wide, 0) {
			info = le.AppendUint16(info, c)
		}
		part := le.AppendUint32(nil, flag)
		part = le.AppendUint64(part, uint64(len(out)))
		part = le.AppendUint64(part, uint64(len(data)))
		part = le.AppendUint64(part, uint64(len(stored)))
		index = append(index, chunk("File", slices.Concat(chunk("info", info), chunk("segm", part), chunk("adlr", le.AppendUint32(nil, sum))))...)
		out = append(out, stored...)
	}
	le.PutUint64(out[len(XP3):], uint64(len(out)))
	if o.Compress {
		small := squeeze(index)
		out = append(out, 1)
		out = le.AppendUint64(out, uint64(len(small)))
		out = le.AppendUint64(out, uint64(len(index)))
		out = append(out, small...)
	} else {
		out = append(out, 0)
		out = le.AppendUint64(out, uint64(len(index)))
		out = append(out, index...)
	}
	return string(out)
}
