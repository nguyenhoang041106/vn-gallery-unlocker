package nscripter

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrArchive means that a picture archive could not be read.
var ErrArchive = errors.New("one of the game's own archives is damaged or of a kind this tool does not know")

var archives = regexp.MustCompile(`(?i)^(arc\d*\.(nsa|sar)|\d\d\.ns2)$`)

// List names every file of a game, loose ones and those in its archives.
// extra is a second folder with archives, if the script names one.
func List(dir, extra string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			return nil // what the tool may not read it cannot count
		}
		if name, err := filepath.Rel(dir, path); err == nil && e.Type().IsRegular() {
			out = append(out, filepath.ToSlash(name))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	folders := []string{dir}
	if extra != "" {
		folders = append(folders, filepath.Join(dir, extra))
	}
	for _, folder := range folders {
		list, _ := os.ReadDir(folder)
		for _, e := range list {
			if !archives.MatchString(e.Name()) || !e.Type().IsRegular() {
				continue
			}
			names, err := archive(filepath.Join(folder, e.Name()))
			if err != nil {
				return nil, err
			}
			out = append(out, names...)
		}
	}
	return out, nil
}

// archive reads the list of files at the start of an archive.
func archive(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ns2":
		return newest(r)
	case ".nsa":
		return list(r, 13) // how it is squeezed, where, how long, and how long after that
	}
	return list(r, 8)
}

func list(r *bufio.Reader, rest int) ([]string, error) {
	head := make([]byte, 6)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, ErrArchive
	}
	var out []string
	for range binary.BigEndian.Uint16(head) {
		name, err := until(r, 0)
		if err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(r, make([]byte, rest)); err != nil {
			return nil, ErrArchive
		}
		out = append(out, name)
	}
	return out, nil
}

// newest reads the kind that says only where its list ends: names in quote
// marks, each with a length, and one more byte.
func newest(r *bufio.Reader) ([]string, error) {
	head := make([]byte, 4)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, ErrArchive
	}
	var out []string
	for left := int64(binary.LittleEndian.Uint32(head)) - 5; left > 0; {
		if c, err := r.ReadByte(); err != nil || c != '"' {
			return nil, ErrArchive
		}
		name, err := until(r, '"')
		if err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(r, head); err != nil {
			return nil, ErrArchive
		}
		out = append(out, name)
		left -= int64(len(name)) + 6
	}
	return out, nil
}

// until reads a name; the engines have room for 255 letters.
func until(r *bufio.Reader, end byte) (string, error) {
	var name []byte
	for len(name) < 256 {
		c, err := r.ReadByte()
		if err != nil {
			break
		}
		if c == end {
			return string(name), nil
		}
		name = append(name, c)
	}
	return "", ErrArchive
}
