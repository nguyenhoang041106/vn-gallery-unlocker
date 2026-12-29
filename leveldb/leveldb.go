// Package leveldb reads a LevelDB database, the way browsers keep what a
// page saves, and makes one more log file that adds entries to it. The
// files that are there are never changed: LevelDB itself reads every newer
// log file the next time it opens the database.
package leveldb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"slices"
	"strconv"
	"strings"
)

var (
	ErrDamaged = errors.New("the browser storage of the game is damaged or was cut off")
	ErrUnknown = errors.New("the browser storage of the game is of a kind this tool does not know")
)

// Entry is one key with its value.
type Entry struct {
	Key   string
	Value []byte
}

type version struct {
	sequence uint64
	deleted  bool
	value    []byte
}

// DB is a database as it was when it was opened.
type DB struct {
	entries  map[string]version
	sequence uint64 // of the newest change
	next     uint64 // the number for the next file
}

var le = binary.LittleEndian

// Open reads a whole database out of the files of its folder. Anything
// that is not exactly right is an error.
func Open(files map[string][]byte) (*DB, error) {
	db := &DB{entries: map[string]version{}}
	current, ok := strings.CutSuffix(string(files["CURRENT"]), "\n")
	manifest := files[current]
	if !ok || !strings.HasPrefix(current, "MANIFEST-") || manifest == nil {
		return nil, ErrDamaged
	}
	s := state{tables: map[[2]uint64]bool{}}
	if err := records(manifest, s.edit); err != nil {
		return nil, err
	}
	if s.order != "leveldb.BytewiseComparator" {
		return nil, ErrUnknown
	}
	db.sequence, db.next = s.sequence, s.next
	var logs []uint64
	for name := range files {
		stem, ending, _ := strings.Cut(name, ".")
		if ending == "" {
			stem = strings.TrimPrefix(name, "MANIFEST-")
		}
		n, err := strconv.ParseUint(stem, 10, 63)
		if err != nil {
			continue
		}
		db.next = max(db.next, n+1)
		if ending == "log" && (n >= s.log || n == s.before) {
			logs = append(logs, n)
		}
	}
	for t := range s.tables {
		data := files[fmt.Sprintf("%06d.ldb", t[1])]
		if data == nil {
			data = files[fmt.Sprintf("%06d.sst", t[1])]
		}
		if err := db.table(data); err != nil {
			return nil, err
		}
	}
	slices.Sort(logs)
	for _, n := range logs {
		if err := records(files[fmt.Sprintf("%06d.log", n)], db.batch); err != nil {
			return nil, err
		}
	}
	return db, nil
}

// All gives every entry that is there.
func (db *DB) All() map[string][]byte {
	out := make(map[string][]byte, len(db.entries))
	for key, v := range db.entries {
		if !v.deleted {
			out[key] = v.value
		}
	}
	return out
}

// Add answers the name and the content of the new file.
func (db *DB) Add(entries []Entry) (string, []byte) {
	batch := le.AppendUint64(nil, db.sequence+1)
	batch = le.AppendUint32(batch, uint32(len(entries)))
	for _, e := range entries {
		batch = append(batch, 1)
		batch = binary.AppendUvarint(batch, uint64(len(e.Key)))
		batch = append(batch, e.Key...)
		batch = binary.AppendUvarint(batch, uint64(len(e.Value)))
		batch = append(batch, e.Value...)
	}
	return fmt.Sprintf("%06d.log", db.next), record(batch)
}

func (db *DB) see(key string, v version) {
	db.sequence = max(db.sequence, v.sequence)
	if old, ok := db.entries[key]; !ok || v.sequence >= old.sequence {
		db.entries[key] = v
	}
}

