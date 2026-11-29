package auth

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxDisplayName is the longest display name in runes.
const MaxDisplayName = 30

// CleanDisplayName trims a display name and checks it is 1-30 characters
// without control characters.
func CleanDisplayName(name string) (string, error) {
	if strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrDisplayNameControl
	}
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > MaxDisplayName {
		return "", ErrDisplayName
	}
	return name, nil
}
