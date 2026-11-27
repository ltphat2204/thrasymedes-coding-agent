package toolbroker

import (
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// StringArgs rejects duplicate/null/extra fields, trailing data and malformed
// Unicode, including encoding/json replacement of malformed escaped runes.
func StringArgs(args string, names ...string) (map[string]string, error) {
	invalid := errors.New("invalid tool arguments")
	if !utf8.ValidString(args) {
		return nil, invalid
	}
	d := json.NewDecoder(strings.NewReader(args))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return nil, invalid
	}
	fields := make(map[string]string, len(names))
	for range names {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || !slices.Contains(names, name) {
			return nil, invalid
		}
		if _, exists := fields[name]; exists {
			return nil, invalid
		}
		token, err := d.Token()
		value, ok := token.(string)
		if err != nil || !ok || strings.ContainsRune(value, utf8.RuneError) {
			return nil, invalid
		}
		fields[name] = value
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return nil, invalid
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, invalid
	}
	return fields, nil
}
func stringArgs(args string, names ...string) (map[string]string, error) {
	return StringArgs(args, names...)
}
