package broker

import (
	"encoding/json"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/usecase/agent"
)

const (
	evidenceTool      = "read_evidence"
	evidencePageLimit = 4096
)

func evidenceDefinition() agent.Tool {
	return agent.Tool{
		Name:        evidenceTool,
		Description: "Read retained historical evidence without rerunning a tool. Pass a same-session result event ID, Code Mode trace ID, or completed project check run ID as reference. Start at offset 0 and follow evidence.next_offset until absent. Concatenate content fragments to recover the retained JSON document.",
		Schema: map[string]any{
			"type": "object", "required": []string{"reference", "offset"}, "additionalProperties": false,
			"properties": map[string]any{"reference": map[string]any{"type": "string"}, "offset": map[string]any{"type": "integer"}},
		},
	}
}

func (b *Workspace) readEvidence(args string) agent.ToolResult {
	ref, offset, ok := evidenceArgs(args)
	if !ok {
		return agent.ToolResult{Error: "read_evidence requires a reference and a non-negative integer offset"}
	}
	kind, doc, err := b.log.EvidenceDocument(ref, func(s string) string { return textsafe.Redact(s, b.secrets...) })
	if err != nil || textsafe.ContainsSecret(string(doc), b.secrets...) || textsafe.ContainsSecret(ref, b.secrets...) {
		return agent.ToolResult{Error: "retained evidence not found for that reference in this session"}
	}
	if offset >= len(doc) || !utf8.RuneStart(doc[offset]) {
		return agent.ToolResult{Error: "invalid evidence offset; use 0 or a returned next_offset"}
	}
	meta := &agent.EvidencePage{Reference: ref, Kind: kind, Offset: offset}
	result := agent.ToolResult{Evidence: meta}
	fits := func(end int) bool {
		result.Content = string(doc[offset:end])
		encoded, _ := json.Marshal(result)
		return len(encoded) <= evidencePageLimit
	}
	if len(doc)-offset <= evidencePageLimit && fits(len(doc)) {
		return result
	}
	// The outer result encodes the fragment as a JSON string. Account for
	// escaping and metadata together, only cutting at UTF-8 rune boundaries.
	var ends []int
	for i := offset + 1; i < len(doc) && i-offset <= evidencePageLimit; i++ {
		if utf8.RuneStart(doc[i]) {
			ends = append(ends, i)
		}
	}
	end := offset
	meta.NextOffset = &end
	firstTooLarge := sort.Search(len(ends), func(i int) bool {
		end = ends[i]
		return !fits(end)
	})
	end = ends[firstTooLarge-1] // A single rune plus the bounded metadata always fits.
	result.Content = string(doc[offset:end])
	return result
}

func evidenceArgs(args string) (string, int, bool) {
	if !utf8.ValidString(args) {
		return "", 0, false
	}
	d := json.NewDecoder(strings.NewReader(args))
	d.UseNumber()
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return "", 0, false
	}
	ref, offset := "", -1
	for range 2 {
		key, err := d.Token()
		if err != nil {
			return "", 0, false
		}
		value, err := d.Token()
		if err != nil {
			return "", 0, false
		}
		switch key {
		case "reference":
			s, ok := value.(string)
			if ref != "" || !ok || s == "" {
				return "", 0, false
			}
			ref = s
		case "offset":
			number, ok := value.(json.Number)
			n, err := strconv.Atoi(string(number))
			if offset >= 0 || !ok || err != nil || n < 0 {
				return "", 0, false
			}
			offset = n
		default:
			return "", 0, false
		}
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return "", 0, false
	}
	_, err := d.Token()
	return ref, offset, err == io.EOF && ref != "" && offset >= 0
}