// batch takes one written batch: changes that were made at once.
func (db *DB) batch(data []byte) error {
	if len(data) < 12 {
		return ErrDamaged
	}
	c := cursor{data: data[12:]}
	sequence, count := le.Uint64(data), le.Uint32(data[8:])
	for i := range uint64(count) {
		kind := c.byte()
		key := string(c.bytes())
		v := version{sequence: sequence + i, deleted: kind == 0}
		if kind == 1 {
			v.value = c.bytes()
		}
		if c.bad || kind > 1 {
			return ErrDamaged
		}
		db.see(key, v)
	}
	if len(c.data) != 0 {
		return ErrDamaged
	}
	return nil
}

// state is what the manifest tells about the other files.
type state struct {
	order       string
	log, before uint64
	next        uint64
	sequence    uint64
	tables      map[[2]uint64]bool // level and number
}

func (s *state) edit(data []byte) error {
	c := cursor{data: data}
	for len(c.data) > 0 && !c.bad {
		switch c.number() {
		case 1:
			s.order = string(c.bytes())
		case 2:
			s.log = c.number()
		case 9:
			s.before = c.number()
		case 3:
			s.next = c.number()
		case 4:
			s.sequence = c.number()
		case 5:
			c.number()
			c.bytes()
		case 6:
			delete(s.tables, [2]uint64{c.number(), c.number()})
		case 7:
			s.tables[[2]uint64{c.number(), c.number()}] = true
			c.number()
			c.bytes()
			c.bytes()
		default:
			return ErrUnknown
		}
	}
	if c.bad {
		return ErrDamaged
	}
	return nil
}

// table reads one sorted table.
func (db *DB) table(data []byte) error {
	const foot = 48
	if len(data) < foot || le.Uint64(data[len(data)-8:]) != 0xdb4775248b80fb57 {
		return ErrDamaged
	}
	c := cursor{data: data[len(data)-foot:]}
	c.number() // where the filters are
	c.number()
	index, err := block(data, &c)
	if err != nil {
		return err
	}
	return each(index, func(_ []byte, at []byte) error {
		part, err := block(data, &cursor{data: at})
		if err != nil {
			return err
		}
		return each(part, func(key, value []byte) error {
			if len(key) < 8 {
				return ErrDamaged
			}
			mark := le.Uint64(key[len(key)-8:])
			if mark&0xff > 1 {
				return ErrDamaged
			}
			db.see(string(key[:len(key)-8]), version{mark >> 8, mark&0xff == 0, slices.Clone(value)})
			return nil
		})
	})
}

// block takes the part of a table that a handle points to.
func block(table []byte, handle *cursor) ([]byte, error) {
	from, size := handle.number(), handle.number()
	all := uint64(len(table))
	if handle.bad || from > all || size > all || from+size+5 > all {
		return nil, ErrDamaged
	}
	data := table[from : from+size]
	if le.Uint32(table[from+size+1:]) != sum(table[from:from+size+1]) {
		return nil, ErrDamaged
	}
	switch table[from+size] {
	case 0:
		return data, nil
	case 1:
		return unsnappy(data)
	}
	return nil, ErrUnknown
}

// each goes through a block. A key is written as how much it shares with
// the one before and the rest.
func each(block []byte, do func(key, value []byte) error) error {
	if len(block) < 4 {
		return ErrDamaged
	}
	restarts := uint64(le.Uint32(block[len(block)-4:]))
	if restarts*4+4 > uint64(len(block)) {
		return ErrDamaged
	}
	c := cursor{data: block[:uint64(len(block))-4-restarts*4]}
	var key []byte
	for len(c.data) > 0 {
		shared, own, size := c.number(), c.number(), c.number()
		if shared > uint64(len(key)) {
			return ErrDamaged
		}
		key = append(slices.Clone(key[:shared]), c.take(own)...)
		value := c.take(size)
		if c.bad {
			return ErrDamaged
		}
		if err := do(key, value); err != nil {
			return err
		}
	}
	return nil
}

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// sum is LevelDB's check number: a CRC-32C, turned and moved.
func sum(data []byte) uint32 {
	c := crc32.Checksum(data, castagnoli)
	return (c>>15 | c<<17) + 0xa282ead8
}

