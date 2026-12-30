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
	other = regexp.MustCompile(`^(password|passwd|passcode|codes?|serial|demo|trial|steam|cheats?|adults?|nsfw|sfw|age|censor(ed)?|uncensored|consent|explicit)$`)
)

// Paid reports whether a name looks like something paid.
func Paid(name string) bool { return any(name, paid) }

// Mark reports whether a mark with this name may be more than a mark of a
// gallery.
func Mark(name string) bool { return any(name, paid) || any(name, other) }

func any(name string, what *regexp.Regexp) bool {
	for _, w := range words(name) {
		if what.MatchString(w) {
			return true
		}
	}
	return false
}

// words cuts a name such as has_VIPPass or isDLC2 into its words.
func words(name string) []string {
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
		if i > 0 && unicode.IsUpper(r) && (unicode.IsLower(letters[i-1]) || i+1 < len(letters) && unicode.IsLower(letters[i+1])) {
			flush()
		}
		cur = append(cur, r)
	}
	flush()
	return out
}
