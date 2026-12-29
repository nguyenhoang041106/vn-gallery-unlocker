package tyrano

// The packing of LZString, which the engine uses for saves in the browser.
// A new letter is written out in full, every known piece as its number.

type bitWriter struct {
	out   []uint16
	word  uint16
	count int
}

// put writes a number, its lowest bit first.
func (w *bitWriter) put(v, bits int) {
	for ; bits > 0; bits-- {
		w.word = w.word<<1 | uint16(v&1)
		v >>= 1
		if w.count++; w.count == 16 {
			w.out = append(w.out, w.word)
			w.word, w.count = 0, 0
		}
	}
}

type piece struct {
	before int // the number of the piece without its last letter, or -1
	last   uint16
}

func compress(in []uint16) []uint16 {
	w := &bitWriter{}
	known := map[piece]int{}
	fresh := map[int]uint16{} // letters that are known but not written yet
	next, bits, left := 3, 2, 2
	step := func() {
		if left--; left == 0 {
			left = 1 << bits
			bits++
		}
	}
	write := func(number int) {
		if letter, ok := fresh[number]; ok {
			if letter < 256 {
				w.put(0, bits)
				w.put(int(letter), 8)
			} else {
				w.put(1, bits)
				w.put(int(letter), 16)
			}
			step()
			delete(fresh, number)
		} else {
			w.put(number, bits)
		}
		step()
	}
	at := -1
	for _, c := range in {
		alone, ok := known[piece{-1, c}]
		if !ok {
			alone = next
			next++
			known[piece{-1, c}] = alone
			fresh[alone] = c
		}
		if at == -1 {
			at = alone
			continue
		}
		if longer, ok := known[piece{at, c}]; ok {
			at = longer
			continue
		}
		write(at)
		known[piece{at, c}] = next
		next++
		at = alone
	}
	if at != -1 {
		write(at)
	}
	w.put(2, bits)
	// The engine's copy always ends with one more word, full or not.
	return append(w.out, w.word<<(16-w.count))
}

type bitReader struct {
	in []uint16
	at int
}

func (r *bitReader) take(bits int) (v int) {
	for i := range bits {
		if word := r.at / 16; word < len(r.in) && r.in[word]&(0x8000>>(r.at%16)) != 0 {
			v |= 1 << i
		}
		r.at++
	}
	return v
}

// decompress answers false when this was not packed by LZString.
func decompress(in []uint16) ([]uint16, bool) {
	const most = 256 << 20
	r := &bitReader{in: in}
	var out []uint16
	// Every piece is a part of what was already written: from, to.
	pieces := make([][2]int, 3)
	bits, left := 2, 1
	letter := func(kind int) {
		out = append(out, uint16(r.take(8+8*kind)))
	}
	switch kind := r.take(2); kind {
	case 0, 1:
		letter(kind)
	default:
		return nil, kind == 2
	}
	pieces = append(pieces, [2]int{0, 1})
	bits, left = 3, 4
	last := pieces[3]
	step := func() {
		if left--; left == 0 {
			left = 1 << bits
			bits++
		}
	}
	for r.at <= 16*len(in) && len(out) < most {
		number := r.take(bits)
		var now [2]int
		switch number {
		case 2:
			return out, r.at <= 16*len(in)
		case 0, 1:
			at := len(out)
			letter(number)
			now = [2]int{at, at + 1}
			pieces = append(pieces, now)
			step()
		default:
			at := len(out)
			switch {
			case number < len(pieces):
				p := pieces[number]
				out = append(out, out[p[0]:p[1]]...)
			case number == len(pieces):
				out = append(out, out[last[0]:last[1]]...)
				out = append(out, out[last[0]])
			default:
				return nil, false
			}
			now = [2]int{at, len(out)}
		}
		// The new piece is the one before with this one's first letter, and
		// that is just what stands in the text.
		pieces = append(pieces, [2]int{last[0], last[1] + 1})
		step()
		last = now
	}
	return nil, false
}