const (
	blockSize = 32 << 10
	header    = 7
)

// records reads a log: blocks of 32 KB with records in them, a long one in
// several parts.
func records(data []byte, do func([]byte) error) error {
	var long []byte
	open := false
	for part := range slices.Chunk(data, blockSize) {
		for len(part) >= header {
			size, kind := int(le.Uint16(part[4:])), part[6]
			if kind == 0 && size == 0 {
				break // room that was kept free
			}
			if header+size > len(part) || le.Uint32(part) != sum(part[6:header+size]) {
				return ErrDamaged
			}
			if first := kind == 1 || kind == 2; kind > 4 || first == open {
				return ErrDamaged
			}
			long = append(long, part[header:header+size]...)
			part = part[header+size:]
			if open = kind == 2 || kind == 3; !open {
				if err := do(long); err != nil {
					return err
				}
				long = nil
			}
		}
		if slices.ContainsFunc(part, func(b byte) bool { return b != 0 }) && len(part) < header {
			return ErrDamaged
		}
	}
	if open {
		return ErrDamaged
	}
	return nil
}

// record writes a log that holds one record.
func record(data []byte) []byte {
	var out []byte
	for first := true; first || len(data) > 0; first = false {
		size := min(len(data), blockSize-header)
		kind := byte(3)
		switch {
		case first && size == len(data):
			kind = 1
		case first:
			kind = 2
		case size == len(data):
			kind = 4
		}
		body := append([]byte{kind}, data[:size]...)
		out = le.AppendUint32(out, sum(body))
		out = le.AppendUint16(out, uint16(size))
		out = append(out, body...)
		data = data[size:]
	}
	return out
}

// unsnappy unpacks Snappy, the packing used in tables.
func unsnappy(in []byte) ([]byte, error) {
	c := cursor{data: in}
	size := c.number()
	if c.bad || size > 256<<20 {
		return nil, ErrDamaged
	}
	out := make([]byte, 0, min(size, 1<<20))
	for len(c.data) > 0 {
		tag := uint64(c.byte())
		if tag&3 == 0 {
			n := tag >> 2
			if n >= 60 {
				n = c.little(int(n - 59))
			}
			out = append(out, c.take(n+1)...)
		} else {
			n, back := tag>>2+1, uint64(0)
			switch tag & 3 {
			case 1:
				n, back = tag>>2&7+4, tag>>5<<8|c.little(1)
			case 2:
				back = c.little(2)
			case 3:
				back = c.little(4)
			}
			if back == 0 || back > uint64(len(out)) {
				return nil, ErrDamaged
			}
			for range n {
				out = append(out, out[uint64(len(out))-back])
			}
		}
		if c.bad || uint64(len(out)) > size {
			return nil, ErrDamaged
		}
	}
	if uint64(len(out)) != size {
		return nil, ErrDamaged
	}
	return out, nil
}

// cursor takes numbers and pieces off the front. After a mistake it is bad
// and gives only nothing.
type cursor struct {
	data []byte
	bad  bool
}

func (c *cursor) take(n uint64) []byte {
	if c.bad || n > uint64(len(c.data)) {
		c.bad = true
		c.data = nil
		return nil
	}
	out := c.data[:n]
	c.data = c.data[n:]
	return out
}

func (c *cursor) byte() byte {
	if b := c.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (c *cursor) little(n int) (v uint64) {
	for i, b := range c.take(uint64(n)) {
		v |= uint64(b) << (8 * i)
	}
	return v
}

func (c *cursor) number() uint64 {
	v, n := binary.Uvarint(c.data)
	if n <= 0 {
		c.take(uint64(len(c.data)) + 1)
		return 0
	}
	c.data = c.data[n:]
	return v
}

func (c *cursor) bytes() []byte { return c.take(c.number()) }
