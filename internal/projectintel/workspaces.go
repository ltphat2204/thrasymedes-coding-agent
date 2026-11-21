package projectintel

import (
	"encoding/json"
	"math/bits"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	patternLimit       = 128
	patternLengthLimit = 512
)

func npmPatterns(raw json.RawMessage) []string {
	var list []json.RawMessage
	if len(raw) > 0 && raw[0] == '{' {
		var object struct {
			Packages []json.RawMessage
		}
		if json.Unmarshal(raw, &object) != nil {
			return nil
		}
		list = object.Packages
	} else if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var patterns []string
	for _, value := range list {
		var pattern string
		if json.Unmarshal(value, &pattern) == nil && pattern != "" {
			patterns = append(patterns, pattern)
		}
	}
	return patterns
}

func pnpmPatterns(data []byte) []string {
	if data == nil {
		return nil
	}
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil {
		return nil
	}
	if len(doc.Content) == 0 || doc.Content[0].ShortTag() == "!!null" {
		return []string{"**"}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil
	}
	var list *yaml.Node
	for i := 0; i < len(root.Content); i += 2 {
		key := root.Content[i]
		if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
			// Never expand aliases or merges, or assume they omit packages.
			return nil
		}
		if key.Value == "packages" {
			if list != nil || root.Content[i+1].Kind != yaml.SequenceNode {
				return nil
			}
			list = root.Content[i+1]
		}
	}
	if list == nil {
		// An omitted packages list uses pnpm's default of all packages.
		return []string{"**"}
	}
	var patterns []string
	for _, item := range list.Content {
		if item.Kind != yaml.ScalarNode || item.ShortTag() != "!!str" {
			return nil
		}
		patterns = append(patterns, item.Value)
	}
	return patterns
}

// A bit at position i means components before i matched the path so far.
// Globstars can advance without consuming a directory or stay at their current
// position and consume one. Keeping a set of positions avoids backtracking.
type workspaceGlob struct {
	parts     []string
	positions uint64
	negative  bool
}

func (d *discovery) compilePatterns(patterns []string) []workspaceGlob {
	if len(patterns) > patternLimit {
		// A partial pattern set could omit an exclusion.
		d.Truncated = true
		return nil
	}
	var globs []workspaceGlob
	for _, raw := range patterns {
		if len(raw) > patternLengthLimit {
			d.Truncated = true
			return nil
		}
		pattern, negative := strings.CutPrefix(raw, "!")
		expanded, ok := expandAlternatives(pattern, patternLimit-len(globs))
		if !ok {
			// Never drop only part of an exclusion.
			d.Truncated = true
			return nil
		}
		for _, pattern := range expanded {
			pattern = strings.TrimRight(strings.TrimPrefix(pattern, "./"), "/")
			parts := strings.Split(pattern, "/")
			if len(parts) > depthLimit {
				d.Truncated = true
				return nil
			}
			valid := true
			for _, part := range parts {
				if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\\x00") {
					valid = false
					break
				}
				if _, err := path.Match(part, ""); err != nil {
					valid = false
					break
				}
			}
			if valid {
				g := workspaceGlob{parts: parts, negative: negative}
				g.positions = g.withGlobstarSuccessors(1)
				globs = append(globs, g)
			}
		}
	}
	return globs
}

// Expand comma alternatives before splitting into path components. The limit
// bounds the product of compound groups as well as a single large group.
func expandAlternatives(pattern string, limit int) ([]string, bool) {
	if limit < 1 {
		return nil, false
	}
	patterns := []string{pattern}
	for i := 0; i < len(patterns); {
		p := patterns[i]
		start, end, parts := braceAlternatives(p)
		if len(parts) == 0 {
			i++
			continue
		}
		if len(patterns)+len(parts)-1 > limit {
			return nil, false
		}
		patterns[i] = p[:start] + parts[0] + p[end+1:]
		for _, part := range parts[1:] {
			patterns = append(patterns, p[:start]+part+p[end+1:])
		}
	}
	return patterns, true
}

func braceAlternatives(s string) (int, int, []string) {
	start, last, depth := 0, 0, 0
	var parts []string
	var class bool
	for i, r := range s {
		if class {
			if r == ']' {
				class = false
			}
			continue
		}
		switch r {
		case '[':
			class = true
		case '{':
			if depth == 0 {
				start, last = i, i+1
				parts = nil
			}
			depth++
		case ',':
			if depth == 1 {
				parts = append(parts, s[last:i])
				last = i + 1
			}
		case '}':
			if depth > 0 {
				depth--
			}
			if depth == 0 && len(parts) != 0 {
				return start, i, append(parts, s[last:i])
			}
		}
	}
	return 0, 0, nil
}

func (g workspaceGlob) withGlobstarSuccessors(positions uint64) uint64 {
	for pending := positions; pending != 0; pending &= pending - 1 {
		i := bits.TrailingZeros64(pending)
		if i < len(g.parts) && g.parts[i] == "**" {
			next := uint64(1) << (i + 1)
			positions |= next
			pending |= next
		}
	}
	return positions
}

func advanceGlobs(globs []workspaceGlob, name string) []workspaceGlob {
	var next []workspaceGlob
	for _, g := range globs {
		var positions uint64
		for pending := g.positions & g.beforeEnd(); pending != 0; pending &= pending - 1 {
			i := bits.TrailingZeros64(pending)
			if g.parts[i] == "**" {
				positions |= uint64(1) << i
			} else if matched, _ := path.Match(g.parts[i], name); matched {
				positions |= uint64(1) << (i + 1)
			}
		}
		if positions != 0 {
			g.positions = g.withGlobstarSuccessors(positions)
			next = append(next, g)
		}
	}
	return next
}

func (g workspaceGlob) beforeEnd() uint64 {
	return (uint64(1) << len(g.parts)) - 1
}

func includesDir(globs []workspaceGlob) bool {
	included := false
	for _, g := range globs {
		if g.positions&^g.beforeEnd() != 0 {
			if g.negative {
				return false
			}
			included = true
		}
	}
	return included
}

func canDescend(globs []workspaceGlob) bool {
	descend := false
	for _, g := range globs {
		if g.negative {
			last := len(g.parts) - 1
			if g.parts[last] == "**" && g.positions&(uint64(1)<<last) != 0 {
				// A matched trailing globstar excludes this entire subtree.
				return false
			}
		} else if g.positions&g.beforeEnd() != 0 {
			descend = true
		}
	}
	return descend
}
