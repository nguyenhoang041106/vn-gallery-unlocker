// Package names knows the names of marks and pictures that a gallery tool
// must leave alone, because they look like something paid, a code, an age
// check or a setting.
package names

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	paid  = regexp.MustCompile(`^(patreon|patrons?|supporters?|premium|paid|pay|purchased?|bought|buy|licen[sc]ed?|dlcs?|activated|activation|subscribers?|subscribed|donat(e|ed|or|ion)|donor|vip)$`)
	stuck = regexp.MustCompile(`patreon|premium|dlc|purchase|licen[sc]ed`) // also inside a word
	other = regexp.MustCompile(`^(password|passwd|passcode|codes?|serial|demo|trial|steam|cheats?|adults?|nsfw|sfw|age|censor(ed)?|uncensored|consent|explicit)$`)
)

// Paid reports whether a name looks like something paid.
func Paid(name string) bool { return any(name, paid) || stuck.MatchString(strings.ToLower(name)) }

// Mark reports whether a mark with this name may be more than a mark of a
// gallery.
func Mark(name string) bool { return Paid(name) || any(name, other) }

func any(name string, what *regexp.Regexp) bool {
	for _, w := range append(words(name, 1), words(name, 0)...) {
		if what.MatchString(w) {
			return true
		}
	}
	return false
}

// words cuts a name such as has_VIPPass or isDLC2 into its words. After some
// large letters the last of them can start the next word (VIPPass, last 1) or
// not (VIPpass, last 0).
func words(name string, last int) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
		}
		cur = nil
	}
	letters := []rune(name)
	for i, r := range letters {
		if !unicode.IsLetter(r) {
			flush()
			continue
		}
		up := unicode.IsUpper(r)
		switch {
		case i == 0:
		case up && unicode.IsLower(letters[i-1]),
			last == 1 && up && i+1 < len(letters) && unicode.IsLower(letters[i+1]),
			last == 0 && !up && len(cur) > 1 && unicode.IsUpper(letters[i-1]):
			flush()
		}
		cur = append(cur, r)
	}
	flush()
	return out
}
