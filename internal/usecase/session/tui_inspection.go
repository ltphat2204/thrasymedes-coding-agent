package session

import (
	"encoding/json"
	"errors"
	"sort"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/usecase/agent"
)

const InspectionPageBytes = 4096
const InspectionPageItems = 20

// Prefer a read-only, shallow immutable snapshot where the adapter supplies it.
// The fallback retains compatibility with independently supplied journal ports.
func inspectionView(j Journal) (*EvidenceView, error) {
	if source, ok := j.(interface{ InspectionView() *EvidenceView }); ok {
		return source.InspectionView(), nil
	}
	return evidenceView(j)
}

// ContextInspection describes the currently loaded session, not a fresh
// inventory scan. ProviderUsage is the latest recorded response, not a total.
// A nil usage or field means unknown, never zero.
type ContextInspection struct {
	SessionID                 string
	EstimatedInput, SoftLimit int
	Budget                    agent.ContextBudget
	EstimateNote              string
	Contributors              []ContextContributor
	ActiveSkill, MCPResources string
	ProviderUsage             *agent.Usage
	UsageSource               string
}

// InspectContext reads under the caller's existing session ownership. Like
// Turn/Compact it must be serialized by the controller; it never reopens the
// journal, releases its lock, loads resources or calls a provider.
func (s *Session) InspectContext() (ContextInspection, error) {
	out := ContextInspection{SessionID: s.ID(), Budget: s.Budget, SoftLimit: s.Budget.SoftLimit(), ActiveSkill: s.inspectionSkill,
		MCPResources: "unknown: active MCP resources are not projected; saved grants are not activity",
		EstimateNote: "Local stored-context estimate, not provider usage; excludes a new instruction and per-turn dynamic evidence."}
	if out.ActiveSkill == "" {
		out.ActiveSkill = "none explicitly selected in this invocation; historical selection unknown"
	}
	history, _, err := s.Log.ContextHistory()
	if err != nil {
		return out, err
	}
	for kind, size := range agent.InputContributors(agent.ModelRequest{Instructions: agent.CodingInstructions + s.Guidance, History: history, Tools: s.Tools.Tools()}) {
		out.Contributors = append(out.Contributors, ContextContributor{Kind: kind, EstimatedInput: size})
		out.EstimatedInput += size
	}
	sort.Slice(out.Contributors, func(i, j int) bool { return out.Contributors[i].Kind < out.Contributors[j].Kind })
	view, err := inspectionView(s.Log)
	if err != nil {
		return out, err
	}
	for i := len(view.events) - 1; i >= 0; i-- {
		e := view.events[i]
		if e.Type != "model.response" {
			continue
		}
		var response struct {
			Usage       *agent.Usage `json:"usage"`
			UsageSource string       `json:"usage_source"`
		}
		if err := json.Unmarshal(e.Data, &response); err != nil {
			return out, err
		}
		out.ProviderUsage = response.Usage
		out.UsageSource, _ = textsafe.CapUTF8(s.Redact(response.UsageSource), 256)
		break
	}
	return out, nil
}

// TraceReference identifies a durable direct tool start or Code Mode run.
type TraceReference struct{ ID, Tool string }
type TraceReferences struct {
	References []TraceReference
	Next       string
}

func inspectionLimit(n int) (int, error) {
	if n < 1 || n > InspectionPageItems {
		return 0, errors.New("inspection limit must be between 1 and 20")
	}
	return n, nil
}

// InspectTraces returns newest-first references before a prior page cursor.
func (s *Session) InspectTraces(before string, limit int) (TraceReferences, error) {
	out := TraceReferences{}
	if _, err := inspectionLimit(limit); err != nil {
		return out, err
	}
	v, err := inspectionView(s.Log)
	if err != nil {
		return out, err
	}
	eligible := before == ""
	for i := len(v.events) - 1; i >= 0; i-- {
		e := v.events[i]
		if !eligible {
			if e.ID == before {
				eligible = true
			}
			continue
		}
		if e.Type != "tool.started" && e.Type != "code.run" {
			continue
		}
		if len(out.References) == limit {
			out.Next = out.References[len(out.References)-1].ID
			break
		}
		name := "Code Mode"
		if e.Type == "tool.started" {
			var c agent.Call
			if err := json.Unmarshal(e.Data, &c); err != nil {
				return out, err
			}
			name, _ = textsafe.CapUTF8(s.Redact(c.Name), 128)
		}
		out.References = append(out.References, TraceReference{e.ID, name})
	}
	if !eligible {
		return out, errors.New("unknown trace cursor")
	}
	return out, nil
}

type ChildInspection struct {
	ID, Status       string
	ControllerActive bool
	ControllerKnown  bool // Unreadable evidence does not prove an inactive controller.
}
type ChildInspections struct {
	Children []ChildInspection
	Next     string
}

// InspectChildren reads an independent valid-prefix snapshot. Unlike the held
// context/trace queries it may run during a turn: no mutable Journal or broker
// state is read, no writer lock is acquired or surrendered.
func (s *Session) InspectChildren(before string, limit int) (ChildInspections, error) {
	if _, err := inspectionLimit(limit); err != nil {
		return ChildInspections{}, err
	}
	if s.deps.ReadChildren == nil {
		return ChildInspections{}, errors.New("child inspection capability unavailable")
	}
	return s.deps.ReadChildren(s.ID(), s.WorkspacePath(), before, limit)
}

// ProjectChildren selects only admitted children before asking the adapter for
// their bounded identity/status. An unreadable child remains explicitly unknown.
func ProjectChildren(v *EvidenceView, before string, limit int, read func(id, task string) (ChildInspection, error)) (ChildInspections, error) {
	out := ChildInspections{}
	if _, err := inspectionLimit(limit); err != nil {
		return out, err
	}
	eligible := before == ""
	lastAdmission := ""
	for i := len(v.events) - 1; i >= 0; i-- {
		e := v.events[i]
		if !eligible {
			if e.ID == before {
				eligible = true
			}
			continue
		}
		if e.Type != "delegation.admitted" {
			continue
		}
		if len(out.Children) == limit {
			out.Next = lastAdmission
			break
		}
		var id string
		if err := json.Unmarshal(e.Data, &id); err != nil {
			return out, err
		}
		child := ChildInspection{ID: id, Status: "unknown: child evidence unavailable"}
		if projected, err := read(id, e.TaskID); err == nil {
			child = projected
		}
		child.ID, _ = textsafe.CapUTF8(child.ID, 128)
		child.Status, _ = textsafe.CapUTF8(child.Status, 256)
		out.Children = append(out.Children, child)
		lastAdmission = e.ID
	}
	if !eligible {
		return out, errors.New("unknown child cursor")
	}
	return out, nil
}
