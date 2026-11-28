package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/usecase/agent"
)

// TraceDetail is a bounded page of public tool/Code Mode evidence. It excludes
// model envelopes, opaque continuations and all unrelated journal records.
type TraceDetail struct {
	Reference, Text string
	NextOffset      int
	More            bool
}

// tracePage retains at most limit bytes, including when skipping a large
// source/result. It never concatenates the complete trace or result first.
type tracePage struct {
	skip, limit   int
	text          strings.Builder
	more, invalid bool
}

func (p *tracePage) add(text string) {
	if p.more || p.invalid {
		return
	}
	if p.skip >= len(text) {
		p.skip -= len(text)
		return
	}
	if p.skip > 0 {
		if !utf8.RuneStart(text[p.skip]) {
			p.invalid = true
			return
		}
		text = text[p.skip:]
		p.skip = 0
	}
	prefix, cut := textsafe.CapUTF8(text, p.limit-p.text.Len())
	p.text.WriteString(prefix)
	p.more = cut
}

// InspectTrace reads only from the selected, already-held session snapshot.
// The controller must serialize it with Turn. Unknown starts remain unknown;
// looking at a trace does not invoke a model tool or append an inspection task.
func (s *Session) InspectTrace(reference string, offset, limit int) (TraceDetail, error) {
	out := TraceDetail{Reference: reference}
	if offset < 0 || limit < 4 || limit > InspectionPageBytes {
		return out, errors.New("trace offset must be nonnegative and page size between 4 and 4096 bytes")
	}
	v, err := inspectionView(s.Log)
	if err != nil {
		return out, err
	}
	index := -1
	for i, e := range v.events {
		if e.ID == reference && (e.Type == "tool.started" || e.Type == "code.run") {
			index = i
			break
		}
	}
	if index < 0 {
		return out, errors.New("tool or Code Mode reference not found in the selected session")
	}
	p := tracePage{skip: offset, limit: limit}
	add := func(text string) { p.add(s.Redact(text)) }
	result := func(raw json.RawMessage, codeFinish bool) error {
		var m agent.Message
		if codeFinish {
			m.Result = &agent.ToolResult{}
			if err := json.Unmarshal(raw, m.Result); err != nil {
				return err
			}
		} else if err := json.Unmarshal(raw, &m); err != nil {
			return err
		}
		if m.Result == nil {
			return invalidLog
		}
		r := m.Result
		add("recorded result\n")
		add(r.Content)
		add("\n")
		if r.Error != "" {
			add("error: ")
			add(r.Error)
			add("\n")
		}
		if r.Truncated {
			add("Output truncated at execution; this page is not the complete external output.\n")
		}
		if r.Code != nil {
			add("Code Mode reference: " + r.Code.TraceID + " · status: " + r.Code.Status + "\n")
		}
		if r.Check != nil {
			add("Check status: " + r.Check.Status + "\n")
		}
		return nil
	}
	start := v.events[index]
	add("Reference: " + reference + "\n")
	if start.Type == "tool.started" {
		var call agent.Call
		if err := json.Unmarshal(start.Data, &call); err != nil {
			return out, err
		}
		add("Tool: " + call.Name + "\nArguments: ")
		add(call.Arguments)
		add("\n")
		found := false
		for _, e := range v.events[index+1:] {
			if e.Type == "tool.completed" && e.Parent == reference {
				found = true
				if err := result(e.Data, false); err != nil {
					return out, err
				}
				break
			}
		}
		if !found {
			add("unknown: started without a recorded result; no success or retry inferred.\n")
		}
	} else {
		var script string
		if err := json.Unmarshal(start.Data, &script); err != nil {
			return out, err
		}
		add("Code Mode script: " + script + "\n")
		for _, e := range v.events[:index] {
			if e.ID == script && e.Type == "code.saved" {
				var source string
				if err := json.Unmarshal(e.Data, &source); err != nil {
					return out, err
				}
				add("Source:\n")
				add(source)
				add("\n")
				break
			}
		}
		related := map[string]bool{reference: true}
		finished := false
		for _, e := range v.events[index+1:] {
			if p.more {
				break
			}
			if !related[e.Parent] {
				continue
			}
			switch e.Type {
			case "code.call", "code.tool.started":
				related[e.ID] = true
				var c agent.Call
				if err := json.Unmarshal(e.Data, &c); err != nil {
					return out, err
				}
				add(fmt.Sprintf("%s %s: %s\n", e.Type, e.ID, c.Name))
				add(c.Arguments)
				add("\n")
			case "code.approval.requested", "code.approval.decided":
				related[e.ID] = true
				add(e.Type + "\n")
			case "code.tool.completed", "code.finished":
				related[e.ID] = true
				if err := result(e.Data, e.Type == "code.finished"); err != nil {
					return out, err
				}
				if e.Type == "code.finished" {
					finished = true
				}
			}
		}
		if !finished && !p.more {
			add("unknown: no recorded Code Mode finish; nested starts without results are unknown.\n")
		}
	}
	if p.invalid || p.skip != 0 {
		return out, errors.New("trace offset is outside the detail or splits UTF-8")
	}
	out.Text = p.text.String()
	out.NextOffset = offset + len(out.Text)
	out.More = p.more
	return out, nil
}
