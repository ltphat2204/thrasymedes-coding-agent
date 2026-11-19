// Package textsafe provides shared output sanitization, not input validation.
package textsafe

import (
	"strings"
	"unicode/utf8"
)

func Redact(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[REDACTED]")
}

// CapUTF8 bounds already valid UTF-8 without cutting a rune in half.
func CapUTF8(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	for !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit], true
}
