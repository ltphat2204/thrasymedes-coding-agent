// Package mcp defines the exact connection and inventory covered by a grant.
package mcp

import (
	"encoding/json"
	"regexp"
)

type Config struct {
	Command []string `json:"command,omitempty"`
	URL     string   `json:"url,omitempty"`
}

type Grant struct {
	Server string                     `json:"server"`
	Config Config                     `json:"config"`
	Tools  map[string]json.RawMessage `json:"tools"`
}

var serverName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$`)

func ValidServerName(name string) bool { return serverName.MatchString(name) }
