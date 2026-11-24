// Package textsafe provides shared output sanitization, not input validation.
package textsafe

import (
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

func Redact(text string, secrets ...string) string {
	for _, secret := range secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "[REDACTED]")
		}
	}
	return text
}

func ContainsSecret(text string, secrets ...string) bool {
	for _, secret := range secrets {
		if secret != "" && strings.Contains(text, secret) {
			return true
		}
	}
	return false
}

// InspectEscapedJSON checks decoded keys and values, including overwritten
// duplicates. The caller separately checks raw input for literal credentials.
func InspectEscapedJSON(args string, hasSecret func(string) bool) (secret, malformed bool) {
	if !strings.ContainsRune(args, '\\') {
		return false, false
	}
	if !json.Valid([]byte(args)) {
		return false, true
	}
	d := json.NewDecoder(strings.NewReader(args))
	d.UseNumber()
	for {
		token, err := d.Token()
		if err != nil {
			return false, err != io.EOF
		}
		if text, ok := token.(string); ok && hasSecret(text) {
			return true, false
		}
	}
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
